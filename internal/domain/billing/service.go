package billing

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
	"github.com/rodrigueghenda/jobira/internal/domain/payg"
	"github.com/stripe/stripe-go/v86/customer"

	"github.com/stripe/stripe-go/v86"

	portalsession "github.com/stripe/stripe-go/v86/billingportal/session"
	checkoutsession "github.com/stripe/stripe-go/v86/checkout/session"
	"github.com/stripe/stripe-go/v86/subscription"
	"github.com/stripe/stripe-go/v86/webhook"
)

type StripeConfig struct {
	SecretKey       string
	WebhookSecret   string
	SuccessURL      string
	CancelURL       string
	PortalReturnURL string
}

type StripeSubscriptionRetriever interface {
	Get(subscriptionID string) (*stripe.Subscription, error)
}

type stripeSubscriptionRetriever struct {
	secretKey string
}

type Service struct {
	repo                  Repository
	cfg                   StripeConfig
	subscriptionRetriever StripeSubscriptionRetriever
	paygService           *payg.Service
	jobsService           *jobs.Service
}

func NewService(repo Repository, cfg StripeConfig, paygService *payg.Service, jobsService *jobs.Service) *Service {
	return &Service{
		repo: repo,
		cfg:  cfg,
		subscriptionRetriever: &stripeSubscriptionRetriever{
			secretKey: cfg.SecretKey,
		},
		paygService: paygService,
		jobsService: jobsService,
	}
}

func (r *stripeSubscriptionRetriever) Get(
	subscriptionID string,
) (*stripe.Subscription, error) {
	if strings.TrimSpace(r.secretKey) == "" {
		return nil, errors.New("stripe secret key is not configured")
	}

	stripe.Key = r.secretKey

	return subscription.Get(
		subscriptionID,
		nil,
	)
}

func (s *Service) CreateCheckoutSession(
	ctx context.Context,
	userID uint,
	req CreateCheckoutSessionRequest,
) (*CheckoutSessionResponse, error) {
	req.PromoCode = strings.TrimSpace(req.PromoCode)

	if err := validateCommercialCheckoutPromoCode(req.PromoCode); err != nil {
		return nil, err
	}

	if reader, ok := s.repo.(launchCheckoutPricingReader); ok {
		pricing, err := reader.GetLaunchCheckoutPricing(
			ctx,
			userID,
			req.PlanID,
		)

		if err != nil {
			return nil, err
		}

		if pricing.DiscountAmountPence > 0 {
			if err := validateLaunchCheckoutExecutionGate(
				pricing.DiscountAmountPence,
			); err != nil {
				return nil, err
			}
		} else if err := validateLaunchCheckoutRelease(pricing); err != nil {
			return nil, err
		}
	}

	if userID == 0 || req.PlanID == 0 {
		return nil, ErrInvalidInput
	}

	if s.cfg.SecretKey == "" ||
		s.cfg.SuccessURL == "" ||
		s.cfg.CancelURL == "" {
		return nil, ErrCheckoutSessionError
	}

	plan, err := s.repo.GetPlanByID(ctx, req.PlanID)
	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(plan.StripePriceID) == "" {
		return nil, ErrStripePriceMissing
	}

	if err := authorizeCheckoutAccount(ctx, s.repo, userID, req.PlanID); err != nil {
		return nil, err
	}

	email, err := s.repo.GetUserEmail(ctx, userID)
	if err != nil {
		return nil, err
	}

	stripe.Key = s.cfg.SecretKey

	if reader, ok := s.repo.(launchCheckoutPricingReader); ok {
		pricing, err := reader.GetLaunchCheckoutPricing(
			ctx,
			userID,
			req.PlanID,
		)
		if err != nil {
			return nil, err
		}

		if pricing.DiscountAmountPence > 0 {
			if err := validateLaunchCheckoutExecutionGate(
				pricing.DiscountAmountPence,
			); err != nil {
				return nil, err
			}
		} else if err := validateLaunchCheckoutRelease(pricing); err != nil {
			return nil, err
		}

		if _, err := retrieveCommercialStripePrice(
			plan.StripePriceID,
			pricing.BasePricePence,
			pricing.BillingInterval,
		); err != nil {
			return nil, err
		}
	}

	expectedUserID := strconv.FormatUint(uint64(userID), 10)

	stripeCustomerID, err := s.repo.GetStripeCustomerID(ctx, userID)

	if errors.Is(err, ErrCustomerNotFound) {
		idempotencyKey := "jobira-customer-create-user-" +
			expectedUserID + "-v1"

		attempt, err := s.repo.GetOrCreateCustomerCreationAttempt(
			ctx,
			userID,
			idempotencyKey,
		)
		if err != nil {
			return nil, err
		}

		switch attempt.Status {
		case "created":
			if attempt.StripeCustomerID == nil ||
				strings.TrimSpace(*attempt.StripeCustomerID) == "" {
				return nil, ErrCustomerConflict
			}

			stripeCustomerID = *attempt.StripeCustomerID

		case "pending":
			claimed, err := s.repo.ClaimCustomerCreationAttempt(
				ctx,
				userID,
			)
			if err != nil {
				return nil, err
			}

			if !claimed {
				return nil, ErrCustomerCreationInProgress
			}

			customerParams := &stripe.CustomerParams{
				Metadata: map[string]string{
					"user_id": expectedUserID,
				},
			}

			customerParams.SetIdempotencyKey(
				attempt.IdempotencyKey,
			)

			createdCustomer, err := customer.New(customerParams)
			if err != nil {
				reconcileErr := s.repo.MarkCustomerCreationAttemptForReconciliation(
					ctx,
					userID,
				)
				if reconcileErr != nil {
					return nil, errors.Join(
						ErrCustomerReconciliationRequired,
						err,
						reconcileErr,
					)
				}

				return nil, errors.Join(
					ErrCustomerReconciliationRequired,
					err,
				)
			}

			if createdCustomer == nil ||
				strings.TrimSpace(createdCustomer.ID) == "" {
				reconcileErr := s.repo.MarkCustomerCreationAttemptForReconciliation(
					ctx,
					userID,
				)
				if reconcileErr != nil {
					return nil, errors.Join(
						ErrCustomerReconciliationRequired,
						reconcileErr,
					)
				}

				return nil, ErrCustomerReconciliationRequired
			}

			stripeCustomerID = createdCustomer.ID

			// Persist the Stripe ID before writing the
			// normal billing customer mapping.
			if err := s.repo.MarkCustomerCreationAttemptCreated(
				ctx,
				userID,
				stripeCustomerID,
			); err != nil {
				return nil, err
			}

		case "creating":
			return nil, ErrCustomerCreationInProgress

		case "reconciliation_required":
			return nil, ErrCustomerReconciliationRequired

		default:
			return nil, ErrCustomerConflict
		}

		// Verify ownership before linking a recovered or
		// newly created Stripe customer to this user.
		recoveredCustomer, err := customer.Get(
			stripeCustomerID,
			nil,
		)
		if err != nil {
			return nil, err
		}

		if recoveredCustomer == nil ||
			recoveredCustomer.ID != stripeCustomerID ||
			recoveredCustomer.Deleted ||
			recoveredCustomer.Metadata["user_id"] != expectedUserID {
			return nil, ErrCustomerConflict
		}

		if err := s.repo.UpsertBillingCustomer(
			ctx,
			userID,
			email,
			stripeCustomerID,
		); err != nil {
			return nil, err
		}

	} else if err != nil {
		return nil, err
	}

	// Verify ownership for every checkout, including
	// customers that already have a billing mapping.
	stripeCustomer, err := customer.Get(
		stripeCustomerID,
		nil,
	)
	if err != nil {
		return nil, err
	}

	if stripeCustomer == nil ||
		stripeCustomer.ID != stripeCustomerID ||
		stripeCustomer.Deleted ||
		stripeCustomer.Metadata["user_id"] != expectedUserID {
		return nil, ErrCustomerConflict
	}

	// Synchronize email only after verifying ownership.
	_, err = customer.Update(
		stripeCustomerID,
		&stripe.CustomerParams{
			Email: stripe.String(email),
		},
	)
	if err != nil {
		return nil, err
	}

	params := &stripe.CheckoutSessionParams{
		Mode:                stripe.String("subscription"),
		Customer:            stripe.String(stripeCustomerID),
		ClientReferenceID:   stripe.String(expectedUserID),
		SuccessURL:          stripe.String(s.cfg.SuccessURL),
		CancelURL:           stripe.String(s.cfg.CancelURL),
		AllowPromotionCodes: stripe.Bool(false),
		LineItems: []*stripe.CheckoutSessionLineItemParams{
			{
				Price:    stripe.String(plan.StripePriceID),
				Quantity: stripe.Int64(1),
			},
		},
		Metadata: map[string]string{
			"user_id": expectedUserID,
			"plan_id": strconv.FormatUint(uint64(req.PlanID), 10),
		},
	}

	if reader, ok := s.repo.(launchCheckoutPricingReader); ok {
		pricing, err := reader.GetLaunchCheckoutPricing(
			ctx,
			userID,
			req.PlanID,
		)
		if err != nil {
			return nil, err
		}

		if pricing.DiscountAmountPence > 0 {
			return s.executeLaunchDiscountCheckout(
				ctx,
				userID,
				plan,
				stripeCustomerID,
				params,
			)
		}

		if err := validateLaunchCheckoutRelease(pricing); err != nil {
			return nil, err
		}

		if pricing.BasePricePence != int64(plan.PricePence) {
			return nil, ErrCheckoutSessionError
		}
	}

	session, commercialSelected, err := s.tryCommercialReferralCheckout(
		ctx,
		userID,
		req.PlanID,
		stripeCustomerID,
		plan.StripePriceID,
		int64(plan.PricePence),
	)

	if err != nil {
		return nil, err
	}

	if !commercialSelected {
		session, err = checkoutsession.New(params)
	}
	if err != nil {
		return nil, err
	}

	record := &CheckoutSessionRecord{
		PurchaseStripePriceID: plan.StripePriceID,
		UserID:                userID,
		PlanID:                req.PlanID,
		StripeSessionID:       session.ID,
		StripeCustomerID:      stripeCustomerID,
		StripeSubscriptionID:  "",
		Status:                "created",
	}

	if !validCheckoutPurchasePrice(record.PurchaseStripePriceID) {
		return nil, ErrInvalidInput
	}

	if err := s.repo.SaveCheckoutSession(ctx, record); err != nil {
		return nil, err
	}

	if err := validateCheckoutRelease(
		ctx,
		s.repo.GetPlanByID,
		req.PlanID,
		plan.StripePriceID,
	); err != nil {
		return nil, err
	}

	return &CheckoutSessionResponse{
		URL:       session.URL,
		SessionID: session.ID,
	}, nil
}

func (s *Service) CreateBillingPortalSession(ctx context.Context, userID uint) (*BillingPortalResponse, error) {
	if userID == 0 {
		return nil, ErrInvalidInput
	}

	if s.cfg.SecretKey == "" || s.cfg.PortalReturnURL == "" {
		return nil, ErrPortalSessionError
	}

	stripeCustomerID, err := s.repo.GetStripeCustomerID(ctx, userID)
	if err != nil {
		return nil, err
	}

	stripe.Key = s.cfg.SecretKey

	params := &stripe.BillingPortalSessionParams{
		Customer:  stripe.String(stripeCustomerID),
		ReturnURL: stripe.String(s.cfg.PortalReturnURL),
	}

	session, err := portalsession.New(params)
	if err != nil {
		return nil, err
	}

	return &BillingPortalResponse{
		URL: session.URL,
	}, nil
}
func (s *Service) HandleWebhook(ctx context.Context, payload []byte, signatureHeader string) error {
	if s.cfg.WebhookSecret == "" {
		return ErrWebhookInvalid
	}

	event, err := webhook.ConstructEvent(
		payload,
		signatureHeader,
		s.cfg.WebhookSecret,
	)
	if err != nil {
		return ErrWebhookInvalid
	}

	return s.processWebhookEvent(
		ctx,
		event.ID,
		string(event.Type),
		func() error {
			return s.handleVerifiedWebhookEvent(ctx, event)
		},
	)
}

func (s *Service) handleVerifiedBillingEvent(
	ctx context.Context,
	event stripe.Event,
) error {
	switch event.Type {
	case "checkout.session.completed":
		var session stripe.CheckoutSession

		if err := json.Unmarshal(event.Data.Raw, &session); err != nil {
			return err
		}

		// PAYG job-posting payment.
		if session.Metadata["payment_type"] == "job_posting" {
			if s.paygService == nil || s.jobsService == nil {
				return ErrWebhookInvalid
			}

			// Validate all payment evidence before any mutation.
			payment, err := s.paygService.ValidateCheckoutPayment(
				ctx,
				&session,
			)

			if err != nil {
				if errors.Is(err, payg.ErrInvalidInput) ||
					errors.Is(err, payg.ErrInvalidPayment) ||
					errors.Is(err, payg.ErrInvalidStatus) ||
					errors.Is(err, payg.ErrInvalidStripeSession) ||
					errors.Is(err, payg.ErrInvalidPaymentIntent) {
					return errors.Join(ErrWebhookInvalid, err)
				}

				return err
			}

			job, err := s.jobsService.GetByID(
				ctx,
				payment.JobID,
			)

			if err != nil {
				return err
			}

			if job == nil ||
				job.ID != payment.JobID ||
				job.ClientID != payment.UserID ||
				!strings.EqualFold(
					strings.TrimSpace(job.JobType),
					payment.JobType,
				) {
				return ErrWebhookInvalid
			}

			// An already-published job is only a valid replay
			// when its original payment was recorded as paid.
			if job.Status == jobs.StatusOpen {
				if payment.Status != payg.PaymentStatusPaid {
					return ErrWebhookInvalid
				}

				return nil
			}

			if job.Status != jobs.StatusPendingPayment {
				return jobs.ErrInvalidStatusTransition
			}

			completedPayment, err := s.paygService.CompletePayment(
				ctx,
				payment.ID,
				session.ID,
				session.PaymentIntent.ID,
			)

			if err != nil {
				return err
			}

			if completedPayment == nil ||
				completedPayment.ID != payment.ID ||
				completedPayment.JobID != payment.JobID ||
				completedPayment.UserID != payment.UserID ||
				completedPayment.Status != payg.PaymentStatusPaid ||
				completedPayment.StripePaymentIntentID != session.PaymentIntent.ID {
				return ErrWebhookInvalid
			}

			_, err = s.jobsService.PublishPaidJob(
				ctx,
				payment.JobID,
			)

			return err
		}

		if session.Metadata["launch_request_id"] != "" {
			return s.activateLaunchPaidCheckout(ctx, &session)
		}

		if err := s.guardLaunchCheckoutWebhook(ctx, &session); err != nil {
			return err
		}

		// Existing subscription checkout flow.
		userID, err := metadataUint(session.Metadata, "user_id")
		if err != nil {
			return err
		}

		planID, err := metadataUint(session.Metadata, "plan_id")
		if err != nil {
			return err
		}

		stripeCustomerID := ""
		if session.Customer != nil {
			stripeCustomerID = session.Customer.ID
		}

		stripeSubscriptionID := ""
		if session.Subscription != nil {
			stripeSubscriptionID = session.Subscription.ID
		}

		if stripeCustomerID == "" || stripeSubscriptionID == "" {
			return ErrWebhookInvalid
		}

		checkoutRecord, err := s.repo.GetCheckoutSessionByStripeSessionID(
			ctx,
			session.ID,
		)
		if err != nil {
			return err
		}

		if checkoutRecord == nil ||
			checkoutRecord.StripeSessionID != session.ID ||
			checkoutRecord.UserID != userID ||
			checkoutRecord.PlanID != planID {
			return ErrWebhookInvalid
		}

		if checkoutRecord.StripeCustomerID != "" &&
			checkoutRecord.StripeCustomerID != stripeCustomerID {
			return ErrWebhookInvalid
		}

		if checkoutRecord.StripeSubscriptionID != "" &&
			checkoutRecord.StripeSubscriptionID != stripeSubscriptionID {
			return ErrWebhookInvalid
		}

		stripeSubscription, err := s.subscriptionRetriever.Get(
			stripeSubscriptionID,
		)
		if err != nil {
			return err
		}

		// Verify that Stripe returned the exact subscription
		// associated with this checkout and customer.
		if stripeSubscription == nil ||
			stripeSubscription.ID != stripeSubscriptionID ||
			stripeSubscription.Customer == nil ||
			stripeSubscription.Customer.ID != stripeCustomerID {
			return ErrWebhookInvalid
		}

		// A delayed checkout webhook must not reactivate
		// a subscription that Stripe has already cancelled.
		//
		// Only currently active or trialing subscriptions
		// are eligible for checkout activation.
		if stripeSubscription.Status == stripe.SubscriptionStatusCanceled {
			// Record verified historical checkout completion without
			// activating or replacing the cancelled subscription.
			if err := s.verifyCheckoutPurchaseEvidence(ctx, checkoutRecord, stripeSubscription); err != nil {
				return err
			}

			_, err := s.repo.MarkCheckoutSessionComplete(
				ctx,
				session.ID,
				stripeCustomerID,
				stripeSubscriptionID,
			)
			return err
		}

		if stripeSubscription.Status != stripe.SubscriptionStatusActive &&
			stripeSubscription.Status != stripe.SubscriptionStatusTrialing {
			return nil
		}

		periodStart, periodEnd, err := subscriptionPeriod(
			stripeSubscription,
		)

		if err != nil {
			return err
		}

		if err := s.verifyCheckoutPurchaseEvidence(ctx, checkoutRecord, stripeSubscription); err != nil {
			return err
		}

		_, err = s.repo.MarkCheckoutSessionComplete(
			ctx,
			session.ID,
			stripeCustomerID,
			stripeSubscriptionID,
		)
		if err != nil {
			return err
		}

		err = s.repo.ReplaceUserSubscriptionFromCheckout(
			ctx,
			userID,
			planID,
			stripeSubscriptionID,
			periodStart,
			periodEnd,
		)
		if errors.Is(err, ErrStaleSubscriptionPeriod) {
			return nil
		}

		return err

	case "customer.subscription.deleted":
		var subscription stripe.Subscription

		if err := json.Unmarshal(event.Data.Raw, &subscription); err != nil {
			return err
		}

		if subscription.Customer == nil ||
			strings.TrimSpace(subscription.Customer.ID) == "" ||
			strings.TrimSpace(subscription.ID) == "" {
			return nil
		}

		// Reconcile against Stripe's current subscription state.
		// A delayed deletion event must not overwrite a newer state.
		currentSubscription, err := s.subscriptionRetriever.Get(
			subscription.ID,
		)
		if err != nil {
			return err
		}

		if currentSubscription == nil ||
			currentSubscription.ID != subscription.ID ||
			currentSubscription.Customer == nil ||
			currentSubscription.Customer.ID != subscription.Customer.ID {
			return ErrWebhookInvalid
		}

		// Stripe uses "canceled", not "cancelled".
		// Keep Jobira's existing internal status spelling.
		if currentSubscription.Status != stripe.SubscriptionStatusCanceled {
			return nil
		}

		return s.repo.UpdateUserSubscriptionStatusByStripeIDs(
			ctx,
			subscription.Customer.ID,
			subscription.ID,
			"cancelled",
		)

	case "customer.subscription.updated":
		var subscription stripe.Subscription

		if err := json.Unmarshal(event.Data.Raw, &subscription); err != nil {
			return err
		}

		if subscription.Customer == nil ||
			strings.TrimSpace(subscription.Customer.ID) == "" ||
			strings.TrimSpace(subscription.ID) == "" {
			return nil
		}

		// Subscription events can arrive out of order.
		// Reconcile against Stripe's current state.
		currentSubscription, err := s.subscriptionRetriever.Get(
			subscription.ID,
		)
		if err != nil {
			return err
		}

		if currentSubscription == nil ||
			currentSubscription.ID != subscription.ID ||
			currentSubscription.Customer == nil ||
			currentSubscription.Customer.ID != subscription.Customer.ID {
			return ErrWebhookInvalid
		}

		status, cancelAt, err := resolveSubscriptionCancellation(
			currentSubscription,
		)

		if err != nil {
			return err
		}

		// A verified terminal cancellation must not depend on
		// the availability or validity of its former pricing plan.
		// Preserve the existing plan and billing periods.
		if status == "cancelled" {
			return s.repo.UpdateUserSubscriptionStatusByStripeIDs(
				ctx,
				subscription.Customer.ID,
				subscription.ID,
				status,
			)
		}

		// Reconcile the Jobira plan with Stripe's current subscription price.
		if currentSubscription.Items == nil ||
			currentSubscription.Items.HasMore ||
			len(currentSubscription.Items.Data) == 0 {
			return ErrWebhookInvalid
		}

		var plan *BillingPlan

		if len(currentSubscription.Items.Data) == 1 {
			item := currentSubscription.Items.Data[0]

			if item == nil ||
				item.Price == nil ||
				strings.TrimSpace(item.Price.ID) == "" {
				return ErrWebhookInvalid
			}

			plan, err = s.repo.GetPlanByStripePriceID(
				ctx,
				item.Price.ID,
			)
			if err != nil {
				return err
			}

			if plan == nil {
				return ErrWebhookInvalid
			}

			if err := validateSubscriptionPrice(
				currentSubscription,
				plan.StripePriceID,
			); err != nil {
				return err
			}
		} else {
			plan, err = s.resolveRenewalPlan(
				ctx,
				currentSubscription,
			)
			if err != nil {
				return err
			}

			if _, _, err := subscriptionPeriod(
				currentSubscription,
			); err != nil {
				return err
			}
		}

		return s.repo.ReconcileUserSubscriptionByStripeIDs(
			ctx,
			subscription.Customer.ID,
			subscription.ID,
			status,
			cancelAt,
			plan.ID,
		)

	case "charge.refunded", "charge.dispute.closed":
		return s.handleCommercialReferralReversalEvent(ctx, event)

	case "invoice.voided":
		var voidedInvoice stripe.Invoice

		if err := json.Unmarshal(
			event.Data.Raw, &voidedInvoice,
		); err != nil {
			return ErrWebhookInvalid
		}

		return s.recoverVoidedCommercialRenewal(
			ctx, &voidedInvoice,
		)

	case "invoice.created":
		var renewalInvoice stripe.Invoice

		if err := json.Unmarshal(
			event.Data.Raw,
			&renewalInvoice,
		); err != nil {
			return err
		}

		if err := s.handleLaunchRenewalInvoiceCreated(
			ctx, &renewalInvoice,
		); err != nil {
			return err
		}

		return s.handleCommercialRenewalInvoiceCreated(
			ctx, &renewalInvoice,
		)

	case "invoice.paid":
		var invoice stripe.Invoice

		if err := json.Unmarshal(event.Data.Raw, &invoice); err != nil {
			return err
		}

		if invoice.Customer == nil ||
			strings.TrimSpace(invoice.Customer.ID) == "" {
			return nil
		}

		if invoice.Parent == nil ||
			invoice.Parent.SubscriptionDetails == nil ||
			invoice.Parent.SubscriptionDetails.Subscription == nil ||
			strings.TrimSpace(
				invoice.Parent.SubscriptionDetails.Subscription.ID,
			) == "" {
			return nil
		}

		stripeSubscriptionID :=
			invoice.Parent.SubscriptionDetails.Subscription.ID

		stripeSubscription, err :=
			s.subscriptionRetriever.Get(
				stripeSubscriptionID,
			)
		if err != nil {
			return err
		}

		if handled, err := s.handleLaunchPaidRenewal(ctx, &invoice); handled || err != nil {
			return err
		}
		if err := s.guardLaunchInvoiceWebhook(
			ctx,
			&invoice,
			stripeSubscriptionID,
		); err != nil {
			return err
		}

		// Verify that Stripe returned the subscription referenced
		// by this invoice and that it belongs to the same customer.
		if stripeSubscription == nil ||
			stripeSubscription.ID != stripeSubscriptionID ||
			stripeSubscription.Customer == nil ||
			stripeSubscription.Customer.ID != invoice.Customer.ID {
			return ErrWebhookInvalid
		}

		// A previously paid invoice must not reactivate a
		// subscription that Stripe has since cancelled or
		// moved into another non-active state.
		if stripeSubscription.Status != stripe.SubscriptionStatusActive &&
			stripeSubscription.Status != stripe.SubscriptionStatusTrialing {
			return nil
		}

		periodStart, periodEnd, err :=
			subscriptionPeriod(
				stripeSubscription,
			)
		if err != nil {
			return err
		}

		renewalPlan, err := s.resolveRenewalPlan(
			ctx,
			stripeSubscription,
		)

		if err != nil {
			return err
		}

		if len(stripeSubscription.Items.Data) > 1 {
			if stripeSubscription.Status != stripe.SubscriptionStatusActive {
				return ErrInvalidCompanySeatPayment
			}

			lookup, err := companySeatCatalogueLookup(s.repo)
			if err != nil {
				return err
			}

			items, err := resolveCompanySeatSubscription(
				ctx,
				stripeSubscription,
				lookup,
			)
			if err != nil {
				return err
			}

			if items.PlanID != renewalPlan.ID ||
				items.BasePriceID != renewalPlan.StripePriceID ||
				items.Quantity <= 0 {
				return ErrInvalidCompanySeatPayment
			}

			evidence, err := companySeatEvidenceFromInvoice(
				&invoice,
			)
			if err != nil {
				return err
			}

			writer, ok := s.repo.(companySeatRenewalWriter)
			if !ok {
				return ErrInvalidCompanySeatPayment
			}

			err = writer.RenewUserSubscriptionWithSeats(
				ctx,
				invoice.Customer.ID,
				stripeSubscriptionID,
				periodStart,
				periodEnd,
				renewalPlan.ID,
				renewalPlan.StripePriceID,
				evidence,
				*items,
			)

			if errors.Is(err, ErrStaleSubscriptionPeriod) {
				return nil
			}

			return err
		}

		err = s.repo.RenewUserSubscriptionWithPlan(
			ctx,
			invoice.Customer.ID,
			stripeSubscriptionID,
			periodStart,
			periodEnd,
			renewalPlan.ID,
			renewalPlan.StripePriceID,
		)

		if errors.Is(err, ErrStaleSubscriptionPeriod) {
			return nil
		}

		if !errors.Is(err, ErrSubscriptionNotFound) {
			return err
		}

		checkoutSession, err := s.repo.GetCheckoutSessionBySubscriptionID(
			ctx,
			stripeSubscriptionID,
		)
		if err != nil {
			return err
		}

		if checkoutSession == nil ||
			checkoutSession.StripeCustomerID != invoice.Customer.ID {
			return ErrWebhookInvalid
		}

		if checkoutSession.StripeSubscriptionID != stripeSubscriptionID {
			return ErrWebhookInvalid
		}

		if err := s.verifyPurchasedSubscriptionPrice(
			ctx, checkoutSession.PlanID, stripeSubscription,
		); err != nil {
			return err
		}

		err = s.repo.ActivateUserSubscription(
			ctx,
			checkoutSession.UserID,
			checkoutSession.PlanID,
			stripeSubscriptionID,
			periodStart,
			periodEnd,
		)

		if errors.Is(err, ErrSubscriptionNotFound) {
			return nil
		}

		return err

	case "invoice.payment_failed":
		var invoice stripe.Invoice

		if err := json.Unmarshal(event.Data.Raw, &invoice); err != nil {
			return err
		}

		if invoice.Customer == nil ||
			strings.TrimSpace(invoice.Customer.ID) == "" {
			return nil
		}

		if invoice.Parent == nil ||
			invoice.Parent.SubscriptionDetails == nil ||
			invoice.Parent.SubscriptionDetails.Subscription == nil {
			return nil
		}

		stripeSubscriptionID :=
			invoice.Parent.SubscriptionDetails.Subscription.ID

		if strings.TrimSpace(stripeSubscriptionID) == "" {
			return nil
		}

		// Retrieve Stripe's current subscription state rather
		// than trusting a potentially delayed invoice event.
		currentSubscription, err := s.subscriptionRetriever.Get(
			stripeSubscriptionID,
		)
		if err != nil {
			return err
		}

		if currentSubscription == nil ||
			currentSubscription.ID != stripeSubscriptionID ||
			currentSubscription.Customer == nil ||
			currentSubscription.Customer.ID != invoice.Customer.ID {
			return ErrWebhookInvalid
		}

		// A failed invoice must not downgrade a subscription
		// that Stripe now considers active.
		if currentSubscription.Status != stripe.SubscriptionStatusPastDue {
			return nil
		}

		return s.repo.UpdateUserSubscriptionStatusByStripeIDs(
			ctx,
			invoice.Customer.ID,
			stripeSubscriptionID,
			string(currentSubscription.Status),
		)

	case "checkout.session.expired":
		var session stripe.CheckoutSession

		if err := json.Unmarshal(event.Data.Raw, &session); err != nil {
			return err
		}

		if strings.TrimSpace(session.ID) == "" {
			return nil
		}

		if err := s.repo.MarkCheckoutSessionExpired(
			ctx,
			session.ID,
		); err != nil {
			return err
		}

		return s.recoverExpiredCommercialCheckout(
			ctx,
			session.ID,
		)

	default:
		return nil
	}
}

func subscriptionPeriod(
	subscription *stripe.Subscription,
) (time.Time, time.Time, error) {
	if subscription == nil ||
		subscription.Items == nil ||
		subscription.Items.HasMore ||
		len(subscription.Items.Data) == 0 ||
		subscription.Items.Data[0] == nil {
		return time.Time{}, time.Time{}, ErrWebhookInvalid
	}

	first := subscription.Items.Data[0]

	if first.CurrentPeriodStart <= 0 ||
		first.CurrentPeriodEnd <= first.CurrentPeriodStart {
		return time.Time{}, time.Time{}, ErrWebhookInvalid
	}

	for _, item := range subscription.Items.Data {
		if item == nil ||
			item.CurrentPeriodStart != first.CurrentPeriodStart ||
			item.CurrentPeriodEnd != first.CurrentPeriodEnd {
			return time.Time{}, time.Time{}, ErrWebhookInvalid
		}
	}

	return time.Unix(first.CurrentPeriodStart, 0).UTC(),
		time.Unix(first.CurrentPeriodEnd, 0).UTC(),
		nil
}
func metadataUint(metadata map[string]string, key string) (uint, error) {
	rawValue := metadata[key]

	if rawValue == "" {
		return 0, ErrInvalidInput
	}

	parsedValue, err := strconv.ParseUint(
		rawValue,
		10,
		strconv.IntSize,
	)

	if err != nil || parsedValue == 0 {
		return 0, ErrInvalidInput
	}

	return uint(parsedValue), nil
}

func (s *Service) ValidatePromoCode(ctx context.Context, userID uint, req ValidatePromoCodeRequest) (*ValidatePromoCodeRespone, error) {
	req.Code = strings.TrimSpace(req.Code)

	if userID == 0 || req.Code == "" {
		return nil, ErrInvalidInput
	}

	promo, err := s.repo.GetPromoCode(ctx, req.Code)
	if err != nil {
		return nil, err
	}

	if !promo.IsActive {
		return nil, ErrPromoCodeInvalid
	}

	now := time.Now()

	if promo.StartsAt != nil && now.Before(*promo.StartsAt) {
		return nil, ErrPromoCodeInvalid
	}

	if promo.ExpiresAt != nil && now.After(*promo.ExpiresAt) {
		return nil, ErrPromoCodeInvalid
	}

	if promo.MaxUses > 0 && promo.TimesUsed >= promo.MaxUses {
		return nil, ErrPromoCodeInvalid
	}

	if promo.PlanID != nil && req.PlanID != 0 && *promo.PlanID != req.PlanID {
		return nil, ErrPromoCodeInvalid
	}

	return &ValidatePromoCodeRespone{
		Code:             promo.Code,
		Valid:            true,
		Description:      promo.Description,
		DiscountType:     promo.DiscountType,
		PercentageOff:    promo.PercentageOff,
		FixedAmountPence: promo.FixedAmountPence,
		FreeMonths:       promo.FreeMonths,
	}, nil
}

func (s *Service) verifyPurchasedSubscriptionPrice(
	ctx context.Context,
	planID uint,
	subscription *stripe.Subscription,
) error {
	if planID == 0 {
		return ErrInvalidInput
	}

	plan, err := s.repo.GetPlanByID(ctx, planID)
	if err != nil {
		return err
	}

	if plan == nil {
		return ErrPlanNotFound
	}

	return validateSubscriptionPrice(
		subscription,
		plan.StripePriceID,
	)
}

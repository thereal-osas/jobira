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

func (s *Service) CreateCheckoutSession(ctx context.Context, userID uint, req CreateCheckoutSessionRequest) (*CheckoutSessionResponse, error) {
	req.PromoCode = strings.TrimSpace(req.PromoCode)

	if userID == 0 || req.PlanID == 0 {
		return nil, ErrInvalidInput
	}

	if s.cfg.SecretKey == "" || s.cfg.SuccessURL == "" || s.cfg.CancelURL == "" {
		return nil, ErrCheckoutSessionError
	}

	plan, err := s.repo.GetPlanByID(ctx, req.PlanID)
	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(plan.StripePriceID) == "" {
		return nil, ErrStripePriceMissing
	}

	email, err := s.repo.GetUserEmail(ctx, userID)
	if err != nil {
		return nil, err
	}

	stripe.Key = s.cfg.SecretKey

	stripeCustomerID, err := s.repo.GetStripeCustomerID(ctx, userID)
	if errors.Is(err, ErrCustomerNotFound) {
		customerParams := &stripe.CustomerParams{
			Email: stripe.String(email),
			Metadata: map[string]string{
				"user_id": strconv.FormatUint(uint64(userID), 10),
			},
		}

		createdCustomer, err := customer.New(customerParams)
		if err != nil {
			return nil, err
		}

		stripeCustomerID = createdCustomer.ID

		if err := s.repo.UpsertBillingCustomer(ctx, userID, email, stripeCustomerID); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}

	params := &stripe.CheckoutSessionParams{
		Mode:                stripe.String("subscription"),
		Customer:            stripe.String(stripeCustomerID),
		ClientReferenceID:   stripe.String(strconv.FormatUint(uint64(userID), 10)),
		SuccessURL:          stripe.String(s.cfg.SuccessURL),
		CancelURL:           stripe.String(s.cfg.CancelURL),
		AllowPromotionCodes: stripe.Bool(true),
		LineItems: []*stripe.CheckoutSessionLineItemParams{
			{
				Price:    stripe.String(plan.StripePriceID),
				Quantity: stripe.Int64(1),
			},
		},
		Metadata: map[string]string{
			"user_id": strconv.FormatUint(uint64(userID), 10),
			"plan_id": strconv.FormatUint(uint64(req.PlanID), 10),
		},
	}

	session, err := checkoutsession.New(params)
	if err != nil {
		return nil, err
	}

	record := &CheckoutSessionRecord{
		UserID:               userID,
		PlanID:               req.PlanID,
		StripeSessionID:      session.ID,
		StripeCustomerID:     stripeCustomerID,
		StripeSubscriptionID: "",
		Status:               "created",
	}
	if err := s.repo.SaveCheckoutSession(ctx, record); err != nil {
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

	// Stripe retries deliveries, so skip events already handled.
	// An event is recorded only after it succeeds, which keeps
	// failed events retryable.
	if event.ID != "" {
		processed, err := s.repo.IsWebhookEventProcessed(ctx, event.ID)
		if err != nil {
			return err
		}

		if processed {
			return nil
		}
	}

	if err := s.processWebhookEvent(ctx, event); err != nil {
		return err
	}

	if event.ID == "" {
		return nil
	}

	return s.repo.MarkWebhookEventProcessed(
		ctx,
		event.ID,
		string(event.Type),
	)
}

func (s *Service) processWebhookEvent(ctx context.Context, event stripe.Event) error {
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

			paymentID, err := metadataUint(session.Metadata, "payment_id")
			if err != nil {
				return err
			}

			jobID, err := metadataUint(session.Metadata, "job_id")
			if err != nil {
				return err
			}

			paymentIntentID := ""

			if session.PaymentIntent != nil {
				paymentIntentID = session.PaymentIntent.ID
			}

			if strings.TrimSpace(paymentIntentID) == "" {
				return ErrWebhookInvalid
			}

			payment, err := s.paygService.CompletePayment(
				ctx,
				paymentID,
				session.ID,
				paymentIntentID,
			)
			if err != nil {
				return err
			}

			if payment == nil || payment.JobID != jobID {
				return ErrWebhookInvalid
			}

			job, err := s.jobsService.GetByID(ctx, jobID)
			if err != nil {
				return err
			}

			if job.Status == jobs.StatusOpen {
				return nil
			}

			if job.Status != jobs.StatusPendingPayment {
				return jobs.ErrInvalidStatusTransition
			}

			_, err = s.jobsService.PublishPaidJob(
				ctx,
				jobID,
			)
			if err != nil {
				return err
			}

			return nil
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

		_, err = s.repo.MarkCheckoutSessionComplete(
			ctx,
			session.ID,
			stripeCustomerID,
			stripeSubscriptionID,
		)
		if err != nil {
			return err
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

		return s.repo.ReplaceUserSubscriptionFromCheckout(
			ctx,
			userID,
			planID,
			stripeSubscriptionID,
			periodStart,
			periodEnd,
		)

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

		var cancelAt *time.Time

		if currentSubscription.CancelAt > 0 {
			t := time.Unix(currentSubscription.CancelAt, 0).UTC()
			cancelAt = &t
		}

		// Reconcile the Jobira plan with Stripe's current subscription price.
		if currentSubscription.Items == nil ||
			len(currentSubscription.Items.Data) != 1 {
			return ErrWebhookInvalid
		}

		item := currentSubscription.Items.Data[0]

		if item == nil || item.Price == nil ||
			strings.TrimSpace(item.Price.ID) == "" {
			return ErrWebhookInvalid
		}

		plan, err := s.repo.GetPlanByStripePriceID(
			ctx,
			item.Price.ID,
		)
		if err != nil {
			return err
		}

		if plan == nil {
			return ErrWebhookInvalid
		}

		return s.repo.ReconcileUserSubscriptionByStripeIDs(
			ctx,
			subscription.Customer.ID,
			subscription.ID,
			string(currentSubscription.Status),
			cancelAt,
			plan.ID,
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

		err = s.repo.UpdateUserSubscriptionRenewalByStripeIDs(
			ctx,
			invoice.Customer.ID,
			stripeSubscriptionID,
			periodStart,
			periodEnd,
		)

		if errors.Is(err, ErrStaleSubscriptionPeriod) {
			return nil
		}

		if !errors.Is(err, ErrSubscriptionNotFound) {
			return err
		}

		checkoutSession, err := s.repo.GetCheckoutSessionByCustomerID(
			ctx,
			invoice.Customer.ID,
		)
		if err != nil {
			return err
		}

		if checkoutSession == nil ||
			checkoutSession.StripeCustomerID != invoice.Customer.ID {
			return ErrWebhookInvalid
		}

		if checkoutSession.StripeSubscriptionID != "" &&
			checkoutSession.StripeSubscriptionID != stripeSubscriptionID {
			return ErrWebhookInvalid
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

		return s.repo.MarkCheckoutSessionExpired(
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
		len(subscription.Items.Data) == 0 ||
		subscription.Items.Data[0] == nil {
		return time.Time{}, time.Time{}, ErrWebhookInvalid
	}

	item := subscription.Items.Data[0]

	if item.CurrentPeriodStart <= 0 ||
		item.CurrentPeriodEnd <= 0 ||
		item.CurrentPeriodEnd <= item.CurrentPeriodStart {
		return time.Time{}, time.Time{}, ErrWebhookInvalid
	}

	return time.Unix(
			item.CurrentPeriodStart,
			0,
		).UTC(),
		time.Unix(
			item.CurrentPeriodEnd,
			0,
		).UTC(),
		nil
}

func metadataUint(metadata map[string]string, key string) (uint, error) {
	rawValue := metadata[key]
	if rawValue == "" {
		return 0, ErrInvalidInput
	}

	parsedValue, err := strconv.ParseUint(rawValue, 10, 64)
	if err != nil {
		return 0, err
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

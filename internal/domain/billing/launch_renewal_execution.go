package billing

import (
	"context"
	"encoding/json"
	"time"

	"github.com/stripe/stripe-go/v86"
	stripecoupon "github.com/stripe/stripe-go/v86/coupon"
	stripeinvoice "github.com/stripe/stripe-go/v86/invoice"
)

func verifyLaunchRenewalLine(
	invoice *stripe.Invoice,
	subscription *stripe.Subscription,
	authorization launchRenewalAuthorization,
) error {
	if invoice == nil ||
		subscription == nil ||
		subscription.ID != authorization.SubscriptionID ||
		subscription.Customer == nil ||
		subscription.Customer.ID != authorization.CustomerID ||
		string(subscription.Status) != "active" ||
		subscription.Items == nil ||
		subscription.Items.HasMore ||
		len(subscription.Items.Data) != 1 ||
		invoice.Lines == nil ||
		invoice.Lines.HasMore ||
		len(invoice.Lines.Data) != 1 {
		return ErrWebhookInvalid
	}

	item := subscription.Items.Data[0]
	line := invoice.Lines.Data[0]

	if item == nil ||
		item.Price == nil ||
		item.Price.ID != authorization.PriceID ||
		item.Quantity != 1 ||
		item.ID == "" ||
		line == nil ||
		line.Quantity != 1 {
		return ErrWebhookInvalid
	}

	raw, err := json.Marshal(line)
	if err != nil {
		return err
	}

	var wire struct {
		Parent struct {
			Type                    string `json:"type"`
			SubscriptionItemDetails *struct {
				Subscription     string `json:"subscription"`
				SubscriptionItem string `json:"subscription_item"`
				Proration        bool   `json:"proration"`
			} `json:"subscription_item_details"`
		} `json:"parent"`

		Pricing struct {
			Type         string `json:"type"`
			PriceDetails struct {
				Price json.RawMessage `json:"price"`
			} `json:"price_details"`
		} `json:"pricing"`

		Period struct {
			Start int64 `json:"start"`
			End   int64 `json:"end"`
		} `json:"period"`
	}

	if err := json.Unmarshal(raw, &wire); err != nil {
		return err
	}

	details := wire.Parent.SubscriptionItemDetails

	if wire.Parent.Type != "subscription_item_details" ||
		details == nil ||
		details.Subscription != subscription.ID ||
		details.SubscriptionItem != item.ID ||
		details.Proration ||
		wire.Pricing.Type != "price_details" ||
		launchStripeReferenceID(
			wire.Pricing.PriceDetails.Price,
		) != authorization.PriceID ||
		wire.Period.Start <= 0 ||
		wire.Period.End <= wire.Period.Start {
		return ErrWebhookInvalid
	}

	return nil
}

func launchRenewalRequestID(
	invoiceID string,
) (string, error) {
	if !validLaunchStripeIdentifier(invoiceID, "in_") {
		return "", ErrInvalidInput
	}

	requestID := "launch-renewal-" + invoiceID

	if !launchRenewalRequestPattern.MatchString(requestID) {
		return "", ErrInvalidInput
	}

	return requestID, nil
}

func verifyLaunchRenewalUpdatedInvoice(
	invoice *stripe.Invoice,
	invoiceID string,
	couponID string,
	requestID string,
	authorization launchRenewalAuthorization,
) error {
	money := authorization.Decision.Authorization

	if invoice == nil ||
		invoice.ID != invoiceID ||
		invoice.Customer == nil ||
		invoice.Customer.ID != authorization.CustomerID ||
		invoice.Parent == nil ||
		invoice.Parent.SubscriptionDetails == nil ||
		invoice.Parent.SubscriptionDetails.Subscription == nil ||
		invoice.Parent.SubscriptionDetails.Subscription.ID != authorization.SubscriptionID ||
		string(invoice.Status) != "draft" ||
		string(invoice.BillingReason) != "subscription_cycle" ||
		string(invoice.Currency) != "gbp" ||
		invoice.AutoAdvance ||
		invoice.Metadata["launch_request_id"] != requestID ||
		invoice.Subtotal != money.BaseAmountPence ||
		invoice.Total != money.PayableAmountPence ||
		invoice.AmountDue != money.PayableAmountPence ||
		invoice.AmountPaid != 0 ||
		invoice.StartingBalance != 0 ||
		invoice.EndingBalance != 0 ||
		invoice.AmountShipping != 0 ||
		len(invoice.Discounts) != 1 ||
		len(invoice.TotalDiscountAmounts) != 1 {
		return ErrWebhookInvalid
	}

	discount := invoice.Discounts[0]
	amount := invoice.TotalDiscountAmounts[0]

	if discount == nil ||
		discount.ID == "" ||
		amount == nil ||
		amount.Amount != money.DiscountAmountPence ||
		amount.Discount == nil ||
		amount.Discount.ID != discount.ID {
		return ErrWebhookInvalid
	}

	raw, err := json.Marshal(discount)
	if err != nil {
		return err
	}

	var wire struct {
		Source struct {
			Type   string          `json:"type"`
			Coupon json.RawMessage `json:"coupon"`
		} `json:"source"`
	}

	if err := json.Unmarshal(raw, &wire); err != nil {
		return err
	}

	if wire.Source.Type != "coupon" ||
		launchStripeReferenceID(wire.Source.Coupon) != couponID {
		return ErrWebhookInvalid
	}

	if err := verifyLaunchDiscountPretaxCredits(
		invoice.TotalPretaxCreditAmounts,
		discount.ID,
		amount.Amount,
	); err != nil {
		return err
	}

	for _, tax := range invoice.TotalTaxes {
		if tax == nil || tax.Amount != 0 {
			return ErrWebhookInvalid
		}
	}

	return nil
}

func (s *Service) executeLaunchRenewalInvoice(
	ctx context.Context,
	invoice *stripe.Invoice,
	subscription *stripe.Subscription,
	authorization launchRenewalAuthorization,
) error {
	if !launchDiscountCheckoutReleased {
		return ErrLaunchDiscountNotReady
	}

	repo, ok := s.repo.(launchRenewalPaymentRepository)
	if !ok {
		return ErrLaunchDiscountNotReady
	}

	reader, ok := s.repo.(launchRenewalAuthorizationReader)
	if !ok {
		return ErrLaunchDiscountNotReady
	}

	if err := verifyLaunchRenewalLine(
		invoice, subscription, authorization,
	); err != nil {
		return err
	}

	invoiceAt := time.Unix(invoice.Created, 0).UTC()

	fresh, err := reader.GetLaunchRenewalAuthorization(
		ctx,
		authorization.CustomerID,
		authorization.SubscriptionID,
		invoiceAt,
	)
	if err != nil {
		return err
	}

	if fresh.UserID != authorization.UserID ||
		fresh.PlanID != authorization.PlanID ||
		fresh.PriceID != authorization.PriceID ||
		!fresh.Decision.DiscountRequired {
		return ErrLaunchDiscountNotReady
	}

	authorization = fresh
	money := authorization.Decision.Authorization

	requestID, err := launchRenewalRequestID(invoice.ID)
	if err != nil {
		return err
	}

	productID, err := retrieveCommercialStripePrice(
		authorization.PriceID,
		money.BaseAmountPence,
		"monthly",
	)
	if err != nil {
		return err
	}

	now := time.Now().UTC()

	// Retrieve or reserve the immutable renewal payment.
	reservation, err := repo.ReserveLaunchRenewal(
		ctx,
		requestID,
		invoice.ID,
		productID,
		invoiceAt,
		authorization,
	)
	if err != nil {
		return err
	}

	if err := verifyLaunchRenewalRecoveryBinding(
		reservation,
		requestID,
		invoice.ID,
		productID,
		authorization,
	); err != nil {
		return err
	}

	action, err := resolveLaunchRenewalRecoveryAction(
		reservation,
		invoice,
		authorization,
		now,
	)
	if err != nil {
		return err
	}

	switch action {
	case launchRenewalAlreadyPaid,
		launchRenewalAwaitPayment:
		return nil
	}

	updated := invoice
	couponID := reservation.CouponID

	if action == launchRenewalResumeCoupon {
		// Validate the original draft before external writes.
		if _, err := buildLaunchRenewalInvoiceUpdate(
			invoice,
			authorization,
			"pending_coupon",
			requestID,
			time.Now().UTC(),
		); err != nil {
			return err
		}

		hold := &stripe.InvoiceParams{
			AutoAdvance: stripe.Bool(false),
		}

		hold.Context = ctx
		hold.SetIdempotencyKey(
			"jobira-renewal-hold-" + requestID,
		)

		held, err := stripeinvoice.Update(
			invoice.ID,
			hold,
		)
		if err != nil {
			return err
		}

		if held == nil ||
			held.ID != invoice.ID ||
			held.AutoAdvance ||
			string(held.Status) != "draft" {
			return ErrWebhookInvalid
		}

		if err := verifyLaunchRenewalLine(
			held,
			subscription,
			authorization,
		); err != nil {
			return err
		}

		if _, err := buildLaunchRenewalInvoiceUpdate(
			held,
			authorization,
			"pending_coupon",
			requestID,
			time.Now().UTC(),
		); err != nil {
			return err
		}

		couponParams, err := buildLaunchStripeCoupon(
			money,
			productID,
			requestID,
			time.Now().UTC(),
		)
		if err != nil {
			return err
		}

		couponParams.Context = ctx

		coupon, err := stripecoupon.New(couponParams)
		if err != nil {
			return err
		}

		if coupon == nil ||
			coupon.ID == "" ||
			!coupon.Valid ||
			coupon.AmountOff != money.DiscountAmountPence ||
			string(coupon.Currency) != "gbp" ||
			string(coupon.Duration) != "once" ||
			coupon.MaxRedemptions != 1 ||
			money.DiscountEndsAt == nil ||
			coupon.RedeemBy != money.DiscountEndsAt.Unix() {
			return ErrWebhookInvalid
		}

		if err := repo.BindLaunchRenewalCoupon(
			ctx,
			requestID,
			invoice.ID,
			coupon.ID,
		); err != nil {
			return err
		}

		couponID = coupon.ID
		reservation.CouponID = couponID
		reservation.Status = "coupon_created"

		updated = held
		action = launchRenewalApplyCoupon
	}

	if action == launchRenewalApplyCoupon {
		// Reuse the persisted coupon instead of creating
		// another coupon for an interrupted payment.
		if couponID == "" {
			return ErrWebhookInvalid
		}

		params, err := buildLaunchRenewalInvoiceUpdate(
			updated,
			authorization,
			couponID,
			requestID,
			time.Now().UTC(),
		)
		if err != nil {
			return err
		}

		params.Context = ctx

		updated, err = stripeinvoice.Update(
			invoice.ID,
			params,
		)
		if err != nil {
			return err
		}

		if err := verifyLaunchRenewalUpdatedInvoice(
			updated,
			invoice.ID,
			couponID,
			requestID,
			authorization,
		); err != nil {
			return err
		}

		action = launchRenewalPersistSubmission
	}

	if action == launchRenewalPersistSubmission {
		if err := verifyLaunchRenewalUpdatedInvoice(
			updated,
			invoice.ID,
			couponID,
			requestID,
			authorization,
		); err != nil {
			return err
		}

		if err := verifyLaunchRenewalLine(
			updated,
			subscription,
			authorization,
		); err != nil {
			return err
		}

		if err := repo.MarkLaunchRenewalSubmitted(
			ctx,
			requestID,
			invoice.ID,
			couponID,
		); err != nil {
			return err
		}

		reservation.Status = "submitted"
		action = launchRenewalReleaseCollection
	}

	if action != launchRenewalReleaseCollection {
		return ErrLaunchDiscountNotReady
	}

	if reservation.Status != "submitted" ||
		reservation.CouponID != couponID ||
		couponID == "" {
		return ErrWebhookInvalid
	}

	if err := verifyLaunchRenewalLine(
		updated,
		subscription,
		authorization,
	); err != nil {
		return err
	}

	// The persisted submission has succeeded. Collection is
	// still subject to the global promotional release gate.
	reservation.Status = "submitted"
	reservation.CouponID = couponID

	releaseParams, err := authorizeLaunchRenewalFinalization(
		updated,
		subscription,
		reservation,
		authorization,
		time.Now().UTC(),
	)
	if err != nil {
		return err
	}

	releaseParams.Context = ctx

	released, err := stripeinvoice.Update(
		invoice.ID, releaseParams,
	)
	if err != nil {
		return err
	}

	if released == nil ||
		released.ID != invoice.ID ||
		released.Customer == nil ||
		released.Customer.ID != authorization.CustomerID ||
		released.Metadata["launch_request_id"] != requestID ||
		released.Total != money.PayableAmountPence ||
		!released.AutoAdvance {
		return ErrWebhookInvalid
	}

	return nil
}

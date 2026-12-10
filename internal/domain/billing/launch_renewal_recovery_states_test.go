package billing

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stripe/stripe-go/v86"
)

func TestLaunchRenewalRecoveryStates(t *testing.T) {
	cases := []struct {
		name          string
		ledger        string
		invoiceStatus string
		discounted    bool
		autoAdvance   bool
		mutate        func(*launchRenewalReservation, *stripe.Invoice)
		expected      launchRenewalRecoveryAction
	}{
		{
			"reserved_resume",
			"reserved", "draft", false, true,
			nil, launchRenewalResumeCoupon,
		},
		{
			"reserved_held_resume",
			"reserved", "draft", false, false,
			nil, launchRenewalResumeCoupon,
		},
		{
			"coupon_bound_resume",
			"coupon_created", "draft", false, false,
			nil, launchRenewalApplyCoupon,
		},
		{
			"discount_applied_before_submission",
			"coupon_created", "draft", true, false,
			nil, launchRenewalPersistSubmission,
		},
		{
			"submitted_before_collection",
			"submitted", "draft", true, false,
			nil, launchRenewalReleaseCollection,
		},
		{
			"collection_already_released",
			"submitted", "draft", true, true,
			nil, launchRenewalAwaitPayment,
		},
		{
			"open_invoice_await_payment",
			"submitted", "open", true, true,
			nil, launchRenewalAwaitPayment,
		},
		{
			"paid_invoice_await_webhook",
			"submitted", "paid", true, true,
			nil, launchRenewalAwaitPayment,
		},
		{
			"paid_ledger_replay",
			"paid", "paid", true, true,
			nil, launchRenewalAlreadyPaid,
		},
		{
			"paid_ledger_wrong_amount",
			"paid", "paid", true, true,
			func(r *launchRenewalReservation, i *stripe.Invoice) {
				i.AmountPaid++
			}, "",
		},
		{
			"paid_ledger_wrong_status",
			"paid", "open", true, true,
			nil, "",
		},
		{
			"discount_without_bound_coupon",
			"reserved", "draft", true, false,
			nil, "",
		},
		{
			"collection_before_submission",
			"coupon_created", "draft", true, true,
			nil, "",
		},
		{
			"finalized_before_submission",
			"coupon_created", "open", true, true,
			nil, "",
		},
		{
			"submitted_wrong_coupon",
			"submitted", "draft", true, false,
			func(r *launchRenewalReservation, i *stripe.Invoice) {
				r.CouponID = "coupon_other"
			}, "",
		},
		{
			"submitted_wrong_request",
			"submitted", "draft", true, false,
			func(r *launchRenewalReservation, i *stripe.Invoice) {
				i.Metadata["launch_request_id"] = "other_request"
			}, "",
		},
		{
			"submitted_wrong_discount_amount",
			"submitted", "draft", true, false,
			func(r *launchRenewalReservation, i *stripe.Invoice) {
				i.TotalDiscountAmounts[0].Amount++
			}, "",
		},
		{
			"submitted_wrong_total",
			"submitted", "draft", true, false,
			func(r *launchRenewalReservation, i *stripe.Invoice) {
				i.Total++
			}, "",
		},
		{
			"expired_ledger",
			"expired", "draft", true, false,
			nil, "",
		},
		{
			"failed_ledger",
			"failed", "draft", true, false,
			nil, "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reservation, invoice, authorization, now :=
				launchRenewalRecoveryFixture(t)

			reservation.Status = tc.ledger

			if tc.ledger != "reserved" {
				reservation.CouponID = "coupon_test"
			}

			if tc.discounted {
				raw := []byte(`{
                    "id":"in_test",
                    "customer":"cus_test",
                    "parent":{
                        "type":"subscription_details",
                        "subscription_details":{
                            "subscription":"sub_test"
                        }
                    },
                    "billing_reason":"subscription_cycle",
                    "currency":"gbp",
                    "status":"draft",
                    "subtotal":899,
                    "total":719,
                    "amount_due":719,
                    "amount_paid":0,
                    "metadata":{
                        "launch_request_id":"launch-renewal-in_test"
                    },
                    "discounts":[{
                        "id":"di_test",
                        "source":{
                            "type":"coupon",
                            "coupon":{
                                "id":"coupon_test"
                            }
                        }
                    }],
                    "total_discount_amounts":[{
                        "amount":180,
                        "discount":"di_test"
                    }]
                }`)

				invoice = &stripe.Invoice{}

				if err := json.Unmarshal(raw, invoice); err != nil {
					t.Fatal(err)
				}
			}

			invoice.Status = stripe.InvoiceStatus(
				tc.invoiceStatus,
			)

			invoice.AutoAdvance = tc.autoAdvance

			if tc.invoiceStatus == "paid" {
				invoice.AmountPaid = 719
			}

			if tc.mutate != nil {
				tc.mutate(reservation, invoice)
			}

			action, err := resolveLaunchRenewalRecoveryAction(
				reservation,
				invoice,
				authorization,
				now,
			)

			if tc.expected == "" {
				if err == nil {
					t.Fatalf(
						"unsafe recovery accepted: %s",
						action,
					)
				}
				return
			}

			if err != nil || action != tc.expected {
				t.Fatalf(
					"expected %s, got %s: %v",
					tc.expected,
					action,
					err,
				)
			}
		})
	}
}

func TestLaunchRenewalRecoveryDeadline(t *testing.T) {
	reservation, invoice, authorization, _ :=
		launchRenewalRecoveryFixture(t)

	_, err := resolveLaunchRenewalRecoveryAction(
		reservation,
		invoice,
		authorization,
		reservation.DiscountEndsAt.Add(time.Second),
	)

	if err == nil {
		t.Fatal("expired recovery accepted")
	}
}

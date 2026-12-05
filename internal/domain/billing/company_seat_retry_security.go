package billing

func validateCompanySeatRetryPreparation(
	original companySeatPurchasePreparation,
	current *companySeatPurchasePreparation,
) error {
	if current == nil ||
		original.UserID != current.UserID ||
		original.PlanID != current.PlanID ||
		original.CustomerID != current.CustomerID ||
		original.SubscriptionID != current.SubscriptionID ||
		original.SeatItemID != current.SeatItemID ||
		original.SeatPriceID != current.SeatPriceID ||
		original.Interval != current.Interval ||
		original.CurrentQuantity != current.CurrentQuantity ||
		original.RequestedQuantity != current.RequestedQuantity ||
		original.UnitAmountPence != current.UnitAmountPence ||
		!original.PeriodEnd.Equal(current.PeriodEnd) {
		return ErrCompanySeatPurchaseConflict
	}

	return nil
}

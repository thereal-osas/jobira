package payg

func applyCurrentCheckoutFixturePrice(payment *PostingPayment) {
	if payment == nil {
		panic("missing checkout payment fixture")
	}

	switch payment.JobType {
	case JobTypeDomestic:
		payment.AmountPence = 299
	case JobTypeDeepClean:
		payment.AmountPence = 399
	case JobTypeEndOfTenancy:
		payment.AmountPence = 499
	case JobTypeAirbnb:
		payment.AmountPence = 499
	case JobTypeCommercial:
		payment.AmountPence = 699
	default:
		panic("unsupported checkout fixture category")
	}
}

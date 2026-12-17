package adminaccess

type Permission string

const (
	UsersRead                Permission = "users.read"
	UsersModerate            Permission = "users.moderate"
	JobsRead                 Permission = "jobs.read"
	JobsModerate             Permission = "jobs.moderate"
	ApplicationsRead         Permission = "applications.read"
	ApplicationsModerate     Permission = "applications.moderate"
	BookingsRead             Permission = "bookings.read"
	ReportsRead              Permission = "reports.read"
	ReportsModerate          Permission = "reports.moderate"
	MediaModerate            Permission = "media.moderate"
	SubscriptionStatusRead   Permission = "subscriptions.status.read"
	OperationalAnalyticsRead Permission = "analytics.operations.read"
	VerificationsReview      Permission = "verifications.review"
)

func IsAssignable(permission Permission) bool {
	switch permission {
	case UsersRead,
		UsersModerate,
		JobsRead,
		JobsModerate,
		ApplicationsRead,
		ApplicationsModerate,
		BookingsRead,
		ReportsRead,
		ReportsModerate,
		MediaModerate,
		SubscriptionStatusRead,
		OperationalAnalyticsRead,
		VerificationsReview:
		return true
	default:
		return false
	}
}

type Access struct {
	Restricted  bool
	Enabled     bool
	Permissions map[Permission]bool
}

func (a Access) Allows(permission Permission) bool {
	if !a.Enabled || !IsAssignable(permission) {
		return false
	}

	return a.Permissions[permission]
}

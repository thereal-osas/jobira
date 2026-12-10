# Jobira API Source Inventory

Source-based inventory of routing declarations.
Nested route prefixes must be resolved during frontend integration.
This is not a complete OpenAPI specification.

## Release Gates

- internal/app/routes.go:138 - const propertyReadinessReleased = false
- internal/app/routes.go:151 - const householdCleaningMemoryReleased = false
- internal/app/routes.go:417 - const legacyJobMessagingReleased = false
- internal/app/routes.go:433 - const companyTalentPoolReleased = false
- internal/app/routes.go:564 - const recruitmentIntelligenceReleased = false
- internal/app/routes.go:580 - const companyWorkforceReleased = false
- internal/app/routes.go:597 - const smallTeamIntelligenceReleased = false
- internal/app/routes.go:614 - const duoIntelligenceReleased = false
- internal/app/routes.go:658 - const dealFlowReleased = false
- internal/app/routes.go:678 - const automaticTranslationReleased = false
- internal/app/routes.go:733 - const dbsClientAccessReleased = false
- internal/app/routes.go:919 - const adminCommandCentreReleased = false
- internal/app/routes.go:977 - const professionalPassportReleased = false
- internal/domain/billing/commercial_referral_bridge.go:16 - const commercialReferralBillingReleased = false
- internal/domain/billing/launch_checkout_execution.go:17 - const launchDiscountCheckoutReleased = false
- internal/domain/bookings/lifetime_rewards.go:10 - const lifetimeBookingRewardsReleased = false
- internal/domain/reputation/lifetime_reliability_integration.go:8 - const lifetimeReliabilityRewardsReleased = false
- internal/domain/reputation/service.go:965 - const lifetimeLeaderboardReleased = false
- internal/domain/verifications/xp_milestones.go:97 - const lifetimeCredentialRewardsReleased = false

## Routing Declarations

### internal/app/app.go

- Line 36: r.Use(middleware.RequestID)
- Line 37: r.Use(middleware.Logger)
- Line 38: r.Use(middleware.Recover)
- Line 39: r.Use(rateLimiter.Middleware)

### internal/app/routes.go

- Line 73: a.R.Get("/", func(w http.ResponseWriter, r *http.Request) {
- Line 214: a.R.Group(func(r chi.Router) {
- Line 215: r.Use(authMiddleware)
- Line 216: r.Use(jobpulsedomain.RequireJobPulse(
- Line 925: a.R.With(authMiddleware, adminOnlyMiddleware).

### internal/domain/admin/handler.go

- Line 385: Search:      query.Get("search"),
- Line 386: Status:      query.Get("status"),
- Line 387: JobType:     query.Get("job_type"),
- Line 388: ListingType: query.Get("listing_type"),
- Line 391: if rawClientID := query.Get("client_id"); rawClientID != "" {
- Line 405: if rawLimit := query.Get("limit"); rawLimit != "" {
- Line 415: if rawOffset := query.Get("offset"); rawOffset != "" {
- Line 449: Search:    query.Get("search"),
- Line 450: Location:  query.Get("location"),
- Line 451: SortBy:    query.Get("sort_by"),
- Line 452: SortOrder: query.Get("sort_order"),
- Line 455: if rawVerified := query.Get("verified"); rawVerified != "" {
- Line 467: if rawLimit := query.Get("limit"); rawLimit != "" {
- Line 479: if rawOffset := query.Get("offset"); rawOffset != "" {
- Line 498: Search:        query.Get("search"),
- Line 499: Role:          query.Get("role"),
- Line 500: AccountStatus: query.Get("account_status"),
- Line 503: if rawLimit := query.Get("limit"); rawLimit != "" {
- Line 513: if rawOffset := query.Get("offset"); rawOffset != "" {

### internal/domain/admin/routes.go

- Line 15: r.Route("/admin", func(r chi.Router) {
- Line 16: r.Use(authMiddleware)
- Line 17: r.Use(adminOnlyMiddleware)
- Line 19: r.Get("/dashboard", handler.Dashboard)
- Line 20: r.Get("/users", handler.ListUsers)
- Line 21: r.Get("/jobs", handler.ListJobs)
- Line 22: r.Get("/reputation/leaderboard", handler.ReputationLeaderboard)
- Line 23: r.Post("/users/{userID}/suspend", handler.SuspendUser)
- Line 24: r.Patch("/users/{userID}/reactivate", handler.ReactivateUser)
- Line 25: r.Post("/media/{mediaID}/approve", handler.ApprovedMedia)
- Line 26: r.Post("/media/{mediaID}/reject", handler.RejectMedia)

### internal/domain/adminmoderation/routes.go

- Line 15: r.Route("/admin/moderation", func(r chi.Router) {
- Line 16: r.Use(authMiddleware)
- Line 17: r.Use(adminOnlyMiddleware)
- Line 19: r.Get("/reports", handler.ListReports)
- Line 20: r.Get("/reports/open", handler.ListOpenReports)
- Line 21: r.Patch("/reports/{reportID}", handler.UpdatedReportStatus)
- Line 22: r.Get("/blocked-cleaners", handler.ListBlockCleaners)
- Line 23: r.Get("/no-shows", handler.ListNoShowReviews)

### internal/domain/adminsubscriptions/routes.go

- Line 15: r.Route("/admin/subscriptions", func(r chi.Router) {
- Line 16: r.Use(authMiddleware)
- Line 17: r.Use(adminOnlyMiddleware)
- Line 19: r.Get("/plans", handler.ListPlans)
- Line 20: r.Post("/plans", handler.CreatePlan)
- Line 21: r.Put("/plans/{planID}", handler.UpdatePlan)
- Line 22: r.Delete("/plans/{planID}", handler.DisablePlan)
- Line 24: r.Get("/users", handler.ListUserSubscriptions)
- Line 25: r.Get("/users/{userID}", handler.GetUserSubscriptions)
- Line 26: r.Patch("/users/{userID}", handler.UpdateUserSubscription)

### internal/domain/analytics/routes.go

- Line 15: r.Route("/admin/analytics", func(r chi.Router) {
- Line 16: r.Use(authMiddleware)
- Line 17: r.Use(adminOnlyMiddleware)
- Line 19: r.Get("/dashboard", handler.Dashboard)

### internal/domain/applications/routes.go

- Line 14: r.Route("/applications", func(r chi.Router) {
- Line 15: r.Use(authMiddleware)
- Line 17: r.Post("/jobs/{jobID}", handler.Apply)
- Line 18: r.Get("/mine", handler.ListMine)
- Line 19: r.Get("/jobs/{jobID}", handler.ListForJob)
- Line 20: r.Get("/{id}", handler.GetByID)
- Line 21: r.Patch("/{id}/status", handler.UpdateStatus)
- Line 22: r.Patch("/{id}/withdraw", handler.Withdraw)

### internal/domain/applicationtimeline/routes.go

- Line 14: r.Route(
- Line 17: r.Use(authMiddleware)
- Line 19: r.Get(

### internal/domain/auth/routes.go

- Line 6: r.Route("/auth", func(r chi.Router) {
- Line 7: r.Post("/register", handler.Register)
- Line 8: r.Post("/login", handler.Login)

### internal/domain/availability/handler.go

- Line 270: err = h.service.Delete(
- Line 678: r.URL.Query().Get("from"),
- Line 682: r.URL.Query().Get("to"),
- Line 722: r.URL.Query().Get("from"),
- Line 733: r.URL.Query().Get("days"),

### internal/domain/availability/routes.go

- Line 14: r.Route("/availability", func(r chi.Router) {
- Line 17: r.Get(
- Line 22: r.Get(
- Line 27: r.Get(
- Line 32: r.Group(func(r chi.Router) {
- Line 33: r.Use(authMiddleware)
- Line 36: r.Post(
- Line 41: r.Post(
- Line 46: r.Get(
- Line 52: r.Get(
- Line 57: r.Put(
- Line 63: r.Post(
- Line 68: r.Post(
- Line 73: r.Get(
- Line 78: r.Delete(
- Line 84: r.Post(
- Line 89: r.Delete(
- Line 95: r.Post(
- Line 100: r.Get(
- Line 105: r.Delete(
- Line 111: r.Get(
- Line 116: r.Put(
- Line 121: r.Delete(

### internal/domain/availability/service.go

- Line 191: return s.repo.Delete(ctx, id)

### internal/domain/availablenow/handler.go

- Line 202: Location: r.URL.Query().Get(
- Line 206: JobType: r.URL.Query().Get(
- Line 210: VerifiedOnly: r.URL.Query().Get(
- Line 214: DBSRequired: r.URL.Query().Get(
- Line 220: r.URL.Query().Get(
- Line 241: r.URL.Query().Get(
- Line 259: if raw := r.URL.Query().Get(

### internal/domain/availablenow/routes.go

- Line 14: r.Route("/available-now", func(r chi.Router) {
- Line 16: r.Get("/cleaners", handler.Search)
- Line 19: r.Group(func(r chi.Router) {
- Line 20: r.Use(authMiddleware)
- Line 22: r.Post("/me", handler.SetMine)
- Line 23: r.Get("/me", handler.GetMine)
- Line 24: r.Delete("/me", handler.DisableMine)

### internal/domain/billing/commercial_referral_checkout_retry.go

- Line 222: session, err := stripesession.Get(

### internal/domain/billing/commercial_referral_discounted_invoice.go

- Line 291: subscription, err := stripesubscription.Get(
- Line 369: session, err = stripesession.Get(

### internal/domain/billing/commercial_referral_execution.go

- Line 269: coupon, err = stripecoupon.Get(

### internal/domain/billing/commercial_referral_finalization_service.go

- Line 86: invoice, err := stripeinvoice.Get(
- Line 97: subscription, err := stripesubscription.Get(

### internal/domain/billing/commercial_referral_reconciliation.go

- Line 261: session, err = (&stripesession.Client{B: stripe.GetBackend(stripe.APIBackend), Key: s.cfg.SecretKey}).Get(a.SessionID, params)
- Line 272: invoice, err = (&stripeinvoice.Client{B: stripe.GetBackend(stripe.APIBackend), Key: s.cfg.SecretKey}).Get(a.InvoiceID, params)
- Line 286: coupon, err := (&stripecoupon.Client{B: stripe.GetBackend(stripe.APIBackend), Key: s.cfg.SecretKey}).Get(

### internal/domain/billing/commercial_referral_renewal_route.go

- Line 37: invoice, err := stripeinvoice.Get(
- Line 122: subscription, err := stripesubscription.Get(

### internal/domain/billing/commercial_referral_reversal_webhook.go

- Line 69: current, err := dispute.Get(payload.ID, params)
- Line 103: currentCharge, err := charge.Get(chargeID, chargeParams)
- Line 194: currentInvoice, err := invoice.Get(

### internal/domain/billing/commercial_referral_webhook.go

- Line 263: invoice, err := stripeinvoice.Get(

### internal/domain/billing/company_seat_payment_recovery.go

- Line 184: invoice, err := stripeinvoice.Get(
- Line 209: current, err := s.subscriptionRetriever.Get(

### internal/domain/billing/company_seat_purchase.go

- Line 283: subscription, err := s.subscriptionRetriever.Get(

### internal/domain/billing/company_seat_purchase_execution.go

- Line 255: current, err := s.subscriptionRetriever.Get(

### internal/domain/billing/customer_reconciliation.go

- Line 67: stripeCustomer, err := customer.Get(stripeCustomerID, nil)

### internal/domain/billing/handler.go

- Line 161: signatureHeader := r.Header.Get("Stripe-Signature")

### internal/domain/billing/launch_checkout_activation.go

- Line 108: subscription, err := s.subscriptionRetriever.Get(
- Line 119: invoice, err := stripeinvoice.Get(

### internal/domain/billing/launch_paid_renewal_webhook.go

- Line 147: invoice, err := stripeinvoice.Get(
- Line 169: subscription, err := s.subscriptionRetriever.Get(

### internal/domain/billing/launch_renewal_webhook.go

- Line 72: invoice, err := stripeinvoice.Get(
- Line 126: subscription, err := s.subscriptionRetriever.Get(

### internal/domain/billing/launch_stripe_price.go

- Line 59: price, err := stripeprice.Get(priceID, nil)

### internal/domain/billing/plan_retirement_checkout.go

- Line 56: session, err := client.Get(

### internal/domain/billing/routes.go

- Line 14: r.Route("/billing", func(r chi.Router) {
- Line 15: r.Use(authMiddleware)
- Line 17: r.Post("/checkout", handler.CreateCheckoutSession)
- Line 18: r.Post("/portal", handler.CreateBillingPortalSession)
- Line 19: r.Post("/promo/validate", handler.ValidatePromoCode)
- Line 20: r.Post("/company/seats/purchase", handler.PurchaseCompanySeats)
- Line 23: r.Post("/stripe/webhook", handler.StripeWebhook)

### internal/domain/billing/service.go

- Line 68: return subscription.Get(
- Line 275: recoveredCustomer, err := customer.Get(
- Line 305: stripeCustomer, err := customer.Get(
- Line 641: stripeSubscription, err := s.subscriptionRetriever.Get(
- Line 734: currentSubscription, err := s.subscriptionRetriever.Get(
- Line 776: currentSubscription, err := s.subscriptionRetriever.Get(
- Line 932: s.subscriptionRetriever.Get(
- Line 1123: currentSubscription, err := s.subscriptionRetriever.Get(

### internal/domain/blockedcleaners/routes.go

- Line 14: r.Route("/block-cleaners", func(r chi.Router) {
- Line 15: r.Use(authMiddleware)
- Line 17: r.Post("/{cleanerID}", handler.Block)
- Line 18: r.Delete("/{cleanerID}", handler.Unblock)
- Line 19: r.Get("/me", handler.ListMine)

### internal/domain/blockedcleaners/service.go

- Line 54: return s.repo.Delete(ctx, clientID, cleanerID)

### internal/domain/bookings/routes.go

- Line 14: r.Route("/bookings", func(r chi.Router) {
- Line 15: r.Use(authMiddleware)
- Line 17: r.Post("/", handler.Create)
- Line 18: r.Get("/me", handler.ListMine)
- Line 21: r.Post("/recurring", handler.CreateRecurring)
- Line 22: r.Post("/recurring/{seriesID}/cancel", handler.CancelRecurring)
- Line 23: r.Get("/{bookingID}", handler.GetByID)
- Line 26: r.Get("/{bookingID}/rate-agreement", handler.GetRateAgreement)
- Line 27: r.Put("/{bookingID}/rate-agreement", handler.UpsertRateAgreement)
- Line 28: r.Post("/{bookingID}/rate-agreement/approve", handler.ApproveRateAgreement)
- Line 30: r.Patch("/{bookingID}/confirm", handler.Confirm)
- Line 31: r.Patch("/{bookingID}/start", handler.Start)
- Line 32: r.Patch("/{bookingID}/complete", handler.Complete)
- Line 33: r.Patch("/{bookingID}/cancel", handler.Cancel)
- Line 34: r.Patch("/{bookingID}/close", handler.Close)
- Line 37: r.Post("/{bookingID}/no-show", handler.ReportNoShow)
- Line 38: r.Post("/{bookingID}/no-show/respond", handler.RespondToNoShow)
- Line 39: r.Patch("/{bookingID}/no-show/review", handler.ReviewNoShow)

### internal/domain/bookingtimeline/routes.go

- Line 14: r.Route("/booking-timeline", func(r chi.Router) {
- Line 15: r.Use(authMiddleware)
- Line 17: r.Get("/{bookingID}", handler.GetByBookingID)

### internal/domain/chat/handler.go

- Line 156: limit := parseIntQuery(r.URL.Query().Get("limit"), 50)
- Line 157: offset := parseIntQuery(r.URL.Query().Get("offset"), 0)

### internal/domain/chat/routes.go

- Line 14: router.Route("/chat", func(r chi.Router) {
- Line 15: r.Use(authMiddleware)
- Line 17: r.Post("/conversations", handler.CreateConversation)
- Line 18: r.Get("/conversations", handler.ListConversations)
- Line 20: r.Get(
- Line 25: r.Post(
- Line 30: r.Get(
- Line 35: r.Post(

### internal/domain/chat/translation_handler.go

- Line 115: router.Route("/chat-language", func(r chi.Router) {
- Line 116: r.Use(authMiddleware)
- Line 117: r.Get("/me", handler.GetPreference)
- Line 118: r.Put("/me", handler.SavePreference)

### internal/domain/cleanerdashboard/routes.go

- Line 14: r.Route("/cleaner-dashboard", func(r chi.Router) {
- Line 15: r.Use(authMiddleware)
- Line 17: r.Get("/me", handler.Me)

### internal/domain/cleanerprogression/routes.go

- Line 14: r.Route("/cleaner-progression", func(r chi.Router) {
- Line 15: r.Use(authMiddleware)
- Line 17: r.Get("/me", handler.GetMine)

### internal/domain/cleanerreports/routes.go

- Line 14: r.Route("/cleaner-reports", func(r chi.Router) {
- Line 15: r.Use(authMiddleware)
- Line 17: r.Post("/{cleanerID}", handler.Create)
- Line 18: r.Get("/me", handler.ListMine)

### internal/domain/cleaningteam/routes.go

- Line 14: r.Route(
- Line 17: r.Use(authMiddleware)
- Line 19: r.Get(

### internal/domain/clientdashboard/routes.go

- Line 14: r.Route("/client-dashboard", func(r chi.Router) {
- Line 15: r.Use(authMiddleware)
- Line 17: r.Get("/me", handler.Me)

### internal/domain/clientnotes/handler.go

- Line 135: err = h.service.Delete(r.Context(), noteID, currentUser.UserID)

### internal/domain/clientnotes/routes.go

- Line 14: r.Route("/cleaners", func (r chi.Router)  {
- Line 15: r.Use(authMiddleware)
- Line 17: r.Post("/{cleanerID}/notes", handler.Create)
- Line 18: r.Get("/{cleanerID}/notes", handler.GetByCleaner)
- Line 21: r.Route("/notes", func(r chi.Router) {
- Line 22: r.Use(authMiddleware)
- Line 24: r.Put("/{noteID}", handler.Update)
- Line 25: r.Delete("/{noteID}", handler.Delete)

### internal/domain/clientnotes/service.go

- Line 59: return s.repo.Delete(ctx, noteID, clientID)

### internal/domain/companyaccounts/company_workforce_handler.go

- Line 121: r.URL.Query().Get("start_at"),
- Line 126: r.URL.Query().Get("end_at"),
- Line 130: r.URL.Query().Get("required_members"),
- Line 197: r.Route(
- Line 200: r.Use(authMiddleware)
- Line 202: r.Get("/dashboard", h.Dashboard)
- Line 203: r.Get("/capacity", h.Capacity)
- Line 204: r.Get("/talent-pool", h.TalentPool)

### internal/domain/companyaccounts/duo_intelligence_handler.go

- Line 150: r.URL.Query().Get("start_at"),
- Line 155: r.URL.Query().Get("end_at"),
- Line 200: r.Route(
- Line 203: r.Use(authMiddleware)
- Line 205: r.Get("/dashboard", h.Dashboard)
- Line 206: r.Get("/availability", h.Availability)

### internal/domain/companyaccounts/routes.go

- Line 14: r.Route(
- Line 17: r.Use(
- Line 22: r.Post(
- Line 28: r.Get(
- Line 34: r.Get(
- Line 39: r.Post(
- Line 44: r.Delete(
- Line 50: r.Patch(
- Line 56: r.Patch(

### internal/domain/companyaccounts/small_team_intelligence_handler.go

- Line 97: r.URL.Query().Get("start_at"),
- Line 102: r.URL.Query().Get("end_at"),
- Line 106: r.URL.Query().Get("required_members"),
- Line 151: r.Route(
- Line 154: r.Use(authMiddleware)
- Line 156: r.Get("/dashboard", h.Dashboard)
- Line 157: r.Get("/capacity", h.Capacity)

### internal/domain/dealflow/handler.go

- Line 257: router.Route("/dealflow", func(r chi.Router) {
- Line 258: r.Use(authMiddleware)
- Line 260: r.Post(
- Line 265: r.Get(
- Line 270: r.Post(
- Line 275: r.Post(

### internal/domain/favorites/routes.go

- Line 14: r.Route("/favorites", func(r chi.Router) {
- Line 15: r.Use(authMiddleware)
- Line 17: r.Post("/", handler.Save)
- Line 18: r.Get("/", handler.ListMine)
- Line 19: r.Delete("/{cleanerID}", handler.Remove)

### internal/domain/favorites/service.go

- Line 108: return s.repo.Delete(

### internal/domain/favorites/talent_pool_handler.go

- Line 243: r.Route("/talent-pool", func(r chi.Router) {
- Line 244: r.Use(authMiddleware)
- Line 246: r.Get("/companies/{companyID}", h.List)
- Line 247: r.Post("/companies/{companyID}/invitations", h.Invite)
- Line 248: r.Post("/companies/{companyID}/invitations/bulk", h.InviteBulk)
- Line 249: r.Get("/me", h.List)
- Line 250: r.Post("/entries/{entryID}/respond", h.Respond)
- Line 251: r.Post("/entries/{entryID}/remove", h.Remove)
- Line 252: r.Post("/entries/{entryID}/leave", h.Leave)

### internal/domain/health/routes.go

- Line 6: r.Get("/health", handler.HealthCheck)

### internal/domain/jobalerts/handler.go

- Line 163: err = h.service.Delete(r.Context(), alertID, currentUser.UserID, currentUser.Role)

### internal/domain/jobalerts/routes.go

- Line 14: r.Route("/job-alerts", func(r chi.Router) {
- Line 15: r.Use(authMiddleware)
- Line 17: r.Post("/", handler.Create)
- Line 18: r.Get("/me", handler.ListMine)
- Line 19: r.Get("/{alertID}", handler.GetByID)
- Line 20: r.Put("/{alertID}", handler.Update)
- Line 21: r.Delete("/{alertID}", handler.Delete)

### internal/domain/jobalerts/service.go

- Line 119: return s.repo.Delete(ctx, alertID)

### internal/domain/jobinvitations/routes.go

- Line 14: r.Route("/job-invitations", func (r chi.Router)  {
- Line 15: r.Use(authMiddleware)
- Line 17: r.Post("/jobs/{jobID}", handler.Create)
- Line 18: r.Get("/sent", handler.ListSent)
- Line 19: r.Get("/me", handler.ListReceived)

### internal/domain/jobpulse/routes.go

- Line 9: r.Route(
- Line 12: r.Get(

### internal/domain/jobs/handler.go

- Line 40: if key := r.Header.Get("Idempotency-Key"); key != "" {
- Line 94: key := r.Header.Get("Idempotency-Key")
- Line 336: err = h.service.Delete(r.Context(), id, currentUser.UserID, currentUser.Role)

### internal/domain/jobs/routes.go

- Line 14: r.Route("/jobs", func(r chi.Router) {
- Line 15: r.Get("/search", handler.Search)
- Line 16: r.Get("/", handler.List)
- Line 17: r.Get("/{id}", handler.GetByID)
- Line 19: r.Group(func(r chi.Router) {
- Line 20: r.Use(authMiddleware)
- Line 22: r.Post("/", handler.Create)
- Line 23: r.Get("/mine", handler.ListMine)
- Line 24: r.Post("/{id}/duplicate", handler.Duplicate)
- Line 25: r.Patch("/{id}/status", handler.ChangeStatus)
- Line 26: r.Put("/{id}", handler.Update)
- Line 27: r.Delete("/{id}", handler.Delete)

### internal/domain/jobs/Searches.go

- Line 20: if rawBudget := r.URL.Query().Get("min_budget"); rawBudget != "" {
- Line 28: Location:    r.URL.Query().Get("location"),
- Line 29: JobType:     r.URL.Query().Get("job_type"),
- Line 30: ListingType: r.URL.Query().Get("listing_type"),

### internal/domain/jobs/service.go

- Line 722: return s.repo.Delete(ctx, id)

### internal/domain/matchscore/routes.go

- Line 14: r.Route(
- Line 17: r.Use(authMiddleware)
- Line 19: r.Get(
- Line 24: r.Get(

### internal/domain/messages/routes.go

- Line 14: r.Route("/messages", func(r chi.Router) {
- Line 15: r.Use(authMiddleware)
- Line 17: r.Post("/jobs/{jobID}", handler.Send)
- Line 18: r.Get("/jobs/{jobID}", handler.ListConversation)

### internal/domain/notifications/routes.go

- Line 14: r.Route("/notifications", func(r chi.Router) {
- Line 15: r.Use(authMiddleware)
- Line 17: r.Get("/", handler.ListMine)
- Line 18: r.Get("/unread", handler.ListUnreadMine)
- Line 19: r.Get("/count", handler.CountUnreadMine)
- Line 20: r.Patch("/read-all", handler.MarkAllAsRead)
- Line 21: r.Patch("/{id}/read", handler.MarkAsRead)

### internal/domain/payg/handler.go

- Line 179: jobType := r.URL.Query().Get("job_type")

### internal/domain/payg/routes.go

- Line 14: r.Route("/payg", (func(r chi.Router) {
- Line 15: r.Get("/fee", handler.GetPostingFee)
- Line 17: r.Group(func(r chi.Router) {
- Line 18: r.Use(authMiddleware)
- Line 20: r.Post("/payment", handler.CreatePayment)
- Line 21: r.Post("/checkout", handler.CreateCheckoutSession)

### internal/domain/preferredcleaners/routes.go

- Line 14: r.Route("/preferred-cleaners", func(r chi.Router) {
- Line 15: r.Use(authMiddleware)
- Line 17: r.Post("/", handler.Create)
- Line 18: r.Get("/me", handler.ListMine)
- Line 19: r.Delete("/{cleanerID}", handler.Remove)

### internal/domain/preferredcleaners/service.go

- Line 127: return s.repo.Delete(ctx, clientID, cleanerID)

### internal/domain/profilemedia/routes.go

- Line 15: r.Route("/profile-media", func(r chi.Router) {
- Line 18: r.Get("/users/{userID}", handler.ListByUser)
- Line 21: r.Get("/companies/{companyID}", handler.ListByCompany)
- Line 24: r.Group(func(r chi.Router) {
- Line 25: r.Use(authMiddleware)
- Line 29: r.Get("/me", handler.ListMine)
- Line 30: r.Put("/me/{mediaID}", handler.UpdateMine)
- Line 31: r.Delete("/me/{mediaID}", handler.DeleteMine)
- Line 33: r.Put(
- Line 38: r.Delete(
- Line 46: r.Post(
- Line 51: r.Post(
- Line 65: r.Route("/profile-media", func(r chi.Router) {
- Line 66: r.Use(authMiddleware)
- Line 68: r.Post(
- Line 73: r.Post(
- Line 89: r.With(authMiddleware).Post(
- Line 94: r.With(authMiddleware).Post(

### internal/domain/profilemedia/service.go

- Line 315: return s.repo.Delete(
- Line 354: return s.repo.Delete(

### internal/domain/profiles/handler.go

- Line 337: if raw := r.URL.Query().Get("min_experience"); raw != "" {
- Line 344: if raw := r.URL.Query().Get("max_hourly_rate"); raw != "" {
- Line 351: if raw := r.URL.Query().Get("max_travel_radius"); raw != "" {
- Line 360: if raw := r.URL.Query().Get("is_verified"); raw != "" {
- Line 369: Country:            r.URL.Query().Get("country"),
- Line 370: City:               r.URL.Query().Get("city"),
- Line 371: Region:             r.URL.Query().Get("region"),
- Line 372: PostcodeArea:       r.URL.Query().Get("postcode_area"),
- Line 373: AvailabilityStatus: r.URL.Query().Get("availability_status"),
- Line 374: ServicesOffered:    r.URL.Query().Get("services_offered"),

### internal/domain/profiles/passport_admin_handler.go

- Line 103: r.Route("/admin/professional-passport", func(r chi.Router) {
- Line 104: r.Use(authMiddleware)
- Line 105: r.Use(adminOnlyMiddleware)
- Line 106: r.Get("/pending-reviews", h.PendingReviews)
- Line 108: r.Post(
- Line 113: r.Post(

### internal/domain/profiles/passport_handler.go

- Line 146: if err := h.repo.Delete(r.Context(), user.UserID, entryID); err != nil {
- Line 188: r.Route("/professional-passport", func(r chi.Router) {
- Line 189: r.Use(authMiddleware)
- Line 191: r.Get("/me", h.List)
- Line 192: r.Get("/me/earnings", h.SoloEarnings)
- Line 193: r.Post("/me/experience", h.SubmitExperience)
- Line 194: r.Post("/me/references", h.SubmitReference)
- Line 195: r.Get("/me/historical-rewards", h.HistoricalRewards)
- Line 196: r.Get("/me/evidence", h.EvidenceOverview)
- Line 197: r.Post("/me/portfolio/projects", h.CreatePortfolioProject)
- Line 198: r.Post("/me/portfolio/projects/{projectID}/upload-ticket", h.PortfolioUploadTicket)
- Line 199: r.Post("/me/portfolio/projects/{projectID}/finalize", h.FinalizePortfolioMedia)
- Line 200: r.Get("/portfolio/media/{mediaID}/download", h.PortfolioDownload)
- Line 201: r.Post("/me/entries", h.Save)
- Line 202: r.Put("/me/entries/{entryID}", h.Save)
- Line 203: r.Delete("/me/entries/{entryID}", h.Delete)
- Line 204: r.Get("/users/{userID}", h.List)

### internal/domain/profiles/passport_retrieval_handler.go

- Line 48: if value := r.URL.Query().Get("limit"); value != "" {
- Line 56: if value := r.URL.Query().Get("offset"); value != "" {

### internal/domain/profiles/routes.go

- Line 15: r.Route("/profiles", func(r chi.Router) {
- Line 16: r.Use(authMiddleware)
- Line 18: r.Get("/search", handler.Search)
- Line 20: r.Post("/", handler.Create)
- Line 21: r.Get("/me", handler.GetMine)
- Line 22: r.Get("/me/strength", handler.GetMyProfileStrength)
- Line 23: r.Put("/me", handler.Update)
- Line 24: r.Patch("/me/availability", handler.UpdateAvailabilityStatus)
- Line 26: r.Get("/me/history", handler.GetFullHistory)
- Line 27: r.Get("/me/completed-jobs", handler.GetCompletedJobs)
- Line 28: r.Get("/me/cancelled-jobs", handler.GetCancelledJobs)
- Line 30: r.Get("/{userID}/new-on-jobira", handler.GetNewOnJobiraStatus)
- Line 32: r.Group(func(r chi.Router) {
- Line 33: r.Use(adminOnlyMiddleware)
- Line 35: r.Patch("/{userID}/verification", handler.UpdateVerificationStatus)

### internal/domain/propertyprofiles/cleaning_memory_handler.go

- Line 163: r.Route("/household-cleaning-memory/{propertyID}", func(r chi.Router) {
- Line 164: r.Use(authMiddleware)
- Line 166: r.Get("/", func(w http.ResponseWriter, r *http.Request) {
- Line 170: r.Put("/preferences", func(w http.ResponseWriter, r *http.Request) {
- Line 174: r.Get("/history", func(w http.ResponseWriter, r *http.Request) {
- Line 178: r.Get("/repeat/{bookingID}", func(w http.ResponseWriter, r *http.Request) {

### internal/domain/propertyprofiles/property_readiness_handler.go

- Line 147: r.Route("/property-readiness/me", func(r chi.Router) {
- Line 148: r.Use(authMiddleware)
- Line 150: r.Get("/dashboard", func(
- Line 157: r.Get("/schedule", func(

### internal/domain/propertyprofiles/routes.go

- Line 14: r.Route("/properties", func(r chi.Router) {
- Line 15: r.Use(authMiddleware)
- Line 17: r.Post("/", handler.Create)
- Line 18: r.Get("/mine", handler.ListMine)
- Line 19: r.Get("/{propertyID}", handler.GetByID)
- Line 20: r.Put("/{propertyID}", handler.Update)
- Line 21: r.Delete("/{propertyID}", handler.Archive)
- Line 24: r.Route("/companies/{companyID}/properties", func(r chi.Router) {
- Line 25: r.Use(authMiddleware)
- Line 27: r.Get("/", handler.ListCompany)

### internal/domain/recentviews/routes.go

- Line 14: r.Route("/recent-views", func(r chi.Router) {
- Line 15: r.Use(authMiddleware)
- Line 17: r.Post(
- Line 22: r.Get(
- Line 27: r.Get(

### internal/domain/recruitment/intelligence_handler.go

- Line 205: r.Route("/recruitment-intelligence/{companyID}", func(r chi.Router) {
- Line 206: r.Use(authMiddleware)
- Line 207: r.Get("/dashboard", handler.Dashboard)
- Line 208: r.Get("/performance", handler.Performance)

### internal/domain/recruitment/routes.go

- Line 14: r.Route("/recruitment", func(r chi.Router) {
- Line 15: r.Use(authMiddleware)
- Line 16: r.Post("/applications/{applicationID}/confirm", handler.ConfirmHire)

### internal/domain/referrals/routes.go

- Line 14: r.Route("/referrals", func(r chi.Router) {
- Line 15: r.Use(authMiddleware)
- Line 17: r.Post("/codes", handler.CreateCode)
- Line 18: r.Get("/codes/me", handler.ListMyCodes)
- Line 19: r.Post("/redeem", handler.Redeem)
- Line 20: r.Get("/redemptions/me", handler.ListMyRedemptions)

### internal/domain/repeatbookings/routes.go

- Line 14: r.Route("/repeat-bookings", func(r chi.Router) {
- Line 15: r.Use(authMiddleware)
- Line 17: r.Post("/cleaners/{cleanerID}", handler.Create)
- Line 18: r.Get("/me", handler.ListMine)
- Line 19: r.Post("/bookings/{bookingID}/book-again", handler.BookAgain)

### internal/domain/reports/routes.go

- Line 16: r.Route("/reports", func(r chi.Router) {
- Line 18: r.Use(authMiddleware)
- Line 20: r.Post("/", handler.Create)
- Line 21: r.Get("/me", handler.ListMine)
- Line 22: r.Get("/{reportID}", handler.GetByID)
- Line 25: r.Route("/admin/reports", func(r chi.Router) {
- Line 26: r.Use(authMiddleware)
- Line 27: r.Use(adminMiddleware)
- Line 29: r.Get("/", handler.ListAll)
- Line 30: r.Get("/open", handler.ListOpen)
- Line 31: r.Patch("/{reportID}", handler.Review)

### internal/domain/reputation/company_leaderboard_http.go

- Line 22: registerTeamLeaderboardRoutes(r.With(guards...), service)
- Line 29: r.Get(
- Line 35: if raw := req.URL.Query().Get("limit"); raw != "" {
- Line 49: if raw := req.URL.Query().Get("offset"); raw != "" {
- Line 92: r.Get(
- Line 98: if raw := req.URL.Query().Get("limit"); raw != "" {
- Line 107: if raw := req.URL.Query().Get("offset"); raw != "" {
- Line 133: r.Get(
- Line 139: if raw := req.URL.Query().Get("limit"); raw != "" {
- Line 148: if raw := req.URL.Query().Get("offset"); raw != "" {

### internal/domain/reputation/handler.go

- Line 50: SortBy:      r.URL.Query().Get("sort_by"),
- Line 51: SortOrder:   r.URL.Query().Get("sort_order"),
- Line 54: if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
- Line 63: if rawOffset := r.URL.Query().Get("offset"); rawOffset != "" {
- Line 84: SortBy:      r.URL.Query().Get("sort_by"),
- Line 85: SortOrder:   r.URL.Query().Get("sort_order"),
- Line 88: if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
- Line 98: if rawOffset := r.URL.Query().Get("offset"); rawOffset != "" {

### internal/domain/reputation/routes.go

- Line 11: r.Route("/reputation", func(r chi.Router) {
- Line 12: r.With(guards...).Get("/leaderboard", handler.ListLeaderboard)
- Line 13: r.With(guards...).Get("/leaderboard/solo", handler.ListSoloLeaderboard)
- Line 14: r.Get("/{cleanerID}", handler.GetByCleanerID)

### internal/domain/reviews/routes.go

- Line 14: r.Route("/reviews", func(r chi.Router) {
- Line 15: r.Get("/cleaners/{cleanerID}", handler.ListByCleaner)
- Line 17: r.Group(func(r chi.Router) {
- Line 18: r.Use(authMiddleware)
- Line 20: r.Post("/jobs/{jobID}", handler.Create)
- Line 21: r.Get("/me", handler.ListMine)

### internal/domain/savedjobs/handler.go

- Line 88: err = h.service.Delete(r.Context(), currentUser.UserID, jobID)

### internal/domain/savedjobs/routes.go

- Line 14: r.Route("/saved-jobs", func(r chi.Router) {
- Line 15: r.Use(authMiddleware)
- Line 17: r.Post("/", handler.Save)
- Line 18: r.Get("/me", handler.ListMine)
- Line 19: r.Delete("/{jobID}", handler.Delete)

### internal/domain/savedjobs/service.go

- Line 43: return s.repo.Delete(ctx, userID, jobID)

### internal/domain/subscriptionaccess/routes.go

- Line 14: r.Route("/subscription-access", func(r chi.Router) {
- Line 15: r.Use(authMiddleware)
- Line 17: r.Get("/me", handler.CleanerMe)
- Line 18: r.Get("/client/me", handler.ClientMe)

### internal/domain/subscriptions/routes.go

- Line 14: r.Route("/subscriptions", func(r chi.Router) {
- Line 15: r.Get("/plans", handler.ListPlans)
- Line 17: r.Group(func(r chi.Router) {
- Line 18: r.Use(authMiddleware)
- Line 20: r.Get("/me", handler.GetMine)
- Line 21: r.Post("/me", handler.CreateOrUpdateMine)
- Line 22: r.Patch("/me/status", handler.UpdateMineStatus)

### internal/domain/topoffer/handler.go

- Line 48: if raw := r.URL.Query().Get(
- Line 69: if raw := r.URL.Query().Get(

### internal/domain/topoffer/routes.go

- Line 14: r.Route("/top-offers", func(r chi.Router) {
- Line 15: r.Use(authMiddleware)
- Line 17: r.Get("/jobs/{jobID}",
- Line 21: r.Get("/applications/{applicationID}/mine",

### internal/domain/users/routes.go

- Line 14: r.Route("/user", func(r chi.Router) {
- Line 15: r.Use(authMiddleware)
- Line 17: r.Get("/me", handler.Me)

### internal/domain/verifications/dbs_access_handler.go

- Line 65: r.With(authMiddleware).Get(

### internal/domain/verifications/routes.go

- Line 15: r.Route("/verifications", func(r chi.Router) {
- Line 16: r.Use(authMiddleware)
- Line 18: r.Post("/", handler.Create)
- Line 19: r.Get("/me", handler.ListMine)
- Line 20: r.Get("/{requestID}", handler.GetByID)
- Line 23: r.Route("/companies/{companyID}/verifications", func(r chi.Router) {
- Line 24: r.Use(authMiddleware)
- Line 26: r.Post("/", handler.CreateCompanyVerification)
- Line 27: r.Get("/", handler.ListCompanyVerifications)
- Line 30: r.Route("/admin/verifications", func(r chi.Router) {
- Line 31: r.Use(authMiddleware)
- Line 32: r.Use(adminOnlyMiddleware)
- Line 34: r.Get("/", handler.ListAll)
- Line 35: r.Get("/pending", handler.ListPending)
- Line 36: r.Patch("/{requestID}", handler.Review)
- Line 51: r.Route("/verifications/uploads", func(r chi.Router) {
- Line 52: r.Use(authMiddleware)
- Line 53: r.Post("/ticket", handler.CreateMine)
- Line 56: r.Route("/companies/{companyID}/verifications/uploads", func(r chi.Router) {
- Line 57: r.Use(authMiddleware)
- Line 58: r.Post("/ticket", handler.CreateForCompany)
- Line 71: r.With(authMiddleware).Post(
- Line 76: r.With(authMiddleware).Post(

### internal/domain/workhistory/routes.go

- Line 13: r.Route(
- Line 16: r.Use(authMiddleware)
- Line 18: r.Get(
- Line 23: r.Get(

### internal/domain/workproof/handler.go

- Line 289: err = h.service.Delete(

### internal/domain/workproof/routes.go

- Line 14: r.Route(
- Line 18: r.Get(
- Line 24: r.Group(
- Line 26: r.Use(
- Line 30: r.Post(
- Line 35: r.Get(
- Line 40: r.Delete(

### internal/domain/workproof/service.go

- Line 246: return s.repo.Delete(ctx, proofID, cleanerID)

### internal/transport/http/middleware/auth.go

- Line 28: authHeader := r.Header.Get("Authorization")

## Inventory Summary

- Source files scanned: 732
- Routing declaration matches: 562
- Release gate declarations: 19
- Enabled matching release gates: 0

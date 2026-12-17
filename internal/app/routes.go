package app

import (
	"github.com/go-chi/chi/v5"
	"net/http"

	"context"
	"log"
	"time"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/translate"
	accountclosuredomain "github.com/rodrigueghenda/jobira/internal/domain/accountclosure"
	"github.com/rodrigueghenda/jobira/internal/domain/admin"
	adminaccessdomain "github.com/rodrigueghenda/jobira/internal/domain/adminaccess"
	adminmoderationdomain "github.com/rodrigueghenda/jobira/internal/domain/adminmoderation"
	adminsubscriptionsdomain "github.com/rodrigueghenda/jobira/internal/domain/adminsubscriptions"
	analyticsdomain "github.com/rodrigueghenda/jobira/internal/domain/analytics"
	applicationsdomain "github.com/rodrigueghenda/jobira/internal/domain/applications"
	applicationtimelinedomain "github.com/rodrigueghenda/jobira/internal/domain/applicationtimeline"
	"github.com/rodrigueghenda/jobira/internal/domain/auth"
	availabilitydomain "github.com/rodrigueghenda/jobira/internal/domain/availability"
	availablenowdomain "github.com/rodrigueghenda/jobira/internal/domain/availablenow"
	billingdomain "github.com/rodrigueghenda/jobira/internal/domain/billing"
	blockedcleanersdomain "github.com/rodrigueghenda/jobira/internal/domain/blockedcleaners"
	bookingsdomain "github.com/rodrigueghenda/jobira/internal/domain/bookings"
	bookingtimelinedomain "github.com/rodrigueghenda/jobira/internal/domain/bookingtimeline"
	chatdomain "github.com/rodrigueghenda/jobira/internal/domain/chat"
	cleanerdashboarddomain "github.com/rodrigueghenda/jobira/internal/domain/cleanerdashboard"
	cleanerprogressiondomain "github.com/rodrigueghenda/jobira/internal/domain/cleanerprogression"
	cleanerreportsdomain "github.com/rodrigueghenda/jobira/internal/domain/cleanerreports"
	cleaningteamdomain "github.com/rodrigueghenda/jobira/internal/domain/cleaningteam"
	clientdashboarddomain "github.com/rodrigueghenda/jobira/internal/domain/clientdashboard"
	clientnotesdomain "github.com/rodrigueghenda/jobira/internal/domain/clientnotes"
	companyaccountsdomain "github.com/rodrigueghenda/jobira/internal/domain/companyaccounts"
	dealflowdomain "github.com/rodrigueghenda/jobira/internal/domain/dealflow"
	emaildomain "github.com/rodrigueghenda/jobira/internal/domain/email"
	favoritesdomain "github.com/rodrigueghenda/jobira/internal/domain/favorites"
	"github.com/rodrigueghenda/jobira/internal/domain/geolocation"
	"github.com/rodrigueghenda/jobira/internal/domain/health"
	jobalertsdomain "github.com/rodrigueghenda/jobira/internal/domain/jobalerts"
	jobinvitationsdomain "github.com/rodrigueghenda/jobira/internal/domain/jobinvitations"
	jobpulsedomain "github.com/rodrigueghenda/jobira/internal/domain/jobpulse"
	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
	matchscoredomain "github.com/rodrigueghenda/jobira/internal/domain/matchscore"
	messagesdomain "github.com/rodrigueghenda/jobira/internal/domain/messages"
	notificationsdomain "github.com/rodrigueghenda/jobira/internal/domain/notifications"
	paygdomain "github.com/rodrigueghenda/jobira/internal/domain/payg"
	preferredcleanersdomain "github.com/rodrigueghenda/jobira/internal/domain/preferredcleaners"
	profilemediadomain "github.com/rodrigueghenda/jobira/internal/domain/profilemedia"
	profilesdomain "github.com/rodrigueghenda/jobira/internal/domain/profiles"
	propertyprofilesdomain "github.com/rodrigueghenda/jobira/internal/domain/propertyprofiles"
	recentviewsdomain "github.com/rodrigueghenda/jobira/internal/domain/recentviews"
	recruitmentdomain "github.com/rodrigueghenda/jobira/internal/domain/recruitment"
	referralsdomain "github.com/rodrigueghenda/jobira/internal/domain/referrals"
	repeatbookingsdomain "github.com/rodrigueghenda/jobira/internal/domain/repeatbookings"
	reportsdomain "github.com/rodrigueghenda/jobira/internal/domain/reports"
	reputationdomain "github.com/rodrigueghenda/jobira/internal/domain/reputation"
	reviewsdomain "github.com/rodrigueghenda/jobira/internal/domain/reviews"
	savedjobsdomain "github.com/rodrigueghenda/jobira/internal/domain/savedjobs"
	subscriptionaccessdomain "github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
	subscriptionsdomain "github.com/rodrigueghenda/jobira/internal/domain/subscriptions"
	usagedomain "github.com/rodrigueghenda/jobira/internal/domain/subscriptions/usage"
	topofferdomain "github.com/rodrigueghenda/jobira/internal/domain/topoffer"
	usersdomain "github.com/rodrigueghenda/jobira/internal/domain/users"
	verificationsdomain "github.com/rodrigueghenda/jobira/internal/domain/verifications"
	waitlistdomain "github.com/rodrigueghenda/jobira/internal/domain/waitlist"
	workhistorydomain "github.com/rodrigueghenda/jobira/internal/domain/workhistory"
	workproofdomain "github.com/rodrigueghenda/jobira/internal/domain/workproof"
	"github.com/rodrigueghenda/jobira/internal/platform/kycstorage"
	"github.com/rodrigueghenda/jobira/internal/platform/mediaupload"
	jwtsecurity "github.com/rodrigueghenda/jobira/internal/security/jwt"
	"github.com/rodrigueghenda/jobira/internal/transport/http/middleware"
)

func (a *App) registerRoutes() {
	a.R.Get("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("Jobira API is running"))
	})

	health.RegisterRoutes(a.R, health.NewHandler())
	health.RegisterReadinessRoutes(a.R, health.NewReadinessHandler(a.DB))

	jwtIssuer := jwtsecurity.NewIssuer(a.Cfg.JWTSecret)

	userRepo := usersdomain.NewSQLRepository(a.DB)
	userService := usersdomain.NewService(userRepo)

	adminAccessRepo := adminaccessdomain.NewSQLRepository(a.DB)

	resolvedAuth := func(
		issuer *jwtsecurity.Issuer,
		checker middleware.AccountStatusChecker,
	) func(http.Handler) http.Handler {
		authenticate := middleware.Auth(issuer, checker)
		resolve := adminaccessdomain.ResolveIdentity(adminAccessRepo)

		return func(next http.Handler) http.Handler {
			return authenticate(resolve(adminaccessdomain.IsolateRestrictedSession(next)))
		}
	}

	authMiddleware := resolvedAuth(
		jwtIssuer,
		userService,
	)
	blockChecker := blockedcleanersdomain.NewChecker(a.DB)

	reputationRepo := reputationdomain.NewSQLRepository(a.DB)
	reputationService := reputationdomain.NewService(reputationRepo).WithCredentialRepository(reputationdomain.NewSQLCredentialRepository(a.DB))

	adminOnlyMiddleware := adminaccessdomain.RequireSuperAdministrator(adminAccessRepo)
	adminaccessdomain.RegisterManagementRoutes(a.R, adminAccessRepo, authMiddleware)
	adminaccessdomain.RegisterOperationsRoutes(a.R, adminAccessRepo, authMiddleware)
	adminaccessdomain.RegisterOperationalModerationRoutes(a.R, adminAccessRepo, authMiddleware)
	adminaccessdomain.RegisterOperationalMediaRoutes(a.R, adminAccessRepo, authMiddleware)
	adminaccessdomain.RegisterOperationalCleanerReportRoutes(a.R, adminAccessRepo, authMiddleware)

	var emailSender emaildomain.Sender

	if a.Cfg.SMTPHost != "" &&
		a.Cfg.SMTPPort != "" &&
		a.Cfg.SMTPFrom != "" {

		emailSender = emaildomain.NewSMTPSender(
			emaildomain.SMTPConfig{
				Host:     a.Cfg.SMTPHost,
				Port:     a.Cfg.SMTPPort,
				Username: a.Cfg.SMTPUsername,
				Password: a.Cfg.SMTPPassword,
				From:     a.Cfg.SMTPFrom,
			},
		)
	} else {
		emailSender = emaildomain.NewNoopSender()
	}

	emailService := emaildomain.NewService(emailSender)

	authRepo := auth.NewSQLRepository(a.DB)
	authService := auth.NewService(authRepo, jwtIssuer)
	authHandler := auth.NewHandler(authService)
	authHandler.SetClientIP(a.clientIP)
	auth.RegisterRoutes(a.R, authHandler)

	userHandler := usersdomain.NewHandler(userService)
	usersdomain.RegisterRoutes(a.R, userHandler, authMiddleware)

	// Protected account closure.
	// Activation requires financial concurrency and discovery acceptance.
	const accountClosureReleased = true

	if accountClosureReleased {
		closureRepo :=
			accountclosuredomain.NewSQLRepository(a.DB)

		closureAuthMiddleware := resolvedAuth(
			jwtIssuer,
			accountclosuredomain.NewClosureAccountStatusChecker(a.DB),
		)

		closureHandler :=
			accountclosuredomain.NewHandler(closureRepo)

		accountclosuredomain.RegisterRoutes(
			a.R,
			closureHandler,
			closureAuthMiddleware,
		)

		closureSupportHandler :=
			accountclosuredomain.NewSupportHandler(closureRepo)

		accountclosuredomain.RegisterSupportRoutes(
			a.R,
			closureSupportHandler,
			authMiddleware,
			adminOnlyMiddleware,
		)

		closureCancellationProvider :=
			accountclosuredomain.NewStripeCancellationProvider()

		closureCancellationService :=
			accountclosuredomain.NewSubscriptionCancellationService(
				closureCancellationProvider,
			)

		closureResolutionWorkflow :=
			accountclosuredomain.NewClosureResolutionWorkflow(
				closureRepo,
				closureCancellationService,
			)

		closureResolutionCoordinator :=
			accountclosuredomain.NewResolutionCoordinator(
				a.DB,
				closureResolutionWorkflow,
			)

		closureResolutionHandler :=
			accountclosuredomain.NewSupportResolutionHandler(
				closureResolutionCoordinator,
			)

		accountclosuredomain.RegisterSupportResolutionRoutes(
			a.R,
			closureResolutionHandler,
			authMiddleware,
			adminOnlyMiddleware,
		)
	}

	usageRepo := usagedomain.NewSQLRepository(a.DB)
	usageService := usagedomain.NewService(usageRepo)

	subscriptionaccessRepo := subscriptionaccessdomain.NewSQLRepository(a.DB)
	subscriptionaccessService := subscriptionaccessdomain.NewService(subscriptionaccessRepo)
	subscriptionaccessHandler := subscriptionaccessdomain.NewHandler(subscriptionaccessService)
	subscriptionaccessdomain.RegisterRoutes(a.R, subscriptionaccessHandler, authMiddleware)

	companyAccountRepo := companyaccountsdomain.NewSQLRepository(a.DB)
	companyAccountService := companyaccountsdomain.NewService(companyAccountRepo)

	propertyProfilesRepo := propertyprofilesdomain.NewSQLRepository(a.DB)

	const propertyReadinessReleased = true

	if propertyReadinessReleased {
		propertyReadinessHandler :=
			propertyprofilesdomain.NewPropertyReadinessHandler(propertyProfilesRepo)

		propertyprofilesdomain.RegisterPropertyReadinessRoutes(
			a.R,
			propertyReadinessHandler,
			authMiddleware,
		)
	}

	const householdCleaningMemoryReleased = true

	if householdCleaningMemoryReleased {
		cleaningMemoryHandler :=
			propertyprofilesdomain.NewCleaningMemoryHandler(propertyProfilesRepo)

		propertyprofilesdomain.RegisterCleaningMemoryRoutes(
			a.R,
			cleaningMemoryHandler,
			authMiddleware,
		)
	}

	propertyProfilesService := propertyprofilesdomain.NewService(propertyProfilesRepo)
	propertyProfilesHandler := propertyprofilesdomain.NewHandler(propertyProfilesService)

	propertyprofilesdomain.RegisterRoutes(
		a.R,
		propertyProfilesHandler,
		authMiddleware,
	)
	jobRepo := jobs.NewSQLRepository(a.DB)
	jobService := jobs.NewService(
		jobRepo,
		usageService,
		subscriptionaccessService,
		companyAccountService)
	jobService.SetPropertyAuthorizer(propertyProfilesService)
	jobService.SetGeoResolver(geolocation.NewPostcodesIOResolver(nil))
	jobHandler := jobs.NewHandler(jobService)
	jobs.RegisterRoutes(a.R, jobHandler, authMiddleware)

	paygRepo := paygdomain.NewSQLRepository(a.DB)

	paygService := paygdomain.NewStripeService(
		paygRepo,
		paygdomain.StripeConfig{
			SecretKey:  a.Cfg.StripeSecretKey,
			SuccessURL: a.Cfg.StripeSuccessURL,
			CancelURL:  a.Cfg.StripeCancelURL,
		},
		jobService,
	)

	paygHandler := paygdomain.NewHandler(paygService)
	paygdomain.RegisterRoutes(
		a.R,
		paygHandler,
		authMiddleware,
	)

	jobPulseRepo := jobpulsedomain.NewSQLRepository(
		a.DB,
	)

	jobPulseService := jobpulsedomain.NewService(
		jobPulseRepo,
	)

	jobPulseHandler := jobpulsedomain.NewHandler(
		jobPulseService,
	)

	a.R.Group(func(r chi.Router) {
		r.Use(authMiddleware)
		r.Use(jobpulsedomain.RequireJobPulse(
			subscriptionsdomain.NewService(
				subscriptionsdomain.NewSQLRepository(a.DB),
			),
		))
		jobpulsedomain.RegisterRoutes(r, jobPulseHandler)
	})

	notificationsRepo := notificationsdomain.NewSQLRepository(a.DB)
	notificationsService := notificationsdomain.NewService(notificationsRepo)
	notificationHandler := notificationsdomain.NewHandler(notificationsService)
	notificationsdomain.RegisterRoutes(a.R, notificationHandler, authMiddleware)

	profileMediaRepo := profilemediadomain.NewSQLRepository(a.DB)

	profilesRepo := profilesdomain.NewSQLRepository(a.DB)
	profilesService := profilesdomain.NewService(profilesRepo)
	postcodeResolver := geolocation.NewPostcodesIOResolver(nil)

	profilesService.SetLocationResolver(postcodeResolver)
	profilesService.SetReputationChecker(reputationService)
	profilesService.SetPortfolioCounter(profileMediaRepo)

	profilesHandler := profilesdomain.NewHandler(profilesService)

	profilesdomain.RegisterRoutes(
		a.R,
		profilesHandler,
		authMiddleware,
		adminOnlyMiddleware,
	)

	profileMediaService := profilemediadomain.NewService(
		profileMediaRepo,
	)

	profileMediaHandler := profilemediadomain.NewHandler(
		profileMediaService,
	)

	var uploadTicketIssuer profilemediadomain.UploadTicketIssuer
	var passportDownloadSigner *mediaupload.S3DownloadSigner

	var mediaVerifier profilemediadomain.MediaVerifier
	var mediaPromoter profilemediadomain.MediaPromoter

	if a.Cfg.AWSRegion != "" && a.Cfg.MediaS3Bucket != "" {
		awsCfg, err := awsconfig.LoadDefaultConfig(
			context.Background(),
			awsconfig.WithRegion(a.Cfg.AWSRegion),
		)

		if err != nil {
			log.Printf("profile media S3 configuration unavailable: %v", err)
		} else {
			s3Client := s3.NewFromConfig(awsCfg)

			downloadSigner, err := mediaupload.NewS3DownloadSigner(
				s3.NewPresignClient(s3Client),
				a.Cfg.MediaS3Bucket,
			)
			if err != nil {
				log.Printf("profile media download signer unavailable: %v", err)
			} else {
				profileMediaService.SetMediaURLSigner(downloadSigner)
				passportDownloadSigner = downloadSigner
			}

			signer, err := mediaupload.NewS3Signer(
				s3.NewPresignClient(s3Client),
				a.Cfg.MediaS3Bucket,
			)

			if err != nil {
				log.Printf("profile media S3 signer unavailable: %v", err)
			} else {
				uploadTicketIssuer = signer
			}

			verifier, err := mediaupload.NewS3Verifier(
				s3Client,
				a.Cfg.MediaS3Bucket,
			)
			if err != nil {
				log.Printf("profile media verifier unavailable: %v", err)
			} else {
				mediaVerifier = verifier
			}

			// The promoter is initialised separately once its
			// constructor signature has been confirmed.

			promoter, err := mediaupload.NewS3Promoter(
				s3Client,
				a.Cfg.MediaS3Bucket,
			)
			if err != nil {
				log.Printf("profile media promoter unavailable: %v", err)
			} else {
				mediaPromoter = promoter
			}

		}
	}

	uploadTicketService := profilemediadomain.NewUploadTicketService(
		profileMediaRepo,
		uploadTicketIssuer,
	)

	uploadTicketHandler := profilemediadomain.NewUploadTicketHandler(
		uploadTicketService,
	)

	profilemediadomain.RegisterRoutes(
		a.R,
		profileMediaHandler,
		authMiddleware,
		uploadTicketHandler,
	)

	finalizationService := profilemediadomain.NewFinalizationService(
		profileMediaRepo,
		mediaVerifier,
		mediaPromoter,
	)

	finalizeHandler := profilemediadomain.NewFinalizeHandler(
		finalizationService,
	)

	profilemediadomain.RegisterFinalizeRoutes(
		a.R,
		finalizeHandler,
		authMiddleware,
	)

	applicationTimelineRepo := applicationtimelinedomain.NewSQLRepository(a.DB)
	applicationTimelineService := applicationtimelinedomain.NewService(applicationTimelineRepo)
	applicationTimelineHandler := applicationtimelinedomain.NewHandler(applicationTimelineService)

	applicationtimelinedomain.RegisterRoutes(
		a.R,
		applicationTimelineHandler,
		authMiddleware,
	)

	xpRepo := reputationdomain.NewSQLRepository(a.DB)
	xpService := reputationdomain.NewXPService(xpRepo)
	profilesService.SetXPMilestoneAwarder(xpService)

	applicationsRepo := applicationsdomain.NewSQLRepository(a.DB)
	applicationsService := applicationsdomain.NewService(applicationsRepo, notificationsService, profilesService, usageService, emailService, subscriptionaccessService)
	applicationsService.SetXPMilestoneAwarder(xpService)
	applicationsService.SetTimelineRecorder(
		applicationTimelineService,
	)
	applicationsHandler := applicationsdomain.NewHandler(applicationsService)
	applicationsdomain.RegisterRoutes(a.R, applicationsHandler, authMiddleware)

	recruitmentRepo := recruitmentdomain.NewSQLRepository(a.DB)

	recruitmentConfirmationService := recruitmentdomain.NewHiringConfirmationService(
		recruitmentRepo,
		nil,
	)

	recruitmentHandler := recruitmentdomain.NewHandler(
		recruitmentConfirmationService,
	)

	recruitmentdomain.RegisterRoutes(
		a.R,
		recruitmentHandler,
		authMiddleware,
	)

	reviewsRepo := reviewsdomain.NewSQLRepository(a.DB)
	reviewsService := reviewsdomain.NewService(reviewsRepo)
	reviewsHandler := reviewsdomain.NewHandler(reviewsService)
	reviewsdomain.RegisterRoutes(a.R, reviewsHandler, authMiddleware)

	workProofRepo := workproofdomain.NewSQLRepository(a.DB)

	workProofService := workproofdomain.NewService(
		workProofRepo,
	)

	workProofHandler := workproofdomain.NewHandler(
		workProofService,
	)

	workproofdomain.RegisterRoutes(
		a.R,
		workProofHandler,
		authMiddleware,
	)

	messagesRepo := messagesdomain.NewSQLRepository(a.DB)
	messagesService := messagesdomain.NewService(messagesRepo, notificationsService)
	messagesHandler := messagesdomain.NewHandler(messagesService)
	const legacyJobMessagingReleased = false

	if legacyJobMessagingReleased {
		messagesdomain.RegisterRoutes(a.R, messagesHandler, authMiddleware)
	}

	blockedCleanersRepo := blockedcleanersdomain.NewSQLRepository(a.DB)
	blockedCleanersService := blockedcleanersdomain.NewService(blockedCleanersRepo)
	blockedCleanersHandler := blockedcleanersdomain.NewHandler(blockedCleanersService)
	blockedcleanersdomain.RegisterRoutes(a.R, blockedCleanersHandler, authMiddleware)

	favoritesRepo := favoritesdomain.NewSQLRepository(a.DB)
	favoritesService := favoritesdomain.NewService(favoritesRepo, notificationsService, blockChecker)
	favoritesHandler := favoritesdomain.NewHandler(favoritesService)
	favoritesdomain.RegisterRoutes(a.R, favoritesHandler, authMiddleware)

	const companyTalentPoolReleased = true

	if companyTalentPoolReleased {
		talentPoolRepo := favoritesdomain.NewTalentPoolRepository(a.DB)
		talentPoolHandler := favoritesdomain.NewTalentPoolHandler(talentPoolRepo)
		favoritesdomain.RegisterTalentPoolRoutes(
			a.R, talentPoolHandler, authMiddleware,
		)
	}

	jobInvitationsRepo := jobinvitationsdomain.NewSQLRepository(a.DB)
	jobInvitationsService := jobinvitationsdomain.NewService(jobInvitationsRepo, notificationsService, blockChecker)
	jobInvitationsHandler := jobinvitationsdomain.NewHandler(jobInvitationsService)

	jobinvitationsdomain.RegisterRoutes(a.R, jobInvitationsHandler, authMiddleware)

	availabilityRepo := availabilitydomain.NewSQLRepository(a.DB)
	availabilityService := availabilitydomain.NewService(availabilityRepo)
	availabilityHandler := availabilitydomain.NewHandler(availabilityService)
	availabilitydomain.RegisterRoutes(a.R, availabilityHandler, authMiddleware)

	availableNowRepo := availablenowdomain.NewSQLRepository(a.DB)

	availableNowService := availablenowdomain.NewService(
		availableNowRepo,
	)

	availableNowHandler := availablenowdomain.NewHandler(
		availableNowService,
	)

	availablenowdomain.RegisterRoutes(
		a.R,
		availableNowHandler,
		authMiddleware,
	)

	repeatBookingsRepo := repeatbookingsdomain.NewSQLRepository(a.DB)
	repeatBookingsService := repeatbookingsdomain.NewService(repeatBookingsRepo, notificationsService, blockChecker, availabilityService)
	repeatBookingsService.SetPropertyAuthorizer(propertyProfilesService)
	repeatBookingsService.SetCompanyAuthorizer(companyAccountService)
	repeatBookingsHandler := repeatbookingsdomain.NewHandler(repeatBookingsService)

	repeatbookingsdomain.RegisterRoutes(a.R, repeatBookingsHandler, authMiddleware)

	clientNotesRepo := clientnotesdomain.NewSQLRepository(a.DB)
	clientNotesService := clientnotesdomain.NewService(clientNotesRepo)
	clientNotesHandler := clientnotesdomain.NewHandler(clientNotesService)

	clientnotesdomain.RegisterRoutes(a.R, clientNotesHandler, authMiddleware)

	recentViewsRepo := recentviewsdomain.NewSQLRepository(a.DB)
	recentViewsService := recentviewsdomain.NewService(recentViewsRepo)
	recentViewsHandler := recentviewsdomain.NewHandler(recentViewsService)

	recentviewsdomain.RegisterRoutes(a.R, recentViewsHandler, authMiddleware)

	cleanerReportsRepo := cleanerreportsdomain.NewSQLRepository(a.DB)
	cleanerReportsService := cleanerreportsdomain.NewService(cleanerReportsRepo)
	cleanerReportsHandler := cleanerreportsdomain.NewHandler(cleanerReportsService)
	cleanerreportsdomain.RegisterRoutes(a.R, cleanerReportsHandler, authMiddleware)

	preferredcleanersRepo := preferredcleanersdomain.NewSQLRepository(a.DB)
	preferredCleanersService := preferredcleanersdomain.NewService(preferredcleanersRepo, blockChecker)
	preferredCleanersService.SetReputationChecker(reputationService)
	preferredCleanersHandler := preferredcleanersdomain.NewHandler(preferredCleanersService)

	preferredcleanersdomain.RegisterRoutes(a.R, preferredCleanersHandler, authMiddleware)

	adminModerationRepo := adminmoderationdomain.NewSQLRepository(a.DB)
	adminModerationService := adminmoderationdomain.NewService(adminModerationRepo)
	adminModerationHandler := adminmoderationdomain.NewHandler(adminModerationService)

	adminmoderationdomain.RegisterRoutes(a.R, adminModerationHandler, authMiddleware, adminOnlyMiddleware)

	adminSubscriptionsRepo := adminsubscriptionsdomain.NewSQLRepository(a.DB)
	adminSubscriptionsService := adminsubscriptionsdomain.NewService(adminSubscriptionsRepo)
	adminSubscriptionsHandler := adminsubscriptionsdomain.NewHandler(adminSubscriptionsService)

	adminsubscriptionsdomain.RegisterRoutes(a.R, adminSubscriptionsHandler, authMiddleware, adminOnlyMiddleware)

	subscriptionsRepo := subscriptionsdomain.NewSQLRepository(a.DB)
	subscriptionsService := subscriptionsdomain.NewService(subscriptionsRepo)
	subscriptionHandler := subscriptionsdomain.NewHandler(subscriptionsService)
	subscriptionsdomain.RegisterRoutes(a.R, subscriptionHandler, authMiddleware)

	companyAccountHandler := companyaccountsdomain.NewHandler(companyAccountService)
	companyaccountsdomain.RegisterRoutes(a.R, companyAccountHandler, authMiddleware)

	bookingTimelinerepo := bookingtimelinedomain.NewSQLRepository(a.DB)
	bookingTimelineService := bookingtimelinedomain.NewService(bookingTimelinerepo)
	bookingTimelineHandler := bookingtimelinedomain.NewHandler(bookingTimelineService)

	bookingtimelinedomain.RegisterRoutes(
		a.R,
		bookingTimelineHandler,
		authMiddleware,
	)

	bookingsRepo := bookingsdomain.NewSQLRepository(a.DB)
	bookingsService := bookingsdomain.NewService(
		bookingsRepo,
		emailService,
		reviewsService,
		favoritesService,
		preferredCleanersService,
		bookingTimelineService,
		notificationsService,
	)

	bookingsService.SetXPMilestoneAwarder(xpService, bookingsRepo)
	bookingsService.SetRepeatClientCounter(bookingsRepo)
	bookingsService.SetCompanyPlacementCounter(bookingsRepo)
	bookingsService.SetCompanyAttribution(
		bookingsdomain.NewCompanyAttributionAdapter(
			jobRepo,
			companyAccountRepo,
		),
	)

	bookingsService.SetBookingPropertyAuthorizer(propertyProfilesService)
	bookingsService.SetHiringCompanyAuthorizer(companyAccountService)

	a.bookingsService = bookingsService

	bookingsService.SetRateAgreementRepository(
		bookingsdomain.NewSQLRateAgreementRepository(a.DB),
	)

	bookingsService.SetAvailabilityChecker(availabilityService)

	const recruitmentIntelligenceReleased = true

	if recruitmentIntelligenceReleased {
		intelligenceRepo :=
			recruitmentdomain.NewSQLRepository(a.DB)

		intelligenceHandler :=
			recruitmentdomain.NewIntelligenceHandler(intelligenceRepo)

		recruitmentdomain.RegisterIntelligenceRoutes(
			a.R,
			intelligenceHandler,
			authMiddleware,
		)
	}

	const companyWorkforceReleased = true

	if companyWorkforceReleased {
		workforceHandler :=
			companyaccountsdomain.NewCompanyWorkforceHandler(
				companyAccountRepo,
				availabilityService,
				bookingsRepo,
			)

		companyaccountsdomain.RegisterCompanyWorkforceRoutes(
			a.R,
			workforceHandler,
			authMiddleware,
		)
	}

	const smallTeamIntelligenceReleased = true

	if smallTeamIntelligenceReleased {
		smallTeamHandler :=
			companyaccountsdomain.NewSmallTeamIntelligenceHandler(
				companyAccountRepo,
				availabilityService,
				bookingsRepo,
			)

		companyaccountsdomain.RegisterSmallTeamIntelligenceRoutes(
			a.R,
			smallTeamHandler,
			authMiddleware,
		)
	}

	const duoIntelligenceReleased = true

	if duoIntelligenceReleased {
		duoIntelligenceHandler :=
			companyaccountsdomain.NewDuoIntelligenceHandler(
				companyAccountRepo,
				availabilityService,
				bookingsRepo,
			)

		companyaccountsdomain.RegisterDuoIntelligenceRoutes(
			a.R,
			duoIntelligenceHandler,
			authMiddleware,
		)
	}

	// Recurring booking persistence.
	// The public API remains disabled until validation is complete.
	recurringBookingsRepo := bookingsdomain.NewSQLRecurringBookingRepository(a.DB)

	bookingsService.SetRecurringBookingRepository(
		recurringBookingsRepo,
	)

	bookingsService.SetRecurringBookingCancellationRepository(
		recurringBookingsRepo,
	)

	bookingsService.SetReputationRefresher(
		func(ctx context.Context, cleanerID uint) error {
			_, err := reputationService.Refresh(ctx, cleanerID)
			return err
		},
	)

	bookingsHandler := bookingsdomain.NewHandler(bookingsService)

	if accountClosureReleased {
		existingWorkAuthMiddleware := resolvedAuth(
			jwtIssuer,
			accountclosuredomain.NewExistingWorkAccountStatusChecker(a.DB),
		)

		bookingsdomain.RegisterRoutesWithExistingWork(
			a.R,
			bookingsHandler,
			authMiddleware,
			existingWorkAuthMiddleware,
		)
	} else {
		bookingsdomain.RegisterRoutes(
			a.R,
			bookingsHandler,
			authMiddleware,
		)
	}

	const dealFlowReleased = true

	if dealFlowReleased {
		dealFlowRepo := dealflowdomain.NewSQLRepository(a.DB)
		dealFlowHandler := dealflowdomain.NewHandler(dealFlowRepo)

		dealflowdomain.RegisterRoutes(
			a.R,
			dealFlowHandler,
			authMiddleware,
		)
	}

	chatRepo := chatdomain.NewSQLRepository(a.DB)

	chatService := chatdomain.NewService(
		chatRepo,
		bookingsService,
	)

	const automaticTranslationReleased = true

	if automaticTranslationReleased {
		var translationProvider chatdomain.TranslationProvider

		if a.Cfg.AWSRegion != "" {
			ctx, cancel := context.WithTimeout(
				context.Background(), 5*time.Second,
			)

			translationConfig, err := awsconfig.LoadDefaultConfig(
				ctx,
				awsconfig.WithRegion(a.Cfg.AWSRegion),
			)
			cancel()

			if err != nil {
				log.Print("Amazon Translate configuration unavailable")
			} else {
				translationProvider = chatdomain.NewDailyCapProvider(
					chatdomain.NewAmazonTranslationProvider(
						translate.NewFromConfig(translationConfig),
					),
					a.Cfg.TranslateDailyCharacters,
				)
			}
		}

		translationService := chatdomain.NewTranslationService(
			a.DB, translationProvider,
		)

		chatService.SetTranslationService(translationService)

		chatdomain.RegisterTranslationRoutes(
			a.R,
			chatdomain.NewTranslationHandler(translationService),
			authMiddleware,
		)
	}

	chatHandler := chatdomain.NewHandler(chatService)

	if accountClosureReleased {
		existingWorkChatAuth := resolvedAuth(
			jwtIssuer,
			accountclosuredomain.NewExistingWorkAccountStatusChecker(a.DB),
		)

		chatdomain.RegisterRoutesWithExistingWork(
			a.R,
			chatHandler,
			authMiddleware,
			existingWorkChatAuth,
		)
	} else {
		chatdomain.RegisterRoutes(
			a.R,
			chatHandler,
			authMiddleware,
		)
	}

	savedJobsRepo := savedjobsdomain.NewSQLRepository(a.DB)
	savedJobsService := savedjobsdomain.NewService(savedJobsRepo)
	savedJobHandler := savedjobsdomain.NewHandler(savedJobsService)
	savedjobsdomain.RegisterRoutes(a.R, savedJobHandler, authMiddleware)

	jobAlertsRepo := jobalertsdomain.NewSQLRepository(a.DB)
	jobAlertsService := jobalertsdomain.NewService(jobAlertsRepo)
	jobAlertsHandler := jobalertsdomain.NewHandler(jobAlertsService)
	jobalertsdomain.RegisterRoutes(a.R, jobAlertsHandler, authMiddleware)

	verificationsRepo := verificationsdomain.NewSQLRepository(a.DB)
	verificationsService := verificationsdomain.NewService(verificationsRepo)
	verificationsService.SetCompanyVerificationAuthorizer(companyAccountService)

	// Secure KYC upload lookup.
	// Only verified, unexpired uploads belonging to the
	// authenticated owner can be submitted.
	kycUploadRepo := kycstorage.NewSQLRepository(a.DB)
	verificationsService.SetVerifiedUploadLookup(kycUploadRepo)
	verificationsService.SetXPMilestoneAwarder(xpService)
	verificationsService.SetXPUserLookup(usersdomain.NewSQLRepository(a.DB))

	// Connect verification checks to job applications.
	// Enforce verification for jobs requiring Right to Work.
	applicationsService.ConfigureRightToWork(
		verificationsService,
		true,
	)

	verificationsHandler := verificationsdomain.NewHandler(verificationsService)

	// Super admins, plus restricted admins given verifications.review.
	verificationReviewers := adminaccessdomain.RequirePermission(adminAccessRepo, adminaccessdomain.VerificationsReview)
	verificationsdomain.RegisterRoutes(a.R, verificationsHandler, authMiddleware, verificationReviewers)

	const dbsClientAccessReleased = true
	if dbsClientAccessReleased {
		dbsAccessHandler := verificationsdomain.NewDBSAccessHandler(verificationsRepo)
		verificationsdomain.RegisterDBSAccessRoutes(a.R, dbsAccessHandler, authMiddleware)
	}

	// Private KYC document uploads.
	// Use a dedicated S3 bucket, separate from public profile media.
	if a.Cfg.AWSRegion != "" && a.Cfg.KYCS3Bucket != "" {
		kycAWSCfg, err := awsconfig.LoadDefaultConfig(
			context.Background(),
			awsconfig.WithRegion(a.Cfg.AWSRegion),
		)
		if err != nil {
			log.Printf("KYC S3 configuration unavailable: %v", err)
		} else {
			kycS3Client := s3.NewFromConfig(kycAWSCfg)

			// Short-lived links for admins reviewing documents.
			kycDownloadSigner, err := kycstorage.NewS3DownloadSigner(
				s3.NewPresignClient(kycS3Client),
				a.Cfg.KYCS3Bucket,
			)
			if err != nil {
				log.Printf("KYC S3 download signer unavailable: %v", err)
			} else {
				verificationsService.SetDocumentLinker(kycDownloadSigner)
			}

			kycSigner, err := kycstorage.NewS3Signer(
				s3.NewPresignClient(kycS3Client),
				a.Cfg.KYCS3Bucket,
			)
			if err != nil {
				log.Printf("KYC S3 signer unavailable: %v", err)
			} else {
				kycTicketService := verificationsdomain.NewKYCUploadTicketService(
					kycSigner,
					kycUploadRepo,
					companyAccountService,
				)

				kycTicketHandler := verificationsdomain.NewKYCUploadTicketHandler(
					kycTicketService,
				)

				verificationsdomain.RegisterKYCUploadTicketRoutes(
					a.R,
					kycTicketHandler,
					authMiddleware,
				)

				// Secure KYC upload confirmation.
				// Verify the private S3 object before marking its upload record verified.
				kycInspector, err := kycstorage.NewS3Inspector(
					kycS3Client,
					a.Cfg.KYCS3Bucket,
				)
				if err != nil {
					log.Printf("KYC S3 inspector unavailable: %v", err)
				} else {
					kycHeaderReader, err := kycstorage.NewS3HeaderReader(
						kycS3Client,
						a.Cfg.KYCS3Bucket,
					)
					if err != nil {
						log.Printf("KYC S3 header reader unavailable: %v", err)
					} else {
						kycDocumentVerifier, err := kycstorage.NewDocumentVerifier(
							kycInspector,
							kycHeaderReader,
						)
						if err != nil {
							log.Printf("KYC document verifier unavailable: %v", err)
						} else {
							kycConfirmationService := verificationsdomain.NewKYCUploadConfirmationService(
								kycUploadRepo,
								kycDocumentVerifier,
								kycUploadRepo,
								companyAccountService,
							)

							kycConfirmationHandler := verificationsdomain.NewKYCUploadConfirmationHandler(
								kycConfirmationService,
							)

							verificationsdomain.RegisterKYCUploadConfirmationRoutes(
								a.R,
								kycConfirmationHandler,
								authMiddleware,
							)
						}
					}
				}
			}
		}
	} else {
		log.Printf("KYC uploads disabled: AWS_REGION or KYC_S3_BUCKET not configured")
	}
	waitlistRepo := waitlistdomain.NewSQLRepository(a.DB)
	waitlistService := waitlistdomain.NewService(waitlistRepo, emailService, a.Cfg.FrontendURL)
	waitlistHandler := waitlistdomain.NewHandler(waitlistService)
	waitlistdomain.RegisterRoutes(a.R, waitlistHandler, authMiddleware, adminOnlyMiddleware)

	reportsRepo := reportsdomain.NewSQLRepository(a.DB)
	reportService := reportsdomain.NewService(reportsRepo)
	reportsHandler := reportsdomain.NewHandler(reportService)

	reportsdomain.RegisterRoutes(a.R, reportsHandler, authMiddleware, adminOnlyMiddleware)

	analyticsRepo := analyticsdomain.NewSQLRepository(a.DB)
	analyticsService := analyticsdomain.NewService(analyticsRepo)
	analyticsHandler := analyticsdomain.NewHandler(analyticsService)
	analyticsdomain.RegisterRoutes(a.R, analyticsHandler, authMiddleware, adminOnlyMiddleware)

	billingRepo := billingdomain.NewSQLRepository(a.DB)

	billingService := billingdomain.NewService(
		billingRepo,
		billingdomain.StripeConfig{
			SecretKey:       a.Cfg.StripeSecretKey,
			WebhookSecret:   a.Cfg.StripeWebhookSecret,
			SuccessURL:      a.Cfg.StripeSuccessURL,
			CancelURL:       a.Cfg.StripeCancelURL,
			PortalReturnURL: a.Cfg.StripePortalReturnURL,
		},
		paygService,
		jobService,
	)
	a.billingService = billingService
	billingHandler := billingdomain.NewHandler(billingService)
	billingdomain.RegisterRoutes(a.R, billingHandler, authMiddleware)

	referralsRepo := referralsdomain.NewSQLRepository(a.DB)
	referralsService := referralsdomain.NewService(referralsRepo)
	referralsHandler := referralsdomain.NewHandler(referralsService)
	referralsdomain.RegisterRoutes(a.R, referralsHandler, authMiddleware)

	matchScoreRepo := matchscoredomain.NewSQLRepository(a.DB)

	matchScoreService := matchscoredomain.NewService(
		matchScoreRepo,
	)

	matchScoreHandler := matchscoredomain.NewHandler(
		matchScoreService,
	)

	matchscoredomain.RegisterRoutes(
		a.R,
		matchScoreHandler,
		authMiddleware,
	)

	topOfferRepo := topofferdomain.NewSQLRepository(a.DB)

	topOfferService := topofferdomain.NewService(
		topOfferRepo,
	)

	topOfferHandler := topofferdomain.NewHandler(
		topOfferService,
	)

	topofferdomain.RegisterRoutes(
		a.R,
		topOfferHandler,
		authMiddleware,
	)

	cleaningTeamRepo := cleaningteamdomain.NewSQLRepository(a.DB)

	cleaningTeamService := cleaningteamdomain.NewService(
		cleaningTeamRepo,
	)

	cleaningTeamHandler := cleaningteamdomain.NewHandler(
		cleaningTeamService,
	)

	cleaningteamdomain.RegisterRoutes(
		a.R,
		cleaningTeamHandler,
		authMiddleware,
	)

	reputationHandler := reputationdomain.NewHandler(reputationService)

	reputationdomain.RegisterRoutes(a.R, reputationHandler, authMiddleware, reputationdomain.RequireLeaderboard(subscriptionsService))

	// Batch 19: Cleaning Company leaderboard.
	// Primary ranking: overall reputation score out of 100.
	reputationdomain.RegisterCompanyLeaderboardRoutes(a.R, a.DB, authMiddleware, reputationdomain.RequireLeaderboard(subscriptionsService))

	adminService := admin.NewService(reputationService, userService, jobService)

	adminService.SetMediaModerationRepository(
		profilemediadomain.NewSQLRepository(a.DB),
	)
	adminHandler := admin.NewHandler(adminService)

	const adminCommandCentreReleased = true

	if adminCommandCentreReleased {
		commandCentreRepo := admin.NewCommandCentreRepository(a.DB)
		commandCentreHandler := admin.NewCommandCentreHandler(commandCentreRepo)

		a.R.With(authMiddleware, adminOnlyMiddleware).
			Get("/admin/command-centre", commandCentreHandler.Overview)
	}

	admin.RegisterRoutes(
		a.R,
		adminHandler,
		authMiddleware,
		adminOnlyMiddleware,
	)

	cleanerProgressionRepo := cleanerprogressiondomain.NewSQLRepository(a.DB)

	cleanerProgressionService := cleanerprogressiondomain.NewService(cleanerProgressionRepo)

	cleanerProgressionHandler := cleanerprogressiondomain.NewHandler(cleanerProgressionService)

	cleanerprogressiondomain.RegisterRoutes(a.R, cleanerProgressionHandler, authMiddleware)

	cleanerDashboardRepo := cleanerdashboarddomain.NewSQLRepository(a.DB)

	cleanerDashboardService := cleanerdashboarddomain.NewService(
		cleanerDashboardRepo,
		reputationService,
		subscriptionaccessService,
	)

	cleanerDashboardHandler := cleanerdashboarddomain.NewHandler(cleanerDashboardService)

	cleanerdashboarddomain.RegisterRoutes(
		a.R,
		cleanerDashboardHandler,
		authMiddleware,
	)

	clientDashboardRepo := clientdashboarddomain.NewSQLRepository(a.DB)

	clientDashboardService := clientdashboarddomain.NewService(
		clientDashboardRepo,
		subscriptionaccessService,
	)

	clientDashboardHandler := clientdashboarddomain.NewHandler(
		clientDashboardService,
	)

	clientdashboarddomain.RegisterRoutes(
		a.R,
		clientDashboardHandler,
		authMiddleware,
	)

	const professionalPassportReleased = true
	if professionalPassportReleased {
		passportRepo := profilesdomain.NewPassportRepository(a.DB)
		passportHandler := profilesdomain.NewPassportHandler(passportRepo)
		passportIssuer, issuerOK := any(uploadTicketIssuer).(*mediaupload.S3Signer)
		passportVerifier, verifierOK := any(mediaVerifier).(*mediaupload.S3Verifier)
		passportPromoter, promoterOK := any(mediaPromoter).(*mediaupload.S3Promoter)

		if issuerOK && verifierOK && promoterOK &&
			passportIssuer != nil &&
			passportVerifier != nil &&
			passportPromoter != nil &&
			passportDownloadSigner != nil {

			passportFinalizer := profilesdomain.NewPassportPortfolioFinalizer(
				passportRepo,
				passportVerifier,
				passportPromoter,
				&mediaupload.FFprobePortfolioInspector{
					Executable: "ffprobe",
				},
			)

			passportHandler.SetPortfolioStorage(
				passportIssuer,
				passportFinalizer,
				passportDownloadSigner,
			)
		}

		profilesdomain.RegisterPassportRoutes(a.R, passportHandler, authMiddleware)

		profilesdomain.RegisterPassportAdminRoutes(
			a.R,
			passportHandler,
			authMiddleware,
			adminOnlyMiddleware,
		)
	}

	workHistoryRepo := workhistorydomain.NewSQLRepository(a.DB)

	workHistoryService := workhistorydomain.NewService(
		workHistoryRepo,
	)

	workHistoryHandler := workhistorydomain.NewHandler(
		workHistoryService,
	)

	workhistorydomain.RegisterRoutes(
		a.R,
		workHistoryHandler,
		authMiddleware,
	)

}

func (a *App) Router() http.Handler {
	return a.R
}

# Jobira Backend Handover

## Development Status

- Original development checklist: 47/47 complete.
- Backend enhancement checklist: 46/46 complete.
- Combined development checklist: 93/93 complete.
- Enhancement features: 8/8 accepted.
- Accepted migration pairs: 74.
- Latest confirmed acceptance database version: 74.
- Latest confirmed acceptance database dirty state: false.
- Final Property Readiness acceptance: 40/40.
- Final Property Readiness fixture schemas remaining: zero.
- Final API build: passed.
- Final Git source integrity: passed.

Development checklist completion does not constitute
unrestricted production release certification.

## Technology

- Golang backend.
- Chi HTTP routing.
- PostgreSQL persistence.
- JWT authentication.
- Stripe subscription and payment integration.
- Transactional authorization and entitlement enforcement.

## Account Families

1. Solo Cleaner.
2. Duo Cleaner.
3. Small Team.
4. Cleaning Company.
5. Recruiter/Agency.
6. Household Client.
7. Property/Business Client.

Enterprise is deferred to Phase 2.

## Completed Original Features

- DealFlow negotiation and digital agreements.
- Professional Passport.
- DBS verification and authorized verification summaries.
- Multiple recruitment vacancies.
- Company Talent Pool.
- Automatic translation foundation.
- Lifetime leaderboard XP.
- Instant repeat booking.
- Commercial Talent Pool enforcement.

## Completed Enhancements

### 225 Admin Command Centre

- Platform overview.
- Account growth and activity.
- Recorded revenue and subscription conversion.
- Marketplace activity.
- Verification and moderation.
- Administrative API integration.

Revenue metrics represent recorded platform payments,
not audited net revenue.

### 226 Professional Passport and Earnings

- Solo Earnings Intelligence.
- Professional experience badges.
- Verified professional references.
- Previous-work photographs and videos.
- Labelled AI promotional content.
- Subscription media allowances.
- Administrative moderation.
- Historical XP limits and reversals.
- API integration.

Earnings Intelligence represents agreed booking values
and estimates, not verified external payment receipts.

### 227 Duo Intelligence

- Partnership dashboard.
- Combined bookings and earnings.
- Partnership availability.
- Duo matching.
- Owner authorization and API integration.

### 228 Small Team Intelligence

- Performance dashboard.
- Individual member activity.
- Capacity planning.
- Workload and availability.
- Workspace authorization and API integration.

### 229 Company Workforce Intelligence

- Workforce dashboard.
- Internal workforce performance.
- Availability and capacity.
- External Talent Pool intelligence.
- Subscription enforcement and API integration.

### 230 Recruitment Intelligence

- Recruitment dashboard.
- Applicant pipeline.
- Vacancy and hiring progress.
- Performance and conversion.
- Workspace authorization and API integration.

### 231 Household Cleaning Memory

- Property cleaning memory.
- Property-specific preferences.
- Previous cleaning history.
- Repeat booking preparation.
- Privacy and API integration.

### 232 Property Readiness

- Multi-property readiness dashboard.
- Cleaning and turnover schedules.
- Outstanding work indicators.
- Owner isolation.
- Standard and Premium entitlement enforcement.
- PostgreSQL acceptance.

Property readiness indicators are based on booking
activity and do not certify physical occupancy readiness.

## Approved Commercial Baseline

All prices are GBP.

| Account | Standard Monthly | Premium Monthly |
|---|---:|---:|
| Solo | 8.99 | 11.99 |
| Duo | 11.99 | 14.99 |
| Small Team | 20.00 | 25.00 |
| Cleaning Company | 24.99 | 29.99 |
| Recruiter/Agency | 24.99 | 29.99 |
| Household | 4.99 | 7.99 |
| Property/Business | 14.99 | 19.99 |

Annual subscription baseline: ten times monthly price.

### Free Allowances

- Five lifetime applications per eligible cleaner account.
- Two lifetime posts per eligible posting account.
- Paid activity does not consume permanent free allowances.
- Unused permanent allowances remain available.
- Cleaners retain 100 percent of their cleaning earnings.
- Jobira does not deduct cleaning commission.

### PAYG Posting

| Category | Price |
|---|---:|
| Domestic | 2.99 |
| Deep Cleaning | 3.99 |
| End of Tenancy | 4.99 |
| Airbnb | 4.99 |
| Commercial | 6.99 |
| Recruitment | 8.99 |

### Launch Baseline

- Ten-day trial.
- Platform months 1-2: promotional Standard access.
- Platform months 3-4: 20 percent monthly discount.
- Platform month 5 onward: normal pricing.
- Annual subscriptions retain normal annual pricing.

A later Solo early-adopter pricing proposal of GBP 15
per month for six months requires reconciliation with
the approved commercial baseline before activation.

### Permanent Referral Programme

- Begins from platform month 5.
- Referred eligible account receives 20 percent off
  its first qualifying monthly subscription payment.
- Referrer receives one future discounted monthly payment.
- Successful qualifying referral awards two leaderboard XP.
- No duplicate rewards for renewals.
- No annual discounts or cash credits.
- Full refunds and successful payment disputes reverse
  qualifying rewards according to commercial policy.

### Company Workspace

- Owner plus four included active internal member seats.
- Owner does not consume an included seat.
- Additional seats: GBP 2.99 monthly or GBP 29.90 annually.
- Additional capacity activates after verified payment.
- External Talent Pool members do not consume internal seats.

### Company Talent Pool

- Free: zero.
- Standard: 15.
- Premium: 50.
- Pending and accepted invitations consume capacity.
- Premium supports bulk invitations.
- Downgrades preserve existing relationships.
- New invitations are restricted when capacity is exhausted.
- Expired subscriptions preserve relationship history.

### Property Allowances

- Household Free: one.
- Household Standard: one.
- Household Premium: two.
- Property/Business Free: one.
- Property/Business Standard: five.
- Property/Business Premium: ten.

### Disabled Subscription Plans

Disabled plans are withdrawn from sale.
Existing eligible paying subscribers retain benefits
until the paid entitlement ends.

## Professional Reputation and Leaderboard

Professional reputation remains bounded at 100.
Lifetime leaderboard XP is separate and uncapped.

| Event | XP |
|---|---:|
| Completed booking | 5 |
| Positive verified review | 3 |
| Repeat booking | 3 |
| Successful paid referral | 2 |
| Verified credential | 5 |
| Reliability milestone | 10 |
| 50 completed bookings | 25 |
| 100 completed bookings | 50 |
| 500 completed bookings | 100 |
| 1000 completed bookings | 250 |

Historical professional evidence contributes a maximum
of 15 XP across experience, references and portfolio.

Free accounts retain their own leaderboard progress
and notifications. Full leaderboard visibility is a
paid subscription benefit.

## Professional Portfolio Allowances

| Tier | Photos | Videos |
|---|---:|---:|
| Free | 5 | 1 |
| Standard | 15 | 3 |
| Premium | 30 | 5 |

Maximum video duration: 60 seconds.

Genuine verified previous-work evidence can qualify
for historical XP. Fully AI-generated promotional
content must be labelled and does not qualify.

## Known Limitations and Release Requirements

- Feature release gates remain closed pending approval.
- Production deployment has not been certified.
- The main local database was previously confirmed at
  migration version 53; confirm its current state before
  applying any release migrations.
- Do not run acceptance fixtures against production.
- Translation provider selection and activation remain pending.
- Actual S3 storage and FFprobe integration require
  deployment environment verification.
- DBS access exposes authorized verification summaries,
  not unrestricted certificate documents.
- Credential XP transaction coverage includes mocked tests;
  deployment verification remains required.
- Reliability reward recovery requires operational monitoring.
- Stripe sandbox acceptance was completed, but external
  webhook delivery after the final correction remains
  a deployment verification requirement.
- The subscriptionaccess suite has 46 previously isolated
  baseline failure entries. Baseline comparison found no
  additional failures from the Talent Pool entitlement change.
- The complete repository test suite is not certified green.
- Successful authenticated HTTP responses for every new
  endpoint have not been independently exercised in deployment.
- Some PostgreSQL acceptance tests use isolated fixture
  schemas rather than complete production constraints.
- Availability and capacity dashboards are advisory and
  do not constitute atomic booking reservations.
- External guest checkout calendars are not integrated.
- Standard/Premium allocations for new intelligence features
  were implementation proposals requiring commercial sign-off.
- The generated API inventory is a source declaration
  inventory, not a complete OpenAPI contract.

## Release Procedure

1. Confirm final commercial configuration.
2. Configure deployment secrets securely.
3. Confirm production database backup and migration plan.
4. Apply approved migrations in the release environment.
5. Configure Stripe webhook delivery.
6. Configure media storage and translation providers.
7. Verify frontend integration.
8. Perform deployment-specific acceptance.
9. Enable approved release gates deliberately.

Do not activate release gates as part of source handover.

## Source Branch

feature/commercial-launch

Generated: 2026-12-05 18:08:17 UTC

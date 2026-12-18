export type UserRole = "client" | "cleaner" | "company" | "recruiter" | "admin";

// commercialpolicy.Family. It decides the account's role and what it can do,
// and can't be changed after sign-up.
export type AccountFamily = "household" | "business_client" | "solo" | "duo" | "small_team" | "company" | "recruiter";

export interface UserPayload {
  id: number;
  full_name: string;
  email: string;
  role: UserRole;
  /** Empty for older accounts that never chose one, and for admins. */
  account_family?: AccountFamily | "";
  /** Short, memorable account ID, e.g. JB-7KQ4M. */
  public_code?: string;
  account_status?: string;
  created_at?: string;
  updated_at?: string;
}

export interface RegisterRequest {
  full_name: string;
  email: string;
  password: string;
  account_family: AccountFamily;
}

export interface LoginRequest {
  email: string;
  password: string;
}

export interface AuthResponse {
  token: string;
  user: UserPayload;
}

export interface ApiErrorResponse {
  error: string;
}

// Types in this file mirror the Go JSON tags exactly, including any
// misspellings. Check the Go struct before adding or changing a field.

export interface Job {
  id: number;
  client_id: number;
  company_id?: number;
  latitude?: number;
  longitude?: number;
  title: string;
  description: string;
  location: string;
  job_type: string;
  listing_type: string;
  budget: number;
  status: string;
  vacancy_count?: number;
  requires_right_to_work?: boolean;
  created_at: string;
  updated_at: string;
}

export interface CreateJobRequest {
  company_id?: number | null;
  title: string;
  description: string;
  location: string;
  job_type: string;
  job_purpose: string;
  listing_type: string;
  budget: number;
  /** Recruitment posts only. */
  vacancy_count?: number;
  /** Only people with an approved right to work check can apply. */
  requires_right_to_work?: boolean;
}

export interface SearchJobParams {
  location?: string;
  job_type?: string;
  listing_type?: string;
  min_budget?: number;
}

export interface Application {
  id: number;
  job_id: number;
  cleaner_id: number;
  cover_message: string;
  proposed_rate: number;
  status: string;
  viewed_at?: string;
  created_at: string;
  updated_at?: string;
  /** Sent when a client lists the applicants for their own job. */
  cleaner_name?: string;
  cleaner_code?: string;
  /** Not sent by the backend; remove when the applications page is rebuilt. */
  job?: Job;
}

// jobs.UpdateJobRequest
export interface UpdateJobRequest {
  title: string;
  description: string;
  location: string;
  job_type: string;
  listing_type: string;
  budget: number;
}

export type ApplicationStatus =
  | "pending"
  | "shortlisted"
  | "invited"
  | "accepted"
  | "rejected"
  | "completed"
  | "withdrawn";

// applicationtimeline.Event / applicationtimeline.TimeLine
export interface ApplicationTimelineEvent {
  id: number;
  application_id: number;
  status: string;
  actor_user_id?: number;
  note: string;
  created_at: string;
}

export interface ApplicationTimeline {
  application_id: number;
  current_status: string;
  events: ApplicationTimelineEvent[];
}

// matchscore.MatchReason
export interface MatchReason {
  code: string;
  label: string;
  message: string;
  points: number;
}

// matchscore.MatchScoreBreakdown. "availabilty" and "reliabilty" are
// misspelled in the Go JSON tags; keep them until the backend renames them.
export interface MatchScoreBreakdown {
  service_fit: number;
  availabilty: number;
  reliabilty: number;
  location: number;
  verification: number;
  response: number;
}

// matchscore.CleanerMatch (client view of an applicant)
export interface CleanerMatch {
  application_id: number;
  job_id: number;
  cleaner_id: number;
  cleaner_name: string;
  match_score: number;
  match_label: string;
  rank: number;
  is_top_offer: boolean;
  is_recommended: boolean;
  breakdown: MatchScoreBreakdown;
  why_youre_seeing_this: MatchReason[] | null;
  average_rating: number;
  total_reviews: number;
  reliability_score: number;
  response_rate: number;
  average_response_minutes: number;
  is_verified: boolean;
  availability_status: string;
  badge: string;
  // Omitted when either side has no coordinates. Never estimate it.
  distance_miles?: number;
  within_travel_radius?: boolean;
}

// matchscore.JobMatches (GET /match-score/jobs/{id})
export interface JobMatches {
  job_id: number;
  total_applicants: number;
  top_offer?: CleanerMatch;
  matches: CleanerMatch[] | null;
}

// matchscore.JobMatchBreakdown
export interface JobMatchBreakdown {
  service_fit: number;
  location: number;
}

// matchscore.MatchedJob (cleaner view). No within_travel_radius here.
export interface MatchedJob {
  job_id: number;
  client_id: number;
  title: string;
  description: string;
  location: string;
  job_type: string;
  listing_type: string;
  budget: number;
  match_score: number;
  match_label: string;
  rank: number;
  breakdown: JobMatchBreakdown;
  why_youre_seeing_this: MatchReason[] | null;
  distance_miles?: number;
}

// matchscore.CleanerJobMatches (GET /match-score/jobs/mine)
export interface CleanerJobMatches {
  cleaner_id: number;
  total_matches: number;
  matches: MatchedJob[] | null;
}

// topoffer.ScoreBreakdown. "verificartion_score" is misspelled in the Go tag.
export interface TopOfferScoreBreakdown {
  price_fit_score: number;
  rating_score: number;
  reliability_score: number;
  experience_score: number;
  recommendation_score: number;
  response_score: number;
  verificartion_score: number;
}

// topoffer.RankedOffer. Note the reasons field is singular: "reason".
export interface RankedOffer {
  application_id: number;
  job_id: number;
  cleaner_id: number;
  cleaner_name: string;
  cover_message: string;
  proposed_rate: number;
  application_status: string;
  average_rating: number;
  total_reviews: number;
  completed_jobs: number;
  reliability_score: number;
  recommendation_percentage: number;
  average_response_minutes: number;
  badge: string;
  is_verified: boolean;
  dbs_verified: boolean;
  top_offer_score: number;
  rank: number;
  is_top_offer: boolean;
  score_breakdown: TopOfferScoreBreakdown;
  reason: string[] | null;
  applied_at: string;
}

// topoffer.TopOfferSummary (cleaner's view of their own offer's rank)
export interface TopOfferSummary {
  application_id: number;
  rank: number;
  score: number;
  is_top_offer: boolean;
  reason: string[] | null;
}

// topoffer.TopOfferResult
export interface TopOfferResult {
  job_id: number;
  total_offers: number;
  top_offer_application_id?: number;
  offers: RankedOffer[] | null;
}

export interface CreateApplicationRequest {
  cover_message: string;
  proposed_rate: number;
}

export interface CleanerProfile {
  id: number;
  user_id: number;
  /** Only sent by GET /profiles/search and GET /profiles/{userID}. */
  full_name?: string;
  public_code?: string;
  bio: string;
  location: string;
  country: string;
  city: string;
  region: string;
  postcode_area: string;
  latitude?: number;
  longitude?: number;
  availability_status: string;
  travel_radius_miles: number;
  years_experience: number;
  hourly_rate: number;
  services_offered: string;
  jobs_completed: number;
  jobs_cancelled: number;
  response_rate: number;
  reliability_score: number;
  badge: string;
  is_verified: boolean;
  verification_status: string;
  created_at: string;
  updated_at: string;
}

// Allowed values from profiles.isAllowedAvailabilityStatus. Note "part-time"
// uses a hyphen while the others use underscores.
export const AVAILABILITY_STATUSES = [
  "available_immediately",
  "full_time",
  "part-time",
  "weekdays_only",
  "weekends_only",
  "evening_only",
  "not_available",
] as const;

export type AvailabilityStatus = (typeof AVAILABILITY_STATUSES)[number];

// profiles.CreateProfileRequest / profiles.UpdateProfileRequest
export interface ProfileRequest {
  bio: string;
  location: string;
  country: string;
  city: string;
  region: string;
  postcode_area: string;
  availability_status: AvailabilityStatus;
  travel_radius_miles: number;
  years_experience: number;
  hourly_rate: number;
  services_offered: string;
}

// profiles.JobHistoryItem
export interface JobHistoryItem {
  application_id: number;
  job_id: number;
  job_title: string;
  status: string;
  location: string;
  created_at: string;
}

// profiles.ProfileStrengthItem
export interface ProfileStrengthItem {
  code: string;
  label: string;
  completed: boolean;
  points: number;
}

// profiles.ProfileStrength
export interface ProfileStrength {
  percentage: number;
  completed_items: number;
  total_items: number;
  items: ProfileStrengthItem[];
  next_action: string;
  is_complete: boolean;
}

export interface ClientDashboardData {
  client_id: number;
  subscription_status: string;
  launch_grace_active: boolean;
  premium: boolean;
  can_post_job: boolean;
  job_post_count: number;
  free_job_post_limit: number;
  jobs_posted_today: number;
  daily_job_post_limit: number;
  active_job_count: number;
  applications_received: number;
  active_booking_count: number;
  completed_booking_count: number;
  favourite_cleaner_count: number;
  preferred_cleaner_count: number;
  repeat_booking_count: number;
  active_jobs: Array<{
    id: number;
    title: string;
    location: string;
    job_type: string;
    budget: number;
    status: string;
    application_count: number;
    created_at: string;
  }>;
  upcoming_bookings: Array<{
    id: number;
    job_id: number;
    cleaner_id: number;
    status: string;
    scheduled_at: string;
  }>;
  upgrade_message: string;
}

// Statuses set by bookings.Service: pending -> confirmed -> in_progress ->
// completed -> closed, or cancelled from any state before completed.
export type BookingStatus = "pending" | "confirmed" | "in_progress" | "completed" | "closed" | "cancelled";

// "" or "none" when nothing has been reported.
export type NoShowStatus = "" | "none" | "reported" | "disputed" | "confirmed" | "rejected";

// bookings.Booking
export interface Booking {
  id: number;
  job_id: number;
  application_id: number | null;
  client_id: number;
  cleaner_id: number;
  status: BookingStatus | string;
  scheduled_at: string | null;
  scheduled_end_at: string | null;
  reminder_24h_sent_at?: string;
  reminder_2h_sent_at?: string;
  completed_at: string | null;
  cancelled_at: string | null;
  cancellation_reason: string;
  cancelled_by?: number;
  no_show_status: NoShowStatus | string;
  no_show_reported_by?: number;
  no_show_reported_at?: string;
  no_show_reason: string;
  no_show_response: string;
  no_show_responded_at?: string;
  no_show_reviewed_by?: number;
  no_show_reviewed_at?: string;
  no_show_review_note: string;
  created_at: string;
  updated_at: string;
  closed_at: string | null;
  closure_status: string;
  closure_comment: string;
  client_confirmed_completion: boolean;
  client_would_hire_again: boolean | null;
  client_rating: number | null;
}

// bookings.CreateBookingRequest. Times are RFC 3339; send both or neither.
export interface CreateBookingRequest {
  job_id: number;
  cleaner_id: number;
  application_id?: number;
  scheduled_at: string;
  scheduled_end_at: string;
}

// bookingtimeline.StatusHistory
export interface BookingStatusHistory {
  id: number;
  booking_id: number;
  changed_by: number | null;
  from_status: string;
  to_status: string;
  note: string;
  created_at: string;
}

// bookingtimeline.BookingTimeline
export interface BookingTimeline {
  booking_id: number;
  current_status: string;
  history: BookingStatusHistory[] | null;
}

// workhistory.WorkProofSummary
export interface WorkHistoryProofSummary {
  before_count: number;
  after_count: number;
  has_before_proof: boolean;
  has_after_proof: boolean;
  is_verified_work: boolean;
  last_uploaded_at?: string;
}

// workhistory.WorkHistoryEntry
export interface WorkHistoryEntry {
  booking_id: number;
  job_id: number;
  client_id: number;
  client_name: string;
  cleaner_id: number;
  cleaner_name: string;
  job_title: string;
  job_type: string;
  location: string;
  budget: number;
  status: string;
  scheduled_at?: string;
  scheduled_end_at?: string;
  completed_at?: string;
  cancelled_at?: string;
  cancellation_reason?: string;
  cancelled_by?: number;
  closed_at?: string;
  closure_status?: string;
  closure_comment?: string;
  client_confirmed_completion: boolean;
  client_would_hire_again?: boolean;
  review: { rating?: number; comment?: string };
  work_proof: WorkHistoryProofSummary;
  is_repeat_client: boolean;
  can_book_again: boolean;
  created_at: string;
  updated_at: string;
}

// workhistory.WorkProofPhoto
export interface WorkHistoryPhoto {
  id: number;
  proof_type: string;
  photo_url: string;
  caption: string;
  created_at: string;
}

// workhistory.WorkHistoryDetail (entry fields are embedded)
export interface WorkHistoryDetail extends WorkHistoryEntry {
  before_photos: WorkHistoryPhoto[] | null;
  after_photos: WorkHistoryPhoto[] | null;
}

// repeatbookings.RepeatBooking (POST /repeat-bookings/cleaners/{id}, GET /me)
export interface RepeatBooking {
  id: number;
  client_id: number;
  cleaner_id: number;
  job_id: number;
  message: string;
  status: string;
  created_at: string;
  updated_at: string;
}

// repeatbookings.CreateRepeatBookingRequest. Creates a new job and invites
// the cleaner to it. listing_type defaults to "shift" on the server.
export interface CreateRepeatBookingRequest {
  title: string;
  description: string;
  location: string;
  job_type: string;
  listing_type?: string;
  budget: number;
  message: string;
}

// repeatbookings.BookingAgainRequest. Both times are RFC 3339 and required.
export interface BookAgainRequest {
  scheduled_at: string;
  scheduled_end_at: string;
  message: string;
}

// repeatbookings.RepeatBookingRequest (POST .../book-again response)
export interface RepeatBookingRequest {
  id: number;
  original_booking_id: number;
  new_booking_id: number | null;
  client_id: number;
  cleaner_id: number;
  job_id: number;
  scheduled_at: string;
  scheduled_end_at?: string;
  status: string;
  message: string;
  created_at: string;
  updated_at: string;
}

// preferredcleaners.PreferredCleaners (POST response)
export interface PreferredCleaner {
  id: number;
  client_id: number;
  cleaner_id: number;
  created_at: string;
}

// preferredcleaners.PreferredCleanerSummary (GET /me)
export interface PreferredCleanerSummary {
  id: number;
  cleaner_id: number;
  full_name: string;
  city: string;
  region: string;
  availability_status: string;
  years_experience: number;
  services_offered: string;
  jobs_completed: number;
  reliability_score: number;
  badge: string;
  is_verified: boolean;
  preferred_since: string;
}

export interface CloseBookingRequest {
  client_confirmed_completion: boolean;
  client_rating: number;
  client_would_hire_again: boolean;
  closure_comment: string;
  add_to_favourites?: boolean;
  set_as_preferred?: boolean;
}

export interface FavoriteCleaner {
  id: number;
  client_id: number;
  cleaner_id: number;
  created_at: string;
}

export interface Review {
  id: number;
  booking_id: number;
  cleaner_id: number;
  client_id: number;
  job_id: number;
  rating: number;
  comment: string;
  created_at: string;
  updated_at: string;
}

export interface CreateReviewRequest {
  rating: number;
  comment: string;
  cleaner_id: number;
  booking_id: number;
}

export interface CleanerUpcomingBooking {
  id: number;
  job_id: number;
  client_id: number;
  status: string;
  scheduled_at: string;
}

export interface CleanerDashboardData {
  cleaner_id: number;
  subscription_status: string;
  trial_active: boolean;
  launch_grace_active: boolean;
  premium: boolean;
  can_apply: boolean;
  applications_today: number;
  daily_application_limit: number;
  average_rating: number;
  total_reviews: number;
  completed_jobs: number;
  repeat_clients: number;
  recommendation_percentage: number;
  badge: string;
  favourite_count: number;
  preferred_client_count: number;
  upcoming_booking_count: number;
  upcoming_bookings: CleanerUpcomingBooking[];
  upgrade_message: string;
}

export interface ProgressMetric {
  code: string;
  name: string;
  current: number;
  target: number;
  percentage: number;
  completed: boolean;
  description: string;
}

export interface BadgeProgress {
  current_badge: string;
  next_badge?: string;
  progress: number;
  jobs_remaining: number;
  reviews_needed: number;
  rating_needed: number;
  recommendation_needed: number;
  is_highest_level: boolean;
}

export interface CleanerProgressionData {
  cleaner_id: number;
  current_badge: string;
  reliability_score: number;
  completion_rate: number;
  cancellation_rate: number;
  response_rate: number;
  average_rating: number;
  total_reviews: number;
  completed_jobs: number;
  repeat_clients: number;
  recommendation_percentage: number;
  badge_progress: BadgeProgress;
  milestones: ProgressMetric[];
  overall_progress: number;
  encouragement: string;
}

// Times are read back from Postgres as "HH:MM:SS" but must be sent as "HH:MM".
export type AvailabilitySlotStatus = "available" | "busy" | "unavailable";

// availability.CleanerAvailability
export interface CleanerAvailability {
  id: number;
  cleaner_id: number;
  available_date: string;
  start_time: string;
  end_time: string;
  status: AvailabilitySlotStatus | string;
  notes: string;
  created_at: string;
  updated_at: string;
}

// availability.CleanerAvailabilityRequest / UpdateAvailabilityRequest.
// status defaults to "available".
export interface AvailabilitySlotRequest {
  available_date: string;
  start_time: string;
  end_time: string;
  status?: AvailabilitySlotStatus;
  notes?: string;
}

// availability.RecurringAvailability
export interface RecurringAvailability {
  id: number;
  cleaner_id: number;
  weekday: number; // 0 = Sunday, 1 = Monday, etc.
  start_time: string;
  end_time: string;
  status: AvailabilitySlotStatus | string;
  created_at: string;
  updated_at: string;
}

// availability.CreateRecurringAvailabilityRequest
export interface RecurringAvailabilityRequest {
  weekday: number;
  start_time: string;
  end_time: string;
  status?: AvailabilitySlotStatus;
}

// availability.AvailabilityOverride. Note the response says
// "availability_date" while the request says "available_date".
export interface AvailabilityOverride {
  id: number;
  cleaner_id: number;
  availability_date: string;
  start_time: string;
  end_time: string;
  status: AvailabilitySlotStatus | string;
  reason: string;
  created_at: string;
  updated_at: string;
}

// availability.CreateAvailabilityOverrideRequest. status defaults to "unavailable".
export interface AvailabilityOverrideRequest {
  available_date: string;
  start_time: string;
  end_time: string;
  status?: AvailabilitySlotStatus;
  reason?: string;
}

// availability.AvailabilityBlock
export interface AvailabilityBlock {
  id: number;
  cleaner_id: number;
  start_at: string;
  end_at: string;
  reason: string;
  created_at: string;
  updated_at: string;
}

// availability.CreateAvailabilityBlockRequest. RFC 3339 times; reason is required.
export interface AvailabilityBlockRequest {
  start_at: string;
  end_at: string;
  reason: string;
}

// availability.AvailabilitySettings. Defaults when never saved: 120 / 60 / 480 / 30 / 90, Europe/London.
export interface AvailabilitySettings {
  cleaner_id: number;
  min_notice_minutes: number;
  min_booking_minutes: number;
  max_booking_minutes: number;
  buffer_minutes: number;
  booking_horizon_days: number;
  timezone: string;
  created_at: string;
  updated_at: string;
}

export type AvailabilitySettingsRequest = Omit<AvailabilitySettings, "cleaner_id" | "created_at" | "updated_at">;

// availability.CalendarSlot. Source is where the slot came from.
export interface CalendarSlot {
  date: string;
  start_time: string;
  end_time: string;
  status: AvailabilitySlotStatus | string;
  source: "recurring" | "specific" | "override" | "block" | string;
  reason: string;
}

// POST /available-now/me response (availablenow.CleanerAvailableNow)
export interface CleanerAvailableNow {
  id: number;
  cleaner_id: number;
  is_available: boolean;
  available_from: string;
  available_until: string;
  location: string;
  travel_radius_miles: number;
  job_types: string[];
  created_at: string;
  updated_at: string;
}

// GET /available-now/me response (availablenow.AvailableNowStatusResponse)
export interface AvailableNowStatus {
  is_available: boolean;
  available_until?: string;
  minutes_remaining: number;
}

// availablenow.SetAvailableNowRequest. duration_minutes must be 30–720
// (0 means the 120-minute default); location and job_types are required.
export interface SetAvailableNowRequest {
  duration_minutes: number;
  location: string;
  travel_radius_miles: number;
  job_types: string[];
}

export interface AvailableCleaner {
  cleaner_id: number;
  full_name: string;
  location: string;
  travel_radius_miles: number;
  available_until: string;
  job_types: string[];
  average_rating: number;
  total_reviews: number;
  reliability_score: number;
  badge: string;
  is_verified: boolean;
  dbs_verified: boolean;
  usually_responds_minutes: number;
}

export interface JobInvitation {
  id: number;
  job_id: number;
  client_id: number;
  cleaner_id: number;
  status: string;
  message: string;
  created_at: string;
  updated_at: string;
}

export interface WorkProof {
  id: number;
  booking_id: number;
  cleaner_id: number;
  proof_type: "before" | "after";
  photo_url: string;
  caption: string;
  created_at: string;
}

export interface BookingProofSummary {
  booking_id: number;
  cleaner_id: number;
  before_photos: WorkProof[];
  after_photos: WorkProof[];
  before_count: number;
  after_count: number;
  has_before_proof: boolean;
  has_after_proof: boolean;
  is_verified_work: boolean;
  last_uploaded_at?: string;
}

export interface VerifiedWorkSummary {
  cleaner_id: number;
  verified_jobs: number;
  before_photos: number;
  after_photos: number;
  total_photos: number;
}

// savedjobs.SavedJob
export interface SavedJobItem {
  id: number;
  user_id: number;
  job_id: number;
  created_at: string;
}

// jobalerts.JobAlert
export interface JobAlert {
  id: number;
  user_id: number;
  location: string;
  job_type: string;
  minimum_budget: number;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface CreateJobAlertRequest {
  location: string;
  job_type: string;
  minimum_budget: number;
}

export interface UpdateJobAlertRequest extends CreateJobAlertRequest {
  is_active: boolean;
}

// jobpulse.JobPulse
export type JobPulseLevel = "quiet" | "active" | "heating_up" | "high_competition";

export interface JobPulse {
  job_id: number;
  application_count: number;
  recent_application_count: number;
  job_age_hours: number;
  has_booking: boolean;
  is_filled: boolean;
  pulse_level: JobPulseLevel;
  pulse_score: number;
  message: string;
  updated_at: string;
}

// messages.Message (job messages, separate from booking chat)
export interface JobMessage {
  id: number;
  job_id: number;
  sender_id: number;
  receiver_id: number;
  content: string;
  is_read: boolean;
  created_at: string;
  updated_at: string;
}

// subscriptions.SubscriptionPlan
export type PlanType = "household" | "solo" | "duo" | "small_team" | "company" | "recruiter" | "business_client" | "";
export type BillingInterval = "monthly" | "annual";

export interface SubscriptionPlan {
  id: number;
  name: string;
  role_type: string;
  plan_type: PlanType;
  subscription_tier: "legacy" | "standard" | "premium";
  price_pence: number;
  billing_interval: BillingInterval | string;
  application_limit: number;
  job_post_limit: number;
  cleaner_seat_limit: number;
  posting_included: boolean;
  analytics_enabled: boolean;
  team_management: boolean;
  recruitment_tools: boolean;
  domestic_only: boolean;
  job_pulse_enabled: boolean;
  rebooking_enabled: boolean;
  my_cleaners_enabled: boolean;
  company_profile: boolean;
  shared_team_profile: boolean;
  applicant_management: boolean;
  included_permanent_seats: number;
  extra_permanent_seat_price_pence: number;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

// subscriptions.UserSubscription. Statuses come from Stripe reconciliation
// as well as Jobira ("trial", "active", "past_due", "cancelled", "expired").
export interface UserSubscription {
  id: number;
  user_id: number;
  plan_id: number | null;
  status: string;
  trial_started_at: string;
  trial_ends_at: string | null;
  current_period_start: string | null;
  current_period_end: string | null;
  cancel_at: string | null;
  created_at: string;
  updated_at: string;
}

// subscriptionaccess.CleanerAccessStatus
export interface CleanerAccessStatus {
  user_id: number;
  subscription_status: string;
  trial_active: boolean;
  launch_grace_active: boolean;
  premium: boolean;
  can_view_jobs: boolean;
  can_apply: boolean;
  can_view_client_details: boolean;
  has_instant_alerts: boolean;
  has_priority_placement: boolean;
  has_premium_profile: boolean;
  has_early_job_access: boolean;
  application_count: number;
  free_application_limit: number;
  applications_today: number;
  daily_application_limit: number;
  free_job_visibility_delay_minutes: number;
  upgrade_message: string;
}

// subscriptionaccess.ClientAccessStatus
export interface ClientAccessStatus {
  user_id: number;
  subscription_status: string;
  launch_grace_active: boolean;
  premium: boolean;
  can_post_job: boolean;
  can_view_applicants: boolean;
  can_contact_cleaners: boolean;
  can_use_repeat_booking: boolean;
  jobs_posted_today: number;
  daily_job_post_limit: number;
  free_job_post_limit: number;
  job_post_count: number;
  upgrade_message: string;
}

// payg.Postingfee. The amount tag really is "amount_price".
export type PaygJobType = "domestic" | "deep_clean" | "end_of_tenancy" | "airbnb" | "commercial" | "recruitment";

export interface PostingFee {
  job_type: PaygJobType;
  amount_price: number;
  currency: string;
}

// payg.PostingPayment
export interface PostingPayment {
  id: number;
  job_id: number;
  user_id: number;
  job_type: string;
  amount_pence: number;
  currency: string;
  stripe_checkout_session_id?: string;
  stripe_payment_intent_id: string;
  status: "pending" | "paid" | "failed" | "cancelled" | "expired";
  created_at: string;
  updated_at: string;
}

// companyaccounts
export type CompanyRole = "owner" | "admin" | "cleaner";
export type CompanyMemberStatus = "active" | "inactive";

// The sign-up families that work through a shared workspace (POST /companies).
// The API only accepts the type that matches the owner's own family.
export type WorkspaceType = "duo" | "small_team" | "company" | "recruiter";

export interface Company {
  id: number;
  owner_id: number;
  /** Empty in GET /companies/me. */
  account_type?: WorkspaceType | "";
  name: string;
  description: string;
  created_at: string;
  updated_at: string;
}

export interface CompanyMembership {
  company: Company;
  role: CompanyRole;
  status: CompanyMemberStatus;
}

export interface CompanyMember {
  id: number;
  company_id: number;
  user_id: number;
  full_name: string;
  role: CompanyRole;
  status: CompanyMemberStatus;
  is_verified: boolean;
  reliability_score: number;
  badge: string;
  created_at: string;
}

export interface CompanySeatUsage {
  company_id: number;
  seat_limit: number;
  seats_used: number;
  seats_remaining: number;
}

export interface CompanyDashboard {
  company: Company;
  total_members: number;
  active_cleaners: number;
  inactive_cleaners: number;
  admin_count: number;
  seat_usage: CompanySeatUsage;
}

// cleaningteam
export interface CleaningTeamMember {
  cleaner_id: number;
  cleaner_name: string;
  service_role: string;
  services: string[] | null;
  location: string;
  availability_status: string;
  is_verified: boolean;
  is_favorite: boolean;
  is_preferred: boolean;
  relationship_type: string;
  private_note: string;
  completed_jobs_together: number;
  last_booking_id: number | null;
  last_booked_at: string | null;
  can_rebook: boolean;
  average_rating: number;
  total_reviews: number;
  reliability_score: number;
  badge: string;
}

export interface CleaningTeam {
  client_id: number;
  total_members: number;
  preferred_count: number;
  favorite_count: number;
  housekeeper_count: number;
  members: CleaningTeamMember[] | null;
}

export interface BillingPlan {
  id: number;
  name: string;
  role_type: string;
  price_pence: number;
  stripe_price_id?: string;
}

export interface CheckoutSessionResponse {
  url: string;
  session_id: string;
}

export interface BillingPortalResponse {
  url: string;
}

export interface ValidatePromoCodeRequest {
  code: string;
  plan_id: number;
}

export interface ValidatePromoCodeResponse {
  code: string;
  valid: boolean;
  description: string;
  discount_type: string;
  percentage_off: number;
  fixed_amount_pence: number;
  free_months: number;
}

export interface Conversation {
  id: number;
  booking_id: number;
  client_id: number;
  cleaner_id: number;
  status: string;
  last_message_at?: string;
  created_at: string;
  updated_at: string;
}

export interface Message {
  id: number;
  conversation_id: number;
  sender_id: number;
  message_type: string;
  content: string;
  is_read: boolean;
  read_at?: string;
  created_at: string;
  updated_at: string;
}

export interface ConversationSummary {
  id: number;
  booking_id: number;
  client_id: number;
  cleaner_id: number;
  status: string;
  other_user_id: number;
  other_user_name: string;
  last_message?: string;
  last_message_sender?: number;
  last_message_at?: string;
  unread_count: number;
  created_at: string;
}

export interface NotificationItem {
  id: number;
  user_id: number;
  title: string;
  message: string;
  type: string;
  is_read: boolean;
  created_at: string;
  updated_at: string;
}

export interface AdminDashboardStatus {
  total_users: number;
  clients: number;
  cleaners: number;
  companies: number;
  active_jobs: number;
  completed_bookings: number;
  pending_verifications: number;
  open_reports: number;
  bookings_today: number;
}

// verifications.VerificationRequest
export interface VerificationRequest {
  id: number;
  user_id: number;
  verification_type: string;
  /** Empty for uploaded documents, which are stored privately. */
  document_url: string;
  status: "pending" | "approved" | "rejected";
  admin_notes: string;
  reviewed_by: number | null;
  reviewed_at: string | null;
  created_at: string;
  updated_at: string;
}

export interface ReportItem {
  id: number;
  reporter_id: number;
  reported_user_id: number | null;
  job_id: number | null;
  booking_id: number | null;
  report_type: string;
  reason: string;
  details: string;
  status: ReportStatus;
  admin_notes: string;
  reviewed_by: number | null;
  reviewed_at: string | null;
  created_at: string;
  updated_at: string;
}

export class ApiError extends Error {
  status: number;
  data: unknown;

  constructor(message: string, status: number, data?: unknown) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.data = data;
  }
}

const TOKEN_STORAGE_KEY = "jobira_auth_token";
const USER_STORAGE_KEY = "jobira_auth_user";

export function getStoredToken(): string | null {
  if (typeof window === "undefined") return null;
  return localStorage.getItem(TOKEN_STORAGE_KEY);
}

export function setStoredToken(token: string): void {
  if (typeof window === "undefined") return;
  localStorage.setItem(TOKEN_STORAGE_KEY, token);
}

export function removeStoredToken(): void {
  if (typeof window === "undefined") return;
  localStorage.removeItem(TOKEN_STORAGE_KEY);
  localStorage.removeItem(USER_STORAGE_KEY);
}

export function getStoredUser(): UserPayload | null {
  if (typeof window === "undefined") return null;
  const raw = localStorage.getItem(USER_STORAGE_KEY);
  if (!raw) return null;
  try {
    return JSON.parse(raw);
  } catch {
    return null;
  }
}

export function setStoredUser(user: UserPayload): void {
  if (typeof window === "undefined") return;
  localStorage.setItem(USER_STORAGE_KEY, JSON.stringify(user));
}

export const API_BASE_URL = (
  import.meta.env.VITE_API_URL || "http://localhost:8080"
).replace(/\/+$/, "");

let onUnauthorizedCallback: (() => void) | null = null;

export function setOnUnauthorized(callback: () => void) {
  onUnauthorizedCallback = callback;
}

export async function request<T>(
  endpoint: string,
  options: RequestInit = {}
): Promise<T> {
  const url = endpoint.startsWith("http")
    ? endpoint
    : `${API_BASE_URL}${endpoint.startsWith("/") ? "" : "/"}${endpoint}`;

  const token = getStoredToken();
  const headers = new Headers(options.headers || {});

  if (!headers.has("Content-Type") && !(options.body instanceof FormData)) {
    headers.set("Content-Type", "application/json");
  }

  if (token && !headers.has("Authorization")) {
    headers.set("Authorization", `Bearer ${token}`);
  }

  const response = await fetch(url, {
    ...options,
    headers,
  });

  if (response.status === 401) {
    removeStoredToken();
    if (onUnauthorizedCallback) {
      onUnauthorizedCallback();
    }
  }

  const contentType = response.headers.get("content-type") || "";
  const isJson = contentType.includes("application/json");

  const payload: unknown = isJson ? await response.json().catch(() => null) : await response.text();

  if (!response.ok) {
    const errorMessage =
      payload && typeof payload === "object" && "error" in payload
        ? String(payload.error)
        : `Request failed with status ${response.status}`;

    // A suspended account gets 403 on every request; end the session so the
    // person lands on the login page, which explains the suspension.
    if (response.status === 403 && errorMessage === "account is suspended") {
      removeStoredToken();
      onUnauthorizedCallback?.();
    }
    throw new ApiError(errorMessage, response.status, payload);
  }

  return payload as T;
}

export const authApi = {
  login: async (credentials: LoginRequest): Promise<AuthResponse> => {
    const data = await request<AuthResponse>("/auth/login", {
      method: "POST",
      body: JSON.stringify(credentials),
    });
    setStoredToken(data.token);
    setStoredUser(data.user);
    return data;
  },

  register: async (credentials: RegisterRequest): Promise<AuthResponse> => {
    const data = await request<AuthResponse>("/auth/register", {
      method: "POST",
      body: JSON.stringify(credentials),
    });
    setStoredToken(data.token);
    setStoredUser(data.user);
    return data;
  },

  getCurrentUser: async (): Promise<UserPayload> => {
    const user = await request<UserPayload>("/user/me", {
      method: "GET",
    });
    setStoredUser(user);
    return user;
  },

  logout: () => {
    removeStoredToken();
  },
};

export const jobsApi = {
  // Open jobs, newest first. Without filters this is GET /jobs, which is
  // paged (limit defaults to 50, max 100). /jobs/search is not paged.
  list: async (params?: SearchJobParams, page?: { limit?: number; offset?: number }): Promise<Job[]> => {
    const query = new URLSearchParams();
    if (params?.location) query.set("location", params.location);
    if (params?.job_type) query.set("job_type", params.job_type);
    if (params?.listing_type) query.set("listing_type", params.listing_type);
    if (params?.min_budget) query.set("min_budget", String(params.min_budget));

    const qs = query.toString();
    if (qs) {
      return (await request<Job[] | null>(`/jobs/search?${qs}`, { method: "GET" })) ?? [];
    }

    const paging = new URLSearchParams();
    if (page?.limit) paging.set("limit", String(page.limit));
    if (page?.offset) paging.set("offset", String(page.offset));
    const pagingQs = paging.toString();
    return (await request<Job[] | null>(pagingQs ? `/jobs?${pagingQs}` : "/jobs", { method: "GET" })) ?? [];
  },

  getById: async (id: number): Promise<Job> => {
    return request<Job>(`/jobs/${id}`, { method: "GET" });
  },

  create: async (jobData: CreateJobRequest): Promise<Job> => {
    return request<Job>("/jobs", {
      method: "POST",
      body: JSON.stringify({
        ...(jobData.company_id ? { company_id: jobData.company_id } : {}),
        title: jobData.title,
        description: jobData.description,
        location: jobData.location,
        job_type: jobData.job_type,
        job_purpose: jobData.job_purpose,
        listing_type: jobData.listing_type,
        budget: Number(jobData.budget),
        ...(jobData.vacancy_count ? { vacancy_count: jobData.vacancy_count } : {}),
        ...(jobData.requires_right_to_work ? { requires_right_to_work: true } : {}),
      }),
    });
  },

  listMine: async (): Promise<Job[]> => {
    return request<Job[]>("/jobs/mine", { method: "GET" });
  },

  // PUT does not validate listing_type, so always send the job's current value.
  // Status is ignored here; use changeStatus.
  update: async (id: number, updateData: UpdateJobRequest): Promise<Job> => {
    return request<Job>(`/jobs/${id}`, {
      method: "PUT",
      body: JSON.stringify(updateData),
    });
  },

  // Allowed transitions: open <-> paused, open|paused -> closed. Others return 409.
  changeStatus: async (id: number, status: "open" | "paused" | "closed"): Promise<Job> => {
    return request<Job>(`/jobs/${id}/status`, {
      method: "PATCH",
      body: JSON.stringify({ status }),
    });
  },

  // The copy goes through the normal create path, so it may come back
  // pending_payment or hit the post limit just like a new job.
  duplicate: async (id: number): Promise<Job> => {
    return request<Job>(`/jobs/${id}/duplicate`, { method: "POST" });
  },

  delete: async (id: number): Promise<{ message: string }> => {
    return request<{ message: string }>(`/jobs/${id}`, {
      method: "DELETE",
    });
  },
};

export const applicationsApi = {
  apply: async (
    jobId: number,
    data: CreateApplicationRequest
  ): Promise<Application> => {
    return request<Application>(`/applications/jobs/${jobId}`, {
      method: "POST",
      body: JSON.stringify({
        cover_message: data.cover_message,
        proposed_rate: Number(data.proposed_rate),
      }),
    });
  },

  listMine: async (): Promise<Application[]> => {
    return request<Application[]>("/applications/mine", {
      method: "GET",
    });
  },

  listForJob: async (jobId: number): Promise<Application[]> => {
    return request<Application[]>(`/applications/jobs/${jobId}`, {
      method: "GET",
    });
  },

  getById: async (id: number): Promise<Application> => {
    return request<Application>(`/applications/${id}`, {
      method: "GET",
    });
  },

  // Client (job owner) or admin only.
  updateStatus: async (id: number, status: ApplicationStatus): Promise<Application> => {
    return request<Application>(`/applications/${id}/status`, {
      method: "PATCH",
      body: JSON.stringify({ status }),
    });
  },

  // Cleaner only; allowed while pending, shortlisted or invited.
  withdraw: async (id: number): Promise<Application> => {
    return request<Application>(`/applications/${id}/withdraw`, { method: "PATCH" });
  },

  getTimeline: async (id: number): Promise<ApplicationTimeline> => {
    return request<ApplicationTimeline>(`/application-timeline/applications/${id}`, { method: "GET" });
  },
};

export const matchScoreApi = {
  getMyJobMatches: async (): Promise<CleanerJobMatches> => {
    return request<CleanerJobMatches>("/match-score/jobs/mine", { method: "GET" });
  },

  getJobMatches: async (jobId: number): Promise<JobMatches> => {
    return request<JobMatches>(`/match-score/jobs/${jobId}`, { method: "GET" });
  },
};

export const topOffersApi = {
  // Default page size is 50; ask for the maximum (100) so every applicant is covered.
  getForJob: async (jobId: number): Promise<TopOfferResult> => {
    return request<TopOfferResult>(`/top-offers/jobs/${jobId}?limit=100`, { method: "GET" });
  },

  getMineForApplication: async (applicationId: number): Promise<TopOfferSummary> => {
    return request<TopOfferSummary>(`/top-offers/applications/${applicationId}/mine`, { method: "GET" });
  },
};

export const profilesApi = {
  search: async (
    params?: Record<string, string | number | boolean>
  ): Promise<CleanerProfile[]> => {
    const query = new URLSearchParams();
    if (params) {
      Object.entries(params).forEach(([key, val]) => {
        if (val !== undefined && val !== null && val !== "") {
          query.set(key, String(val));
        }
      });
    }
    const qs = query.toString();
    const endpoint = qs ? `/profiles/search?${qs}` : "/profiles/search";
    return request<CleanerProfile[]>(endpoint, { method: "GET" });
  },

  getMine: async (): Promise<CleanerProfile> => {
    return request<CleanerProfile>("/profiles/me", { method: "GET" });
  },

  create: async (data: ProfileRequest): Promise<CleanerProfile> => {
    return request<CleanerProfile>("/profiles", {
      method: "POST",
      body: JSON.stringify(data),
    });
  },

  // PUT replaces every field; empty values fall back to server defaults
  // (e.g. availability_status -> "available_immediately"), so send them all.
  update: async (data: ProfileRequest): Promise<CleanerProfile> => {
    return request<CleanerProfile>("/profiles/me", {
      method: "PUT",
      body: JSON.stringify(data),
    });
  },

  updateAvailabilityStatus: async (availability_status: AvailabilityStatus): Promise<CleanerProfile> => {
    return request<CleanerProfile>("/profiles/me/availability", {
      method: "PATCH",
      body: JSON.stringify({ availability_status }),
    });
  },

  getStrength: async (): Promise<ProfileStrength> => {
    return request<ProfileStrength>("/profiles/me/strength", {
      method: "GET",
    });
  },

  getHistory: async (filter: "all" | "completed" | "cancelled" = "all"): Promise<JobHistoryItem[]> => {
    const path = {
      all: "/profiles/me/history",
      completed: "/profiles/me/completed-jobs",
      cancelled: "/profiles/me/cancelled-jobs",
    }[filter];
    const res = await request<JobHistoryItem[] | null>(path, { method: "GET" });
    return res ?? [];
  },
};

export const clientDashboardApi = {
  getMine: async (): Promise<ClientDashboardData> => {
    return request<ClientDashboardData>("/client-dashboard/me", { method: "GET" });
  },
};

export const cleanerDashboardApi = {
  getMine: async (): Promise<CleanerDashboardData> => {
    return request<CleanerDashboardData>("/cleaner-dashboard/me", { method: "GET" });
  },
};

export const cleanerProgressionApi = {
  getMine: async (): Promise<CleanerProgressionData> => {
    return request<CleanerProgressionData>("/cleaner-progression/me", { method: "GET" });
  },
};

// Several list endpoints encode an empty Go slice as null.
async function requestList<T>(endpoint: string): Promise<T[]> {
  return (await request<T[] | null>(endpoint, { method: "GET" })) ?? [];
}

export const availabilityApi = {
  listMine: () => requestList<CleanerAvailability>("/availability/me"),

  create: async (data: AvailabilitySlotRequest): Promise<CleanerAvailability> => {
    return request<CleanerAvailability>("/availability", {
      method: "POST",
      body: JSON.stringify(data),
    });
  },

  // All-or-nothing: one invalid or conflicting slot rejects the whole batch.
  createBulk: async (slots: AvailabilitySlotRequest[]): Promise<CleanerAvailability[]> => {
    return request<CleanerAvailability[]>("/availability/bulk", {
      method: "POST",
      body: JSON.stringify({ slots }),
    });
  },

  update: async (id: number, data: AvailabilitySlotRequest): Promise<CleanerAvailability> => {
    return request<CleanerAvailability>(`/availability/${id}`, {
      method: "PUT",
      body: JSON.stringify(data),
    });
  },

  delete: async (id: number): Promise<{ message: string }> => {
    return request<{ message: string }>(`/availability/${id}`, { method: "DELETE" });
  },

  listRecurring: () => requestList<RecurringAvailability>("/availability/recurring/me"),

  createRecurring: async (data: RecurringAvailabilityRequest): Promise<RecurringAvailability> => {
    return request<RecurringAvailability>("/availability/recurring", {
      method: "POST",
      body: JSON.stringify(data),
    });
  },

  createRecurringBulk: async (slots: RecurringAvailabilityRequest[]): Promise<RecurringAvailability[]> => {
    return request<RecurringAvailability[]>("/availability/recurring/bulk", {
      method: "POST",
      body: JSON.stringify({ slots }),
    });
  },

  updateRecurring: async (id: number, data: RecurringAvailabilityRequest): Promise<RecurringAvailability> => {
    return request<RecurringAvailability>(`/availability/recurring/${id}`, {
      method: "PUT",
      body: JSON.stringify(data),
    });
  },

  deleteRecurring: async (id: number): Promise<{ message: string }> => {
    return request<{ message: string }>(`/availability/recurring/${id}`, { method: "DELETE" });
  },

  // Upcoming overrides only (today to one year ahead).
  listOverrides: () => requestList<AvailabilityOverride>("/availability/overrides/me"),

  createOverride: async (data: AvailabilityOverrideRequest): Promise<AvailabilityOverride> => {
    return request<AvailabilityOverride>("/availability/overrides", {
      method: "POST",
      body: JSON.stringify(data),
    });
  },

  deleteOverride: async (id: number): Promise<{ message: string }> => {
    return request<{ message: string }>(`/availability/overrides/${id}`, { method: "DELETE" });
  },

  listBlocks: () => requestList<AvailabilityBlock>("/availability/blocks/me"),

  createBlock: async (data: AvailabilityBlockRequest): Promise<AvailabilityBlock> => {
    return request<AvailabilityBlock>("/availability/blocks", {
      method: "POST",
      body: JSON.stringify(data),
    });
  },

  deleteBlock: async (id: number): Promise<{ message: string }> => {
    return request<{ message: string }>(`/availability/blocks/${id}`, { method: "DELETE" });
  },

  getSettings: async (): Promise<AvailabilitySettings> => {
    return request<AvailabilitySettings>("/availability/settings/me", { method: "GET" });
  },

  updateSettings: async (data: AvailabilitySettingsRequest): Promise<AvailabilitySettings> => {
    return request<AvailabilitySettings>("/availability/settings/me", {
      method: "PUT",
      body: JSON.stringify(data),
    });
  },

  // Public. from/to are YYYY-MM-DD, at most 366 days apart.
  getCalendar: (cleanerId: number, from: string, to: string) =>
    requestList<CalendarSlot>(`/availability/cleaners/${cleanerId}/calendar?from=${from}&to=${to}`),

  // Public. Returns 404 when nothing is free within `days` (max 90).
  getNextAvailable: async (cleanerId: number, days = 30): Promise<CalendarSlot> => {
    return request<CalendarSlot>(`/availability/cleaners/${cleanerId}/next-available?days=${days}`, { method: "GET" });
  },
};

export const availableNowApi = {
  getMine: async (): Promise<AvailableNowStatus> => {
    return request<AvailableNowStatus>("/available-now/me", { method: "GET" });
  },

  setMine: async (data: SetAvailableNowRequest): Promise<CleanerAvailableNow> => {
    return request<CleanerAvailableNow>("/available-now/me", {
      method: "POST",
      body: JSON.stringify(data),
    });
  },

  disableMine: async (): Promise<{ message: string }> => {
    return request<{ message: string }>("/available-now/me", { method: "DELETE" });
  },

  search: async (params?: Record<string, string | number>): Promise<AvailableCleaner[]> => {
    const query = new URLSearchParams();
    if (params) {
      Object.entries(params).forEach(([k, v]) => {
        if (v !== undefined && v !== null && v !== "") query.set(k, String(v));
      });
    }
    const qs = query.toString();
    return request<AvailableCleaner[]>(qs ? `/available-now/cleaners?${qs}` : "/available-now/cleaners", { method: "GET" });
  },
};

export const jobInvitationsApi = {
  listReceived: () => requestList<JobInvitation>("/job-invitations/me"),

  listSent: () => requestList<JobInvitation>("/job-invitations/sent"),

  // 409 when the cleaner was already invited; 403 unless the caller owns the job.
  create: async (jobId: number, data: { cleaner_id: number; message?: string }): Promise<JobInvitation> => {
    return request<JobInvitation>(`/job-invitations/jobs/${jobId}`, {
      method: "POST",
      body: JSON.stringify(data),
    });
  },
};

export const workProofApi = {
  getSummary: async (cleanerId: number): Promise<VerifiedWorkSummary> => {
    return request<VerifiedWorkSummary>(`/work-proof/cleaners/${cleanerId}`, { method: "GET" });
  },

  getBookingProof: async (bookingId: number): Promise<BookingProofSummary> => {
    return request<BookingProofSummary>(`/work-proof/bookings/${bookingId}`, { method: "GET" });
  },

  create: async (bookingId: number, data: { proof_type: "before" | "after"; photo_url: string; caption?: string }): Promise<WorkProof> => {
    return request<WorkProof>(`/work-proof/bookings/${bookingId}`, {
      method: "POST",
      body: JSON.stringify(data),
    });
  },

  delete: async (proofId: number): Promise<{ message: string }> => {
    return request<{ message: string }>(`/work-proof/${proofId}`, { method: "DELETE" });
  },
};

export const savedJobsApi = {
  listMine: () => requestList<SavedJobItem>("/saved-jobs/me"),

  // 409 when the job is already saved.
  save: async (jobId: number): Promise<SavedJobItem> => {
    return request<SavedJobItem>("/saved-jobs", {
      method: "POST",
      body: JSON.stringify({ job_id: jobId }),
    });
  },

  delete: async (jobId: number): Promise<{ message: string }> => {
    return request<{ message: string }>(`/saved-jobs/${jobId}`, { method: "DELETE" });
  },
};

export const bookingsApi = {
  create: async (data: CreateBookingRequest): Promise<Booking> => {
    return request<Booking>("/bookings", {
      method: "POST",
      body: JSON.stringify(data),
    });
  },

  listMine: () => requestList<Booking>("/bookings/me"),

  getById: async (id: number): Promise<Booking> => {
    return request<Booking>(`/bookings/${id}`, { method: "GET" });
  },

  // Cleaner (or admin) only, while pending.
  confirm: async (id: number): Promise<Booking> => {
    return request<Booking>(`/bookings/${id}/confirm`, { method: "PATCH" });
  },

  start: async (id: number): Promise<Booking> => {
    return request<Booking>(`/bookings/${id}/start`, { method: "PATCH" });
  },

  complete: async (id: number): Promise<Booking> => {
    return request<Booking>(`/bookings/${id}/complete`, { method: "PATCH" });
  },

  cancel: async (id: number, reason: string): Promise<Booking> => {
    return request<Booking>(`/bookings/${id}/cancel`, {
      method: "PATCH",
      body: JSON.stringify({ reason }),
    });
  },

  // Client (or admin) only, once completed. Rating 1–5 and a comment are required.
  close: async (id: number, data: CloseBookingRequest): Promise<Booking> => {
    return request<Booking>(`/bookings/${id}/close`, {
      method: "PATCH",
      body: JSON.stringify(data),
    });
  },

  // Client only, on a confirmed booking from 15 minutes after its start.
  reportNoShow: async (id: number, reason: string): Promise<Booking> => {
    return request<Booking>(`/bookings/${id}/no-show`, {
      method: "POST",
      body: JSON.stringify({ reason }),
    });
  },

  // Cleaner only, once, while the report is "reported".
  respondToNoShow: async (id: number, response: string): Promise<Booking> => {
    return request<Booking>(`/bookings/${id}/no-show/respond`, {
      method: "POST",
      body: JSON.stringify({ response }),
    });
  },

  // Admin only. "confirmed" also cancels the booking.
  reviewNoShow: async (id: number, decision: "confirmed" | "rejected", note: string): Promise<Booking> => {
    return request<Booking>(`/bookings/${id}/no-show/review`, {
      method: "PATCH",
      body: JSON.stringify({ decision, note }),
    });
  },
};

export const bookingTimelineApi = {
  get: async (bookingId: number): Promise<BookingTimeline> => {
    return request<BookingTimeline>(`/booking-timeline/${bookingId}`, { method: "GET" });
  },
};

export const workHistoryApi = {
  // Client or cleaner only; admins get 403.
  listMine: () => requestList<WorkHistoryEntry>("/work-history/me"),

  getForBooking: async (bookingId: number): Promise<WorkHistoryDetail> => {
    return request<WorkHistoryDetail>(`/work-history/bookings/${bookingId}`, { method: "GET" });
  },
};

export const repeatBookingsApi = {
  // Posts a new job and invites the cleaner to it.
  requestCleaner: async (cleanerId: number, data: CreateRepeatBookingRequest): Promise<RepeatBooking> => {
    return request<RepeatBooking>(`/repeat-bookings/cleaners/${cleanerId}`, {
      method: "POST",
      body: JSON.stringify(data),
    });
  },

  listMine: () => requestList<RepeatBooking>("/repeat-bookings/me"),

  // Only for completed or closed bookings. 409 when the cleaner has no
  // matching date-specific availability for the requested time.
  bookAgain: async (bookingId: number, data: BookAgainRequest): Promise<RepeatBookingRequest> => {
    return request<RepeatBookingRequest>(`/repeat-bookings/bookings/${bookingId}/book-again`, {
      method: "POST",
      body: JSON.stringify(data),
    });
  },
};

export const preferredCleanersApi = {
  listMine: () => requestList<PreferredCleanerSummary>("/preferred-cleaners/me"),

  add: async (cleanerId: number): Promise<PreferredCleaner> => {
    return request<PreferredCleaner>("/preferred-cleaners", {
      method: "POST",
      body: JSON.stringify({ cleaner_id: cleanerId }),
    });
  },

  remove: async (cleanerId: number): Promise<{ message: string }> => {
    return request<{ message: string }>(`/preferred-cleaners/${cleanerId}`, { method: "DELETE" });
  },
};

export const favoritesApi = {
  listMine: async (): Promise<FavoriteCleaner[]> => {
    return request<FavoriteCleaner[]>("/favorites", { method: "GET" });
  },

  add: async (cleanerId: number): Promise<FavoriteCleaner> => {
    return request<FavoriteCleaner>("/favorites", {
      method: "POST",
      body: JSON.stringify({ cleaner_id: cleanerId }),
    });
  },

  remove: async (cleanerId: number): Promise<{ message: string }> => {
    return request<{ message: string }>(`/favorites/${cleanerId}`, {
      method: "DELETE",
    });
  },
};

export const reviewsApi = {
  create: async (jobId: number, data: CreateReviewRequest): Promise<Review> => {
    return request<Review>(`/reviews/jobs/${jobId}`, {
      method: "POST",
      body: JSON.stringify(data),
    });
  },

  listMine: async (): Promise<Review[]> => {
    return request<Review[]>("/reviews/me", { method: "GET" });
  },

  listByCleaner: async (cleanerId: number): Promise<Review[]> => {
    return request<Review[]>(`/reviews/cleaners/${cleanerId}`, {
      method: "GET",
    });
  },
};

export const billingApi = {
  createCheckoutSession: async (data: { plan_id: number; promo_code?: string }): Promise<CheckoutSessionResponse> => {
    return request<CheckoutSessionResponse>("/billing/checkout", {
      method: "POST",
      body: JSON.stringify(data),
    });
  },

  createBillingPortalSession: async (): Promise<BillingPortalResponse> => {
    return request<BillingPortalResponse>("/billing/portal", {
      method: "POST",
    });
  },

  validatePromoCode: async (data: ValidatePromoCodeRequest): Promise<ValidatePromoCodeResponse> => {
    return request<ValidatePromoCodeResponse>("/billing/promo/validate", {
      method: "POST",
      body: JSON.stringify(data),
    });
  },
};

export const chatApi = {
  listConversations: async (): Promise<ConversationSummary[]> => {
    const res = await request<{ conversations?: ConversationSummary[] } | ConversationSummary[]>("/chat/conversations", { method: "GET" });
    if (Array.isArray(res)) return res;
    return res.conversations || [];
  },

  createConversation: async (bookingId: number): Promise<Conversation> => {
    const res = await request<{ conversation: Conversation }>("/chat/conversations", {
      method: "POST",
      body: JSON.stringify({ booking_id: bookingId }),
    });
    return res.conversation;
  },

  getConversation: async (id: number): Promise<Conversation> => {
    const res = await request<{ conversation: Conversation }>(`/chat/conversations/${id}`, { method: "GET" });
    return res.conversation;
  },

  listMessages: async (conversationId: number): Promise<Message[]> => {
    const res = await request<{ messages?: Message[] } | Message[]>(`/chat/conversations/${conversationId}/messages`, { method: "GET" });
    if (Array.isArray(res)) return res;
    return res.messages || [];
  },

  sendMessage: async (conversationId: number, content: string): Promise<Message> => {
    const res = await request<{ message: Message }>(`/chat/conversations/${conversationId}/messages`, {
      method: "POST",
      body: JSON.stringify({ content }),
    });
    return res.message;
  },

  markAsRead: async (conversationId: number): Promise<{ message: string }> => {
    return request<{ message: string }>(`/chat/conversations/${conversationId}/read`, {
      method: "POST",
    });
  },
};

// Job messages run between a job's client and one applicant. They are kept
// separate from booking chat (/chat) until that workflow is verified.
export const jobMessagesApi = {
  // Only the messages the caller sent or received on this job.
  list: (jobId: number) => requestList<JobMessage>(`/messages/jobs/${jobId}`),

  send: async (jobId: number, data: { receiver_id: number; content: string }): Promise<JobMessage> => {
    return request<JobMessage>(`/messages/jobs/${jobId}`, {
      method: "POST",
      body: JSON.stringify(data),
    });
  },
};

export const jobAlertsApi = {
  listMine: () => requestList<JobAlert>("/job-alerts/me"),

  create: async (data: CreateJobAlertRequest): Promise<JobAlert> => {
    return request<JobAlert>("/job-alerts", { method: "POST", body: JSON.stringify(data) });
  },

  // PUT replaces every field, so always send the full alert.
  update: async (id: number, data: UpdateJobAlertRequest): Promise<JobAlert> => {
    return request<JobAlert>(`/job-alerts/${id}`, { method: "PUT", body: JSON.stringify(data) });
  },

  delete: async (id: number): Promise<{ message: string }> => {
    return request<{ message: string }>(`/job-alerts/${id}`, { method: "DELETE" });
  },
};

// Public: no login needed.
export const jobPulseApi = {
  get: async (jobId: number): Promise<JobPulse> => {
    return request<JobPulse>(`/job-pulse/jobs/${jobId}`, { method: "GET" });
  },
};

export const subscriptionsApi = {
  // Public; active plans only, cheapest first.
  listPlans: () => requestList<SubscriptionPlan>("/subscriptions/plans"),

  // Resolves to null when the user has never had a subscription (404).
  getMine: async (): Promise<UserSubscription | null> => {
    try {
      return await request<UserSubscription>("/subscriptions/me", { method: "GET" });
    } catch (err) {
      if (err instanceof ApiError && err.status === 404) return null;
      throw err;
    }
  },
};

export const subscriptionAccessApi = {
  cleanerMe: async (): Promise<CleanerAccessStatus> => {
    return request<CleanerAccessStatus>("/subscription-access/me", { method: "GET" });
  },

  clientMe: async (): Promise<ClientAccessStatus> => {
    return request<ClientAccessStatus>("/subscription-access/client/me", { method: "GET" });
  },
};

// Pay-as-you-go job posting fees. Only for publishing jobs on Jobira,
// never for the cleaning work itself.
export const paygApi = {
  // Public. 400 for a job type that has no posting fee.
  getFee: async (jobType: PaygJobType): Promise<PostingFee> => {
    return request<PostingFee>(`/payg/fee?job_type=${encodeURIComponent(jobType)}`, { method: "GET" });
  },

  createPayment: async (data: { job_id: number; job_type: PaygJobType }): Promise<PostingPayment> => {
    return request<PostingPayment>("/payg/payment", { method: "POST", body: JSON.stringify(data) });
  },

  createCheckout: async (data: { payment_id: number; job_id: number; job_type: PaygJobType }): Promise<CheckoutSessionResponse> => {
    return request<CheckoutSessionResponse>("/payg/checkout", { method: "POST", body: JSON.stringify(data) });
  },

  listMine: () => requestList<PostingPayment>("/payg/payments/me"),
};

export const companiesApi = {
  listMine: () => requestList<CompanyMembership>("/companies/me"),

  create: async (data: { name: string; description: string; account_type: WorkspaceType }): Promise<Company> => {
    return request<Company>("/companies", { method: "POST", body: JSON.stringify(data) });
  },

  // Owners and admins only (403 otherwise).
  getDashboard: async (companyId: number): Promise<CompanyDashboard> => {
    return request<CompanyDashboard>(`/companies/${companyId}/dashboard`, { method: "GET" });
  },

  listMembers: (companyId: number) => requestList<CompanyMember>(`/companies/${companyId}/members`),

  // 402 when the seat limit is reached; 409 when the user is already a member.
  addMember: async (companyId: number, data: { user_id: number; role: "admin" | "cleaner" }): Promise<unknown> => {
    return request<unknown>(`/companies/${companyId}/members`, { method: "POST", body: JSON.stringify(data) });
  },

  removeMember: async (companyId: number, userId: number): Promise<unknown> => {
    return request<unknown>(`/companies/${companyId}/members/${userId}`, { method: "DELETE" });
  },

  updateMemberStatus: async (companyId: number, userId: number, status: CompanyMemberStatus): Promise<unknown> => {
    return request<unknown>(`/companies/${companyId}/members/${userId}/status`, {
      method: "PATCH",
      body: JSON.stringify({ status }),
    });
  },

  // Owner only.
  updateMemberRole: async (companyId: number, userId: number, role: "admin" | "cleaner"): Promise<unknown> => {
    return request<unknown>(`/companies/${companyId}/members/${userId}/role`, {
      method: "PATCH",
      body: JSON.stringify({ role }),
    });
  },
};

export const cleaningTeamApi = {
  getMine: async (): Promise<CleaningTeam> => {
    return request<CleaningTeam>("/cleaning-team/me", { method: "GET" });
  },
};

export const notificationsApi = {
  listMine: () => requestList<NotificationItem>("/notifications"),

  listUnread: () => requestList<NotificationItem>("/notifications/unread"),

  countUnread: async (): Promise<number> => {
    const res = await request<{ unread_count: number }>("/notifications/count", { method: "GET" });
    return res.unread_count;
  },

  markAsRead: async (id: number): Promise<{ message: string }> => {
    return request<{ message: string }>(`/notifications/${id}/read`, { method: "PATCH" });
  },

  markAllAsRead: async (): Promise<{ message: string }> => {
    return request<{ message: string }>("/notifications/read-all", { method: "PATCH" });
  },
};

// ---------------------------------------------------------------------------
// Sprint 4: trust & safety, admin, reputation, waitlist.
// ---------------------------------------------------------------------------

// verifications.KYCUploadTicketResult
export interface KycUploadTicket {
  upload_id: number;
  upload_url: string;
  content_type: string;
  expires_at: string;
}

// kycstorage: allowed document types and size.
export const VERIFICATION_FILE_TYPES = ["application/pdf", "image/jpeg", "image/png"];
export const VERIFICATION_MAX_BYTES = 10 * 1024 * 1024;

// Only the ID check is needed for the Verified badge. The others are optional
// and earn points towards a professional's level.
export const VERIFICATION_TYPES = ["id_check", "right_to_work", "dbs_check", "insurance"] as const;
export type VerificationType = (typeof VERIFICATION_TYPES)[number];
export type VerificationStatus = VerificationRequest["status"];

// reports.isAllowedReportType / isAllowedReportStatus
export const REPORT_TYPES = ["user", "job", "booking", "message", "abuse", "no_show", "spam"] as const;
export type ReportType = (typeof REPORT_TYPES)[number];
export type ReportStatus = "open" | "reviewing" | "resolved" | "dismissed";

// reports.CreateReportRequest
export interface CreateReportRequest {
  reported_user_id?: number | null;
  job_id?: number | null;
  booking_id?: number | null;
  report_type: ReportType;
  reason: string;
  details: string;
}

// cleanerreports.CleanerReport (a client reporting a cleaner)
export interface CleanerReport {
  id: number;
  client_id: number;
  cleaner_id: number;
  reason: string;
  details: string;
  status: string;
  created_at: string;
  updated_at: string;
}

// adminmoderation.CleanerReportAdminView
export interface CleanerReportAdminView extends CleanerReport {
  admin_notes: string;
  resolved_by: number | null;
  resolved_at: string | null;
}

// adminmoderation.isAllowedReportStatus
export type ModerationStatus = "open" | "resolved" | "dismissed";

// adminmoderation.BlockedCleanerAdminView / blockedcleaners.BlockedCleaner
export interface BlockedCleaner {
  id: number;
  client_id: number;
  cleaner_id: number;
  reason: string;
  created_at: string;
}

// users.User as returned to admins. suspended_at is a Postgres timestamp
// string without a "T" (e.g. "2026-10-30 12:13:20.04"); use parseApiDate.
export interface AdminUser {
  id: number;
  full_name: string;
  email: string;
  role: UserRole;
  account_status: string;
  suspension_reason?: string;
  suspended_by?: number;
  suspended_at?: string;
  created_at: string;
  updated_at: string;
}

export interface AdminUserList {
  users: AdminUser[];
  total: number;
  limit: number;
  offset: number;
}

export interface AdminUserFilters {
  search?: string;
  role?: string;
  account_status?: string;
  limit?: number;
  offset?: number;
}

export interface AdminJobList {
  jobs: Job[];
  total: number;
  limit: number;
  offset: number;
}

export interface AdminJobFilters {
  search?: string;
  status?: string;
  job_type?: string;
  listing_type?: string;
  client_id?: number;
  limit?: number;
  offset?: number;
}

// reputation.Achievement. Note the backend sends category "reliabilty".
export interface Achievement {
  code: string;
  name: string;
  description: string;
  category: string;
  earned: boolean;
  current: number;
  target: number;
  earned_at: string | null;
}

// reputation.CleanerReputation
export interface CleanerReputation {
  cleaner_id: number;
  average_rating: number;
  total_reviews: number;
  completed_jobs: number;
  repeat_clients: number;
  would_hire_again_count: number;
  recommendation_percentage: number;
  total_bookings: number;
  cleaner_cancellations: number;
  completion_rate: number;
  cancellation_rate: number;
  reliability_score: number;
  eligible_response_messages: number;
  responded_messages: number;
  average_response_minutes: number;
  response_rate: number;
  badge: string;
  achievements: Achievement[] | null;
  current_milestone: number;
  next_milestone: number;
  jobs_until_next_milestone: number;
  milestone_progress: number;
  reliability_status: string;
  created_at: string;
  updated_at: string;
}

// reputation.LeaderboardEntry
export interface LeaderboardEntry {
  rank: number;
  cleaner_id: number;
  full_name: string;
  location: string;
  country: string;
  city: string;
  region: string;
  postcode_area: string;
  is_verified: boolean;
  verification_status: string;
  company_id?: number;
  company_name?: string;
  company_role?: string;
  average_rating: number;
  total_reviews: number;
  completed_jobs: number;
  repeat_clients: number;
  would_hire_again_count: number;
  recommendation_percentage: number;
  total_bookings: number;
  cleaner_cancellations: number;
  completion_rate: number;
  cancellation_rate: number;
  reliability_score: number;
  eligible_response_messages: number;
  responded_messages: number;
  average_response_minutes: number;
  response_rate: number;
  badge: string;
  reliability_status: string;
  created_at: string;
  updated_at: string;
}

export interface LeaderboardResponse {
  items: LeaderboardEntry[] | null;
  total: number;
  limit: number;
  offset: number;
}

export interface LeaderboardFilters {
  search?: string;
  location?: string;
  verified?: boolean;
  sort_by?: string;
  sort_order?: "asc" | "desc";
  limit?: number;
  offset?: number;
}

// adminsubscriptions.AdminSubscriptionPlan
export interface AdminSubscriptionPlan {
  id: number;
  name: string;
  role_type: string;
  price_pence: number;
  billing_interval: string;
  application_limit: number;
  job_post_limit: number;
  cleaner_seat_limit: number;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

// adminsubscriptions.CreatePlanRequest
export interface CreatePlanRequest {
  name: string;
  role_type: string;
  price_pence: number;
  billing_interval: string;
  application_limit: number;
  job_post_limit: number;
  cleaner_seat_limit: number;
}

// adminsubscriptions.UpdatePlanRequest (PUT replaces every field)
export interface UpdatePlanRequest extends CreatePlanRequest {
  stripe_price_id: string;
  is_active: boolean;
}

// adminsubscriptions.AdminUserSubscription
export interface AdminUserSubscription {
  id: number;
  user_id: number;
  user_email: string;
  user_full_name: string;
  plan_id: number | null;
  plan_name: string | null;
  status: string;
  trial_started_at: string;
  trial_ends_at: string | null;
  current_period_start: string | null;
  current_period_end: string | null;
  created_at: string;
  updated_at: string;
}

// recentviews.RecentlyViewedCleaner
export interface RecentlyViewedCleaner {
  id: number;
  client_id: number;
  cleaner_id: number;
  viewed_at: string;
}

// recentviews.ProfileViewAnalytics. "weekly_change_precent" is misspelled
// in the Go JSON tag; keep it until the backend renames it.
export interface ProfileViewAnalytics {
  cleaner_id: number;
  total_views: number;
  unique_viewers: number;
  views_today: number;
  views_this_week: number;
  views_last_week: number;
  weekly_change_precent: number;
  has_weekly_growth: boolean;
}

// clientnotes.ClientCleanerNote (private to the client who wrote it)
export interface ClientCleanerNote {
  id: number;
  client_id: number;
  cleaner_id: number;
  note: string;
  created_at: string;
  updated_at: string;
}

// waitlist.Status / waitlist.Signup / waitlist.Stats
// "cleaner" is anyone who offers a service (cleaner, housekeeper, agent...):
// it maps to the provider account. `service` says what they do or need.
export type WaitlistRole = "client" | "cleaner" | "company";

export interface WaitlistStatus {
  referral_code: string;
  role: WaitlistRole;
  service: string;
  position: number;
  total: number;
  referral_count: number;
  already_joined: boolean;
}

export interface JoinWaitlistRequest {
  email: string;
  full_name: string;
  role: WaitlistRole;
  service: string;
  postcode: string;
  referral_code: string;
  source: string;
  marketing_consent: boolean;
}

export interface WaitlistSignup {
  id: number;
  email: string;
  full_name: string;
  role: WaitlistRole;
  service: string;
  postcode: string;
  referral_code: string;
  referred_by_id: number | null;
  source: string;
  marketing_consent: boolean;
  referral_count: number;
  registered: boolean;
  created_at: string;
}

export interface WaitlistStats {
  total: number;
  clients: number;
  cleaners: number;
  companies: number;
  registered: number;
  marketing_consent: number;
  referred: number;
  joined_last_7_days: number;
  top_areas: { postcode: string; count: number }[];
  top_services: { service: string; count: number }[];
}

export interface WaitlistList {
  signups: WaitlistSignup[];
  total: number;
  limit: number;
  offset: number;
  stats: WaitlistStats;
}

type MessageResponse = { message: string };

function toQuery(params?: object): string {
  const query = new URLSearchParams();
  Object.entries(params ?? {}).forEach(([key, value]) => {
    if (value !== undefined && value !== null && value !== "") query.set(key, String(value));
  });
  const qs = query.toString();
  return qs ? `?${qs}` : "";
}

const jsonBody = (method: string, body: unknown): RequestInit => ({ method, body: JSON.stringify(body) });

// Postgres timestamps sometimes arrive without a "T" ("2026-10-30 12:13:20"),
// which Safari can't parse. Treat those as UTC.
export function parseApiDate(value: string | null | undefined): Date | null {
  if (!value) return null;
  const normalised = /^\d{4}-\d{2}-\d{2} \d/.test(value) ? `${value.replace(" ", "T")}Z` : value;
  const date = new Date(normalised);
  return Number.isNaN(date.getTime()) ? null : date;
}

export const verificationsApi = {
  // Uploads the document to private storage, has the API check it, then sends
  // it for review. The API only accepts documents uploaded this way.
  submit: async (type: VerificationType, file: File): Promise<VerificationRequest> => {
    const ticket = await request<KycUploadTicket>("/verifications/uploads/ticket", jsonBody("POST", { content_type: file.type, size_bytes: file.size }));

    // Straight to storage with the signed URL: no Jobira token on this one.
    const upload = await fetch(ticket.upload_url, { method: "PUT", headers: { "Content-Type": ticket.content_type }, body: file });
    if (!upload.ok) throw new Error("The upload didn't finish. Please try again.");

    await request<{ status: string }>("/verifications/uploads/confirm", jsonBody("POST", { upload_id: ticket.upload_id }));
    return request<VerificationRequest>("/verifications", jsonBody("POST", { verification_type: type, upload_id: ticket.upload_id }));
  },
  listMine: () => requestList<VerificationRequest>("/verifications/me"),
  get: (id: number) => request<VerificationRequest>(`/verifications/${id}`, { method: "GET" }),
};

export const reportsApi = {
  create: (data: CreateReportRequest) => request<ReportItem>("/reports", jsonBody("POST", data)),
  listMine: () => requestList<ReportItem>("/reports/me"),
};

// Client only (403 for other roles).
export const cleanerReportsApi = {
  create: (cleanerId: number, data: { reason: string; details: string }) =>
    request<CleanerReport>(`/cleaner-reports/${cleanerId}`, jsonBody("POST", data)),
  listMine: () => requestList<CleanerReport>("/cleaner-reports/me"),
};

export const blockedCleanersApi = {
  block: (cleanerId: number, reason: string) => request<BlockedCleaner>(`/block-cleaners/${cleanerId}`, jsonBody("POST", { reason })),
  unblock: (cleanerId: number) => request<MessageResponse>(`/block-cleaners/${cleanerId}`, { method: "DELETE" }),
  listMine: () => requestList<BlockedCleaner>("/block-cleaners/me"),
};

// Public (no login needed).
export const reputationApi = {
  get: (cleanerId: number) => request<CleanerReputation>(`/reputation/${cleanerId}`, { method: "GET" }),
  leaderboard: (filters?: LeaderboardFilters) => request<LeaderboardResponse>(`/reputation/leaderboard${toQuery(filters)}`, { method: "GET" }),
};

export const publicProfilesApi = {
  // Signed-in users only. 404 when there is no profile or the account is suspended.
  get: (userId: number) => request<CleanerProfile>(`/profiles/${userId}`, { method: "GET" }),
};

export const recentViewsApi = {
  // Clients only.
  record: (cleanerId: number) => request<MessageResponse>(`/recent-views/cleaners/${cleanerId}`, { method: "POST" }),
  listMine: () => requestList<RecentlyViewedCleaner>("/recent-views/me"),
  // Cleaners only.
  myAnalytics: () => request<ProfileViewAnalytics>("/recent-views/me/analytics", { method: "GET" }),
};

// Clients only. Notes are private to the client who wrote them.
export const clientNotesApi = {
  list: (cleanerId: number) => requestList<ClientCleanerNote>(`/cleaners/${cleanerId}/notes`),
  create: (cleanerId: number, note: string) => request<ClientCleanerNote>(`/cleaners/${cleanerId}/notes`, jsonBody("POST", { note })),
  update: (noteId: number, note: string) => request<MessageResponse>(`/notes/${noteId}`, jsonBody("PUT", { note })),
  remove: (noteId: number) => request<MessageResponse>(`/notes/${noteId}`, { method: "DELETE" }),
};

export const waitlistApi = {
  join: (data: JoinWaitlistRequest) => request<WaitlistStatus>("/waitlist", jsonBody("POST", data)),
  status: (code: string) => request<WaitlistStatus>(`/waitlist/${encodeURIComponent(code)}`, { method: "GET" }),
};

// verifications.DocumentLink
export interface VerificationDocumentLink {
  url: string;
  content_type: string;
  expires_at: string;
}

// adminaccess. Permission names come from adminaccess/policy.go.
export const REVIEW_VERIFICATIONS = "verifications.review";

export interface AdminAccess {
  user_id: number;
  role: string;
  restricted: boolean;
  permissions: Record<string, boolean> | null;
}

export interface RestrictedAdmin {
  user_id: number;
  full_name: string;
  email: string;
  account_status: string;
  enabled: boolean;
  created_by: number;
}

export interface RestrictedAdminAccess {
  user_id: number;
  enabled: boolean;
  permissions: Record<string, boolean> | null;
}

export const adminApi = {
  getDashboardAnalytics: () => request<AdminDashboardStatus>("/admin/analytics/dashboard", { method: "GET" }),

  listUsers: (filters?: AdminUserFilters) => request<AdminUserList>(`/admin/users${toQuery(filters)}`, { method: "GET" }),
  suspendUser: (userId: number, reason: string) => request<AdminUser>(`/admin/users/${userId}/suspend`, jsonBody("POST", { reason })),
  reactivateUser: (userId: number) => request<AdminUser>(`/admin/users/${userId}/reactivate`, { method: "PATCH" }),

  listJobs: (filters?: AdminJobFilters) => request<AdminJobList>(`/admin/jobs${toQuery(filters)}`, { method: "GET" }),

  leaderboard: (filters?: LeaderboardFilters) => request<LeaderboardResponse>(`/admin/reputation/leaderboard${toQuery(filters)}`, { method: "GET" }),

  listVerifications: (status?: "pending") =>
    requestList<VerificationRequest>(status === "pending" ? "/admin/verifications/pending" : "/admin/verifications"),
  reviewVerification: (id: number, status: VerificationStatus, adminNotes: string) =>
    request<VerificationRequest>(`/admin/verifications/${id}`, jsonBody("PATCH", { status, admin_notes: adminNotes })),
  // A link to the uploaded document that works for two minutes. Every request
  // is recorded in the audit log. 503 when document storage isn't set up.
  openVerificationDocument: (id: number) => request<VerificationDocumentLink>(`/admin/verifications/${id}/document`, { method: "GET" }),

  // What the signed-in admin may do. Restricted admins only get the
  // permissions a super admin gave them.
  getMyAccess: () => request<AdminAccess>("/admin/operations/me", { method: "GET" }),

  // Super admins only.
  listTeam: () => requestList<RestrictedAdmin>("/admin/access/accounts"),
  getTeamMember: (userId: number) => request<RestrictedAdminAccess>(`/admin/access/accounts/${userId}`, { method: "GET" }),
  createTeamMember: (data: { full_name: string; email: string; password: string; permissions: string[] }) =>
    request<{ user_id: number; enabled: boolean }>("/admin/access/accounts", jsonBody("POST", data)),
  // Replaces every permission, so send the ones to keep as well.
  updateTeamMember: (userId: number, data: { enabled: boolean; permissions: string[]; reason: string }) =>
    request<{ user_id: number; enabled: boolean }>(`/admin/access/accounts/${userId}`, jsonBody("PUT", data)),

  listReports: (status?: "open") => requestList<ReportItem>(status === "open" ? "/admin/reports/open" : "/admin/reports"),
  reviewReport: (id: number, status: ReportStatus, adminNotes: string) =>
    request<ReportItem>(`/admin/reports/${id}`, jsonBody("PATCH", { status, admin_notes: adminNotes })),

  listCleanerReports: (status?: "open") =>
    requestList<CleanerReportAdminView>(status === "open" ? "/admin/moderation/reports/open" : "/admin/moderation/reports"),
  updateCleanerReport: (id: number, status: ModerationStatus, adminNotes: string) =>
    request<MessageResponse>(`/admin/moderation/reports/${id}`, jsonBody("PATCH", { status, admin_notes: adminNotes })),
  listBlockedCleaners: () => requestList<BlockedCleaner>("/admin/moderation/blocked-cleaners"),

  listPlans: () => requestList<AdminSubscriptionPlan>("/admin/subscriptions/plans"),
  createPlan: (data: CreatePlanRequest) => request<AdminSubscriptionPlan>("/admin/subscriptions/plans", jsonBody("POST", data)),
  updatePlan: (id: number, data: UpdatePlanRequest) => request<MessageResponse>(`/admin/subscriptions/plans/${id}`, jsonBody("PUT", data)),
  disablePlan: (id: number) => request<MessageResponse>(`/admin/subscriptions/plans/${id}`, { method: "DELETE" }),
  listUserSubscriptions: () => requestList<AdminUserSubscription>("/admin/subscriptions/users"),
  updateUserSubscription: (userId: number, data: { plan_id: number; status: string }) =>
    request<MessageResponse>(`/admin/subscriptions/users/${userId}`, jsonBody("PATCH", data)),

  listWaitlist: (filters?: { role?: string; service?: string; search?: string; limit?: number; offset?: number }) =>
    request<WaitlistList>(`/admin/waitlist${toQuery(filters)}`, { method: "GET" }),
  // A person asked to leave the list, or to stop getting news and updates.
  removeFromWaitlist: (id: number) => request<void>(`/admin/waitlist/${id}/remove`, { method: "POST" }),
  stopWaitlistMarketing: (id: number) => request<void>(`/admin/waitlist/${id}/stop-marketing`, { method: "POST" }),
  // Returns CSV, so this uses fetch directly to keep the body as a Blob.
  exportWaitlist: async (): Promise<Blob> => {
    const response = await fetch(`${API_BASE_URL}/admin/waitlist/export`, {
      headers: { Authorization: `Bearer ${getStoredToken() ?? ""}` },
    });
    if (!response.ok) {
      const payload = await response.json().catch(() => null);
      throw new ApiError(payload?.error ?? `Request failed with status ${response.status}`, response.status, payload);
    }
    return response.blob();
  },
};

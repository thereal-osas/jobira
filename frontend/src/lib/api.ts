export type UserRole = "client" | "cleaner" | "admin";

export interface UserPayload {
  id: number;
  full_name: string;
  email: string;
  role: UserRole;
  account_status?: string;
  created_at?: string;
  updated_at?: string;
}

export interface RegisterRequest {
  full_name: string;
  email: string;
  password: string;
  role: "client" | "cleaner";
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
  created_at: string;
  updated_at: string;
}

export interface CreateJobRequest {
  company_id?: number | null;
  title: string;
  description: string;
  location: string;
  job_type: string;
  listing_type?: string;
  budget: number;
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

// bookings.Booking
export interface Booking {
  id: number;
  job_id: number;
  application_id?: number | null;
  client_id: number;
  cleaner_id: number;
  status: string;
  scheduled_at?: string | null;
  scheduled_end_at?: string | null;
  reminder_24h_sent_at?: string;
  reminder_2h_sent_at?: string;
  completed_at?: string | null;
  cancelled_at?: string | null;
  cancellation_reason?: string;
  cancelled_by?: number;
  no_show_status?: string;
  no_show_reported_by?: number;
  no_show_reported_at?: string;
  no_show_reason?: string;
  no_show_response?: string;
  no_show_responded_at?: string;
  no_show_reviewed_by?: number;
  no_show_reviewed_at?: string;
  no_show_review_note?: string;
  created_at: string;
  updated_at: string;
  closed_at?: string | null;
  closure_status?: string;
  closure_comment?: string;
  client_confirmed_completion?: boolean;
  client_would_hire_again?: boolean | null;
  client_rating?: number | null;
  /** Not sent by the backend; remove when the bookings pages are rebuilt. */
  job?: Job;
  /** Not sent by the backend; remove when the bookings pages are rebuilt. */
  client?: UserPayload;
}

export interface CreateBookingRequest {
  job_id: number;
  cleaner_id: number;
  application_id?: number;
  scheduled_at: string;
  scheduled_end_at?: string;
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

export interface CleanerAvailability {
  id: number;
  cleaner_id: number;
  available_date: string;
  start_time: string;
  end_time: string;
  status: string;
  notes?: string;
  created_at?: string;
  updated_at?: string;
}

export interface RecurringAvailability {
  id: number;
  cleaner_id: number;
  weekday: number; // 0 = Sunday, 1 = Monday, etc.
  start_time: string;
  end_time: string;
  status: string;
  created_at?: string;
  updated_at?: string;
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
  message?: string;
  created_at: string;
  updated_at?: string;
  /** Not sent by the backend; remove when the applications page is rebuilt. */
  job?: Job;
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

export interface SavedJobItem {
  id: number;
  job_id: number;
  user_id: number;
  created_at: string;
  /** Not sent by the backend; remove when saved jobs is built (Sprint 3). */
  job?: Job;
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
  status: "open" | "resolved" | "dismissed";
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

  let payload: any = null;
  if (isJson) {
    try {
      payload = await response.json();
    } catch {
      payload = null;
    }
  } else {
    payload = await response.text();
  }

  if (!response.ok) {
    const errorMessage =
      payload && typeof payload === "object" && "error" in payload
        ? String(payload.error)
        : `Request failed with status ${response.status}`;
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
  list: async (params?: SearchJobParams): Promise<Job[]> => {
    const query = new URLSearchParams();
    if (params?.location) query.set("location", params.location);
    if (params?.job_type) query.set("job_type", params.job_type);
    if (params?.listing_type) query.set("listing_type", params.listing_type);
    if (params?.min_budget) query.set("min_budget", String(params.min_budget));

    const qs = query.toString();
    const endpoint = qs ? `/jobs/search?${qs}` : "/jobs";
    return request<Job[]>(endpoint, { method: "GET" });
  },

  getById: async (id: number): Promise<Job> => {
    return request<Job>(`/jobs/${id}`, { method: "GET" });
  },

  create: async (jobData: CreateJobRequest): Promise<Job> => {
    return request<Job>("/jobs", {
      method: "POST",
      body: JSON.stringify({
        title: jobData.title,
        description: jobData.description,
        location: jobData.location,
        job_type: jobData.job_type,
        listing_type: jobData.listing_type || "job",
        budget: Number(jobData.budget),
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

export const availabilityApi = {
  listMine: async (): Promise<CleanerAvailability[]> => {
    return request<CleanerAvailability[]>("/availability/me", { method: "GET" });
  },

  create: async (data: { available_date: string; start_time: string; end_time: string; notes?: string }): Promise<CleanerAvailability> => {
    return request<CleanerAvailability>("/availability", {
      method: "POST",
      body: JSON.stringify(data),
    });
  },

  delete: async (id: number): Promise<{ message: string }> => {
    return request<{ message: string }>(`/availability/${id}`, { method: "DELETE" });
  },

  listRecurring: async (): Promise<RecurringAvailability[]> => {
    return request<RecurringAvailability[]>("/availability/recurring/me", { method: "GET" });
  },

  createRecurring: async (data: { weekday: number; start_time: string; end_time: string }): Promise<RecurringAvailability> => {
    return request<RecurringAvailability>("/availability/recurring", {
      method: "POST",
      body: JSON.stringify(data),
    });
  },

  deleteRecurring: async (id: number): Promise<{ message: string }> => {
    return request<{ message: string }>(`/availability/recurring/${id}`, { method: "DELETE" });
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
  listReceived: async (): Promise<JobInvitation[]> => {
    return request<JobInvitation[]>("/job-invitations/me", { method: "GET" });
  },

  listSent: async (): Promise<JobInvitation[]> => {
    return request<JobInvitation[]>("/job-invitations/sent", { method: "GET" });
  },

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
  listMine: async (): Promise<SavedJobItem[]> => {
    return request<SavedJobItem[]>("/saved-jobs/me", { method: "GET" });
  },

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

  listMine: async (): Promise<Booking[]> => {
    return request<Booking[]>("/bookings/me", { method: "GET" });
  },

  getById: async (id: number): Promise<Booking> => {
    return request<Booking>(`/bookings/${id}`, { method: "GET" });
  },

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

  close: async (id: number, data: CloseBookingRequest): Promise<Booking> => {
    return request<Booking>(`/bookings/${id}/close`, {
      method: "PATCH",
      body: JSON.stringify(data),
    });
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

  markAsRead: async (conversationId: number): Promise<{ success: boolean }> => {
    return request<{ success: boolean }>(`/chat/conversations/${conversationId}/read`, {
      method: "POST",
    });
  },
};

export const notificationsApi = {
  listMine: async (): Promise<NotificationItem[]> => {
    return request<NotificationItem[]>("/notifications", { method: "GET" });
  },

  listUnread: async (): Promise<NotificationItem[]> => {
    return request<NotificationItem[]>("/notifications/unread", { method: "GET" });
  },

  countUnread: async (): Promise<{ count: number }> => {
    return request<{ count: number }>("/notifications/count", { method: "GET" });
  },

  markAsRead: async (id: number): Promise<NotificationItem> => {
    return request<NotificationItem>(`/notifications/${id}/read`, { method: "PATCH" });
  },

  markAllAsRead: async (): Promise<{ success: boolean }> => {
    return request<{ success: boolean }>("/notifications/read-all", { method: "PATCH" });
  },
};

export const adminApi = {
  getDashboardAnalytics: async (): Promise<AdminDashboardStatus> => {
    return request<AdminDashboardStatus>("/admin/analytics/dashboard", { method: "GET" });
  },

  listVerifications: async (status?: string): Promise<VerificationRequest[]> => {
    const endpoint = status === "pending" ? "/admin/verifications/pending" : "/admin/verifications";
    return request<VerificationRequest[]>(endpoint, { method: "GET" });
  },

  reviewVerification: async (id: number, status: string, notes?: string): Promise<VerificationRequest> => {
    return request<VerificationRequest>(`/admin/verifications/${id}`, {
      method: "PATCH",
      body: JSON.stringify({ status, admin_notes: notes }),
    });
  },

  listReports: async (status?: string): Promise<ReportItem[]> => {
    const endpoint = status === "open" ? "/admin/reports/open" : "/admin/reports";
    return request<ReportItem[]>(endpoint, { method: "GET" });
  },

  reviewReport: async (id: number, status: string, notes?: string): Promise<ReportItem> => {
    return request<ReportItem>(`/admin/reports/${id}`, {
      method: "PATCH",
      body: JSON.stringify({ status, admin_notes: notes }),
    });
  },
};

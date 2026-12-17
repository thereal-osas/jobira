import type { PaygJobType, SubscriptionPlan, UserSubscription } from "./api";

export function formatPence(pence: number, currency = "gbp"): string {
  return new Intl.NumberFormat("en-GB", { style: "currency", currency: currency.toUpperCase() }).format(pence / 100);
}

export const planTypeLabels: Record<string, string> = {
  household: "Household",
  solo: "Solo",
  duo: "Duo",
  small_team: "Small Team",
  company: "Cleaning Company",
  recruiter: "Recruiter / Agency",
  business_client: "Property Business",
};

// Who each plan's role_type is aimed at, in display order.
export const planAudiences = [
  { roleType: "client", label: "Households & businesses" },
  { roleType: "cleaner", label: "Professionals & teams" },
  { roleType: "company", label: "Companies" },
  { roleType: "recruiter", label: "Recruiters" },
] as const;

export function planFeatures(plan: SubscriptionPlan): string[] {
  const features: string[] = [];
  if (plan.posting_included) features.push("Job posting included");
  if (plan.application_limit > 0) features.push(plan.application_limit >= 999999 ? "Unlimited applications" : `${plan.application_limit} applications`);
  if (plan.included_permanent_seats > 0) {
    features.push(`${plan.included_permanent_seats} permanent ${plan.included_permanent_seats === 1 ? "seat" : "seats"} included`);
  }
  if (plan.extra_permanent_seat_price_pence > 0) {
    features.push(`Extra seats ${formatPence(plan.extra_permanent_seat_price_pence)} each`);
  }
  if (plan.applicant_management) features.push("Applicant management");
  if (plan.rebooking_enabled) features.push("Rebooking");
  if (plan.my_cleaners_enabled) features.push("My professionals list");
  if (plan.job_pulse_enabled) features.push("Job Pulse");
  if (plan.analytics_enabled) features.push("Analytics");
  if (plan.team_management) features.push("Team management");
  if (plan.shared_team_profile) features.push("Shared team profile");
  if (plan.company_profile) features.push("Company profile");
  if (plan.recruitment_tools) features.push("Recruitment tools");
  if (plan.domestic_only) features.push("For personal and domestic use");
  return features;
}

export type SubscriptionState =
  | { kind: "none" }
  | { kind: "trial"; endsAt: string | null }
  | { kind: "active"; renewsAt: string | null }
  | { kind: "cancelling"; cancelAt: string }
  | { kind: "past_due" }
  | { kind: "cancelled" }
  | { kind: "expired" }
  | { kind: "pending"; status: string };

// Maps the stored status (Jobira's own or Stripe's, after reconciliation)
// to what the UI shows. A cancel_at on a live subscription means it ends
// at that date rather than renewing.
export function subscriptionState(subscription: UserSubscription | null | undefined): SubscriptionState {
  if (!subscription) return { kind: "none" };

  const status = subscription.status;
  const live = status === "active" || status === "trialing" || status === "trial";

  if (live && subscription.cancel_at) return { kind: "cancelling", cancelAt: subscription.cancel_at };
  if (status === "trial" || status === "trialing") return { kind: "trial", endsAt: subscription.trial_ends_at };
  if (status === "active") return { kind: "active", renewsAt: subscription.current_period_end };
  if (status === "past_due" || status === "unpaid") return { kind: "past_due" };
  if (status === "cancelled" || status === "canceled") return { kind: "cancelled" };
  if (status === "expired" || status === "incomplete_expired") return { kind: "expired" };
  return { kind: "pending", status };
}

export const paygJobTypes: { value: PaygJobType; label: string }[] = [
  { value: "domestic", label: "Housekeeping & domestic cleaning" },
  { value: "deep_clean", label: "Deep clean" },
  { value: "end_of_tenancy", label: "End of tenancy" },
  { value: "airbnb", label: "Airbnb turnover" },
  { value: "commercial", label: "Commercial cleaning" },
  { value: "recruitment", label: "Recruitment" },
];

// Jobs store a free-text job_type. Return the matching posting-fee
// category when the label clearly matches one, otherwise null so the
// client picks it.
export function paygJobTypeFor(jobType: string): PaygJobType | null {
  const value = jobType.trim().toLowerCase();
  const direct = paygJobTypes.find((type) => type.value === value || type.label.toLowerCase() === value);
  if (direct) return direct.value;
  if (/tenancy/.test(value)) return "end_of_tenancy";
  if (/airbnb|turnover/.test(value)) return "airbnb";
  if (/commercial|office/.test(value)) return "commercial";
  if (/deep/.test(value)) return "deep_clean";
  if (/recruit/.test(value)) return "recruitment";
  if (/domestic|home|housekeep|regular/.test(value)) return "domestic";
  return null;
}

// Stripe sends subscriptions and job-posting payments back to the same
// success and cancel URLs, so the job being paid for is remembered here.
const pendingPaygKey = "jobira.pendingPaygJob";

export function rememberPendingPaygJob(jobId: number) {
  try {
    sessionStorage.setItem(pendingPaygKey, String(jobId));
  } catch {
    // Storage can be unavailable; the return page then just refetches billing.
  }
}

export function takePendingPaygJob(): number | null {
  try {
    const value = sessionStorage.getItem(pendingPaygKey);
    sessionStorage.removeItem(pendingPaygKey);
    const id = Number(value);
    return Number.isInteger(id) && id > 0 ? id : null;
  } catch {
    return null;
  }
}

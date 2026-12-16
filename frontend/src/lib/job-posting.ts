import type { UserPayload } from "./api";

// Job types the API accepts for a posted job, with the purpose it requires for
// each (commercialpolicy.ValidateJobClassification). Anything else is refused,
// so the posting forms offer only these. Recruitment posts use a different
// purpose and listing type, and have no form yet.
const PERSONAL_TYPES = [
  { value: "domestic", label: "Domestic cleaning", purpose: "personal_cleaning" },
  { value: "deep_clean", label: "Deep clean", purpose: "personal_cleaning" },
  { value: "end_of_tenancy", label: "End of tenancy", purpose: "personal_cleaning" },
] as const;

const BUSINESS_TYPES = [
  { value: "airbnb", label: "Airbnb turnover", purpose: "airbnb_cleaning" },
  { value: "commercial", label: "Commercial cleaning", purpose: "commercial_cleaning" },
] as const;

const POSTABLE_JOB_TYPES = [...PERSONAL_TYPES, ...BUSINESS_TYPES];

export type PostableJobType = (typeof POSTABLE_JOB_TYPES)[number]["value"];

// Airbnb and commercial jobs need a business account, or posting on behalf of
// a company.
export function postableJobTypes(user: UserPayload | null, asCompany = false) {
  const business = asCompany || user?.account_family === "business_client" || user?.account_family === "company";
  return business ? POSTABLE_JOB_TYPES : PERSONAL_TYPES;
}

// A job's purpose can't change after posting, so editing only offers the types
// that share it.
export function jobTypesWithSamePurpose(jobType: string) {
  const purpose = POSTABLE_JOB_TYPES.find((type) => type.value === jobType)?.purpose;
  return POSTABLE_JOB_TYPES.filter((type) => type.purpose === purpose);
}

// The classification fields POST /jobs requires for a cleaning job.
export function jobClassification(jobType: PostableJobType) {
  const purpose = POSTABLE_JOB_TYPES.find((type) => type.value === jobType)!.purpose;
  return { job_type: jobType, job_purpose: purpose, listing_type: "shift" };
}

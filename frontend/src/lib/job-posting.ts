import type { UserPayload } from "./api";

// Job types the API accepts for a posted job, with the purpose it requires for
// each (commercialpolicy.ValidateJobClassification). Anything else is refused,
// so the posting forms offer only these.
const PERSONAL_TYPES = [
  { value: "domestic", label: "Housekeeping & domestic cleaning", purpose: "personal_cleaning" },
  { value: "deep_clean", label: "Deep clean", purpose: "personal_cleaning" },
  { value: "end_of_tenancy", label: "End of tenancy", purpose: "personal_cleaning" },
] as const;

const BUSINESS_TYPES = [
  { value: "airbnb", label: "Airbnb turnover", purpose: "airbnb_cleaning" },
  { value: "commercial", label: "Commercial cleaning", purpose: "commercial_cleaning" },
] as const;

// Hiring staff rather than booking a clean. Cleaning companies and recruiters only.
const RECRUITMENT_TYPES = [{ value: "recruitment", label: "Recruitment", purpose: "recruitment" }] as const;

const CLEANING_TYPES = [...PERSONAL_TYPES, ...BUSINESS_TYPES];
const POSTABLE_JOB_TYPES = [...CLEANING_TYPES, ...RECRUITMENT_TYPES];

export type PostableJobType = (typeof POSTABLE_JOB_TYPES)[number]["value"];

type JobTypeOption = (typeof POSTABLE_JOB_TYPES)[number];

// Airbnb and commercial jobs need a business account, or posting on behalf of
// a company. Recruiters only post vacancies.
export function postableJobTypes(user: UserPayload | null, asCompany = false): readonly JobTypeOption[] {
  if (user?.role === "recruiter") return RECRUITMENT_TYPES;
  if (user?.role === "company") return POSTABLE_JOB_TYPES;
  return asCompany || user?.account_family === "business_client" ? CLEANING_TYPES : PERSONAL_TYPES;
}

// A job's purpose can't change after posting, so editing only offers the types
// that share it.
export function jobTypesWithSamePurpose(jobType: string) {
  const purpose = POSTABLE_JOB_TYPES.find((type) => type.value === jobType)?.purpose;
  return POSTABLE_JOB_TYPES.filter((type) => type.purpose === purpose);
}

// The classification fields POST /jobs requires.
export function jobClassification(jobType: PostableJobType) {
  const purpose = POSTABLE_JOB_TYPES.find((type) => type.value === jobType)!.purpose;
  return { job_type: jobType, job_purpose: purpose, listing_type: purpose === "recruitment" ? "job" : "shift" };
}

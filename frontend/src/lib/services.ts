// The kinds of work Jobira covers. Jobira started with cleaning but is for
// any home and property professional, so screens should offer this list
// rather than cleaning-only wording.
//
// `value` is what the waitlist stores (waitlist.NormaliseService on the
// backend keeps it as is). People can also type their own profession, which
// is stored in their own words.
export const SERVICES = [
  { value: "cleaning", label: "Cleaning", examples: "Homes, offices, Airbnb, end of tenancy" },
  { value: "housekeeping", label: "Housekeeping", examples: "Regular upkeep, live-in or daily" },
  { value: "property_agent", label: "Estate & letting agent", examples: "Lettings, sales, viewings" },
  { value: "property_management", label: "Property management", examples: "Short lets, check-ins, maintenance" },
  { value: "handyman", label: "Handyman & repairs", examples: "Odd jobs, fixing and fitting" },
  { value: "gardening", label: "Gardening", examples: "Lawns, hedges, tidy-ups" },
  { value: "laundry", label: "Laundry & ironing", examples: "Wash, dry, iron, collect" },
  { value: "home_care", label: "Home help & care", examples: "Companionship, errands, support" },
  { value: "childcare", label: "Childcare & nanny", examples: "Nannies, babysitters, au pairs" },
] as const;

export type ServiceValue = (typeof SERVICES)[number]["value"];

export function serviceLabel(value: string): string {
  const known = SERVICES.find((service) => service.value === value);
  if (known) return known.label;
  return value ? value.charAt(0).toUpperCase() + value.slice(1).replace(/_/g, " ") : "";
}

// Job categories for the job forms. Jobs store job_type as free text, so
// these are suggestions; cleaning keeps its finer categories because
// pay-as-you-go posting fees are priced per cleaning category
// (see paygJobTypeFor in lib/billing.ts).
export const JOB_CATEGORIES = [
  { group: "Cleaning", options: ["Housekeeping & domestic cleaning", "Deep clean", "End of tenancy", "Commercial cleaning", "Airbnb turnover"] },
  {
    group: "Other services",
    options: ["Recruitment", "Estate & letting agent", "Property management", "Handyman & repairs", "Gardening", "Laundry & ironing", "Home help & care", "Childcare & nanny"],
  },
] as const;

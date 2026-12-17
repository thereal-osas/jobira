import type { AccountFamily, UserPayload, WorkspaceType } from "./api";

// The choices on the sign-up form. The API turns the family into a role and
// it can't be changed later.
export const HIRING_FAMILIES: { value: AccountFamily; label: string; hint: string }[] = [
  { value: "household", label: "My home", hint: "Book a cleaner or housekeeper" },
  { value: "business_client", label: "A business or rental property", hint: "Offices, Airbnbs, lettings" },
  { value: "recruiter", label: "A recruitment agency", hint: "Advertise cleaning vacancies" },
];

export const WORKING_FAMILIES: { value: AccountFamily; label: string; hint: string }[] = [
  { value: "solo", label: "On my own", hint: "Solo cleaner or housekeeper" },
  { value: "duo", label: "As a pair", hint: "Two people working together" },
  { value: "small_team", label: "As a small team", hint: "A few people sharing jobs" },
  { value: "company", label: "As a cleaning company", hint: "Find work and hire staff" },
];

interface WorkspaceWords {
  /** Navigation and page name. */
  nav: string;
  /** The word for it in a sentence. */
  noun: string;
  nameLabel: string;
  namePlaceholder: string;
  setUpTitle: string;
  setUpDescription: string;
}

// These families work through a shared workspace and need one before they can
// apply (pairs, teams, companies) or post under its name (companies, agencies).
export const WORKSPACE_WORDS: Record<WorkspaceType, WorkspaceWords> = {
  duo: {
    nav: "My pair",
    noun: "pair",
    nameLabel: "Name of your pair",
    namePlaceholder: "e.g. Sarah & Amy Cleaning",
    setUpTitle: "Set up your pair",
    setUpDescription: "Give your pair a name. You need this before you can apply for jobs together.",
  },
  small_team: {
    nav: "My team",
    noun: "team",
    nameLabel: "Team name",
    namePlaceholder: "e.g. Bright Homes Team",
    setUpTitle: "Set up your team",
    setUpDescription: "Give your team a name. You need this before you can apply for jobs together.",
  },
  company: {
    nav: "Company",
    noun: "company",
    nameLabel: "Company name",
    namePlaceholder: "e.g. Bright Homes Ltd",
    setUpTitle: "Set up your company",
    setUpDescription: "Add your company to build your team, post jobs under its name and apply for work.",
  },
  recruiter: {
    nav: "Agency",
    noun: "agency",
    nameLabel: "Agency name",
    namePlaceholder: "e.g. Bright Staffing",
    setUpTitle: "Set up your agency",
    setUpDescription: "Add your agency so your vacancies appear under its name.",
  },
};

export function workspaceTypeFor(family: string | undefined): WorkspaceType | null {
  return family && family in WORKSPACE_WORDS ? (family as WorkspaceType) : null;
}

export function userWorkspaceType(user: UserPayload | null): WorkspaceType | null {
  return workspaceTypeFor(user?.account_family) ?? workspaceTypeFor(user?.role);
}

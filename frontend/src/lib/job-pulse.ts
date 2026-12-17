import { jobsApi, parseApiDate, type Job, type JobPulse, type JobPulseLevel } from "@/lib/api";
import { JOB_CATEGORIES } from "@/lib/services";

// ---------------------------------------------------------------------------
// One job's pulse (GET /job-pulse/jobs/{id})
// ---------------------------------------------------------------------------

export type PulseTone = "quiet" | "active" | "warm" | "hot" | "filled";

export interface PulseView {
  label: string;
  tone: PulseTone;
  message: string;
  filled: boolean;
}

const levelLabels: Record<JobPulseLevel, { label: string; tone: PulseTone }> = {
  quiet: { label: "Quiet", tone: "quiet" },
  active: { label: "Active", tone: "active" },
  heating_up: { label: "Heating up", tone: "warm" },
  high_competition: { label: "High interest", tone: "hot" },
};

export const pulseToneClasses: Record<PulseTone, string> = {
  quiet: "bg-secondary text-muted-foreground",
  active: "bg-accent/10 text-accent",
  warm: "bg-warning/15 text-warning",
  hot: "bg-destructive/10 text-destructive",
  filled: "bg-soft-green text-secondary-foreground",
};

function plural(count: number, one: string, many: string) {
  return `${count} ${count === 1 ? one : many}`;
}

// The backend reports a filled job as "high_competition" with a score of 100
// and writes cleaning-only messages, so the label and wording are worked out
// here from the raw counts instead.
export function describePulse(pulse: JobPulse): PulseView {
  if (pulse.is_filled || pulse.has_booking) {
    return {
      label: "Filled",
      tone: "filled",
      message: pulse.has_booking ? "A professional has been booked for this job." : "This job is no longer taking applications.",
      filled: true,
    };
  }

  const { label, tone } = levelLabels[pulse.pulse_level] ?? { label: pulse.pulse_level, tone: "quiet" as const };
  const total = pulse.application_count;
  const recent = pulse.recent_application_count;

  let message: string;
  if (total === 0) {
    message = "No applications yet. Be one of the first to apply.";
  } else if (pulse.pulse_level === "high_competition") {
    message = recent > 0 ? `High interest: ${plural(total, "application", "applications")}, ${recent} in the last 24 hours.` : `High interest: ${plural(total, "application", "applications")} so far.`;
  } else if (pulse.pulse_level === "heating_up" && recent > 0) {
    message = `Heating up: ${plural(recent, "application", "applications")} in the last 24 hours.`;
  } else {
    message = `${plural(total, "application", "applications")} so far.`;
  }

  return { label, tone, message, filled: false };
}

export function describeJobAge(hours: number): string {
  if (hours < 1) return "Posted within the hour";
  if (hours < 24) return `Posted ${plural(hours, "hour", "hours")} ago`;
  const days = Math.floor(hours / 24);
  return `Posted ${plural(days, "day", "days")} ago`;
}

// ---------------------------------------------------------------------------
// Market pulse: built from the public list of open jobs (GET /jobs). There is
// no aggregate endpoint, so the page pages through open jobs and counts them.
// Only open jobs are listed, so closed or filled jobs don't appear in trends.
// ---------------------------------------------------------------------------

const PAGE_SIZE = 100;
const MAX_PAGES = 10;

export async function fetchOpenJobs(): Promise<{ jobs: Job[]; capped: boolean }> {
  const jobs: Job[] = [];
  for (let page = 0; page < MAX_PAGES; page++) {
    const batch = await jobsApi.list(undefined, { limit: PAGE_SIZE, offset: page * PAGE_SIZE });
    jobs.push(...batch);
    if (batch.length < PAGE_SIZE) return { jobs, capped: false };
  }
  return { jobs, capped: true };
}

const knownCategories: string[] = JOB_CATEGORIES.flatMap((group) => [...group.options]);

const categoryPatterns: [RegExp, string][] = [
  [/tenancy/, "End of tenancy"],
  [/airbnb|turnover|short[- ]?let/, "Airbnb turnover"],
  [/deep/, "Deep clean"],
  [/commercial|office/, "Commercial cleaning"],
  [/recruit/, "Recruitment"],
  [/housekeep/, "Housekeeping & domestic cleaning"],
  [/letting|estate|agent/, "Estate & letting agent"],
  [/property/, "Property management"],
  [/handy|repair/, "Handyman & repairs"],
  [/garden/, "Gardening"],
  [/laundry|ironing/, "Laundry & ironing"],
  [/care|companion/, "Home help & care"],
  [/child|nanny|babysit/, "Childcare & nanny"],
  [/domestic|home|regular|clean/, "Housekeeping & domestic cleaning"],
];

// Jobs store job_type as free text; group the common spellings together.
export function jobCategory(jobType: string): string {
  const value = jobType.trim();
  if (!value) return "Other";
  const exact = knownCategories.find((category) => category.toLowerCase() === value.toLowerCase());
  if (exact) return exact;
  const lower = value.toLowerCase();
  const match = categoryPatterns.find(([pattern]) => pattern.test(lower));
  return match ? match[1] : value.charAt(0).toUpperCase() + value.slice(1);
}

const fullPostcode = /\b([A-Z]{1,2}\d[A-Z\d]?)\s*\d[A-Z]{2}\b/i;
const outwardOnly = /\b([A-Z]{1,2}\d[A-Z\d]?)\s*$/i;

// The postcode area (e.g. "M1") when the location has one, otherwise the last
// part of the address, which is usually the town.
export function jobArea(location: string): string | null {
  const value = location.trim();
  if (!value) return null;
  const postcode = value.match(fullPostcode) ?? value.match(outwardOnly);
  if (postcode) return postcode[1].toUpperCase();
  const last = value.split(",").map((part) => part.trim()).filter(Boolean).pop();
  return last ? last.charAt(0).toUpperCase() + last.slice(1) : null;
}

export interface CategoryActivity {
  name: string;
  count: number;
  thisWeek: number;
  lastWeek: number;
}

export interface MarketPulse {
  total: number;
  newLast24h: number;
  categories: CategoryActivity[];
  areas: { name: string; count: number }[];
  recent: Job[];
  // The busiest category this week compared with last week. Null when
  // nothing was posted this week. changePercent is only given once last
  // week had a few jobs, so 1 -> 3 doesn't read as "up 200%".
  rising: (CategoryActivity & { changePercent: number | null }) | null;
}

const HOUR = 60 * 60 * 1000;
const DAY = 24 * HOUR;

export function summariseMarket(jobs: Job[], now = new Date()): MarketPulse {
  const nowMs = now.getTime();
  const categories = new Map<string, CategoryActivity>();
  const areas = new Map<string, number>();
  let newLast24h = 0;

  for (const job of jobs) {
    const created = parseApiDate(job.created_at)?.getTime() ?? 0;
    const age = nowMs - created;
    if (age <= DAY) newLast24h++;

    const name = jobCategory(job.job_type);
    const entry = categories.get(name) ?? { name, count: 0, thisWeek: 0, lastWeek: 0 };
    entry.count++;
    if (age <= 7 * DAY) entry.thisWeek++;
    else if (age <= 14 * DAY) entry.lastWeek++;
    categories.set(name, entry);

    const area = jobArea(job.location);
    if (area) areas.set(area, (areas.get(area) ?? 0) + 1);
  }

  const sortedCategories = [...categories.values()].sort((a, b) => b.count - a.count || a.name.localeCompare(b.name));
  const busiest = [...categories.values()].filter((c) => c.thisWeek > 0).sort((a, b) => b.thisWeek - a.thisWeek || b.count - a.count)[0];

  return {
    total: jobs.length,
    newLast24h,
    categories: sortedCategories,
    areas: [...areas.entries()].map(([name, count]) => ({ name, count })).sort((a, b) => b.count - a.count || a.name.localeCompare(b.name)),
    recent: [...jobs].sort((a, b) => (parseApiDate(b.created_at)?.getTime() ?? 0) - (parseApiDate(a.created_at)?.getTime() ?? 0)).slice(0, 6),
    rising: busiest
      ? { ...busiest, changePercent: busiest.lastWeek >= 3 ? Math.round(((busiest.thisWeek - busiest.lastWeek) / busiest.lastWeek) * 100) : null }
      : null,
  };
}

export interface TrendSeries {
  name: string;
  points: number[];
  posted: number;
}

export const TREND_WINDOW_DAYS = 7;

// For each of the last `days` days, how many open jobs were posted in the
// TREND_WINDOW_DAYS up to and including that day, for the busiest categories
// (everything else is "Other"). A rolling count reads as a trend; per-day
// counts are mostly 0s and 1s and just look like spikes.
export function dailyTrend(jobs: Job[], days: number, topCategories: string[], now = new Date()): { labels: Date[]; series: TrendSeries[] } {
  const span = days + TREND_WINDOW_DAYS - 1;
  const start = new Date(now);
  start.setHours(0, 0, 0, 0);
  start.setDate(start.getDate() - (span - 1));

  const names = [...topCategories, "Other"];
  const perDay = new Map(names.map((name) => [name, new Array<number>(span).fill(0)]));

  for (const job of jobs) {
    const created = parseApiDate(job.created_at);
    if (!created) continue;
    const day = new Date(created);
    day.setHours(0, 0, 0, 0);
    const index = Math.round((day.getTime() - start.getTime()) / DAY);
    if (index < 0 || index >= span) continue;
    const category = jobCategory(job.job_type);
    perDay.get(topCategories.includes(category) ? category : "Other")![index]++;
  }

  const labels = Array.from({ length: days }, (_, index) => {
    const date = new Date(start);
    date.setDate(start.getDate() + TREND_WINDOW_DAYS - 1 + index);
    return date;
  });

  const series = names.map((name) => {
    const counts = perDay.get(name)!;
    const points = labels.map((_, index) => counts.slice(index, index + TREND_WINDOW_DAYS).reduce((sum, value) => sum + value, 0));
    // How many were posted inside the period shown, for the legend.
    const posted = counts.slice(TREND_WINDOW_DAYS - 1).reduce((sum, value) => sum + value, 0);
    return { name, points, posted };
  });

  return { labels, series: series.filter((s) => s.points.some((value) => value > 0)) };
}

export function timeAgo(value: string, now = new Date()): string {
  const date = parseApiDate(value);
  if (!date) return "";
  const minutes = Math.max(0, Math.round((now.getTime() - date.getTime()) / 60000));
  if (minutes < 1) return "just now";
  if (minutes < 60) return `${minutes} min${minutes === 1 ? "" : "s"} ago`;
  const hours = Math.round(minutes / 60);
  if (hours < 24) return `${hours} hour${hours === 1 ? "" : "s"} ago`;
  const days = Math.round(hours / 24);
  return `${days} day${days === 1 ? "" : "s"} ago`;
}

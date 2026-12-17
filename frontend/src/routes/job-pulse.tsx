import { useId, useMemo, useState, type ReactNode } from "react";
import { createFileRoute, Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { ArrowRight, ArrowUpRight, BarChart3, Bell, FileText, MapPin, Sparkles, Target, TrendingUp } from "lucide-react";
import type { LucideIcon } from "lucide-react";
import { PublicShell } from "@/components/jobira/shell";
import { selectClassName } from "@/components/jobira/dialog";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { Button } from "@/components/ui/button";
import { matchScoreApi, type Job } from "@/lib/api";
import { useAuth } from "@/lib/auth-context";
import { portalPathForRole } from "@/lib/route-guards";
import { dailyTrend, fetchOpenJobs, jobArea, jobCategory, summariseMarket, timeAgo, type MarketPulse } from "@/lib/job-pulse";
import { DonutChart } from "@/components/jobira/charts";
import { cn } from "@/lib/utils";

export const Route = createFileRoute("/job-pulse")({
  head: () => ({
    meta: [
      { title: "Job Pulse | Jobira" },
      { name: "description", content: "See where opportunity is moving: open jobs on Jobira by area and type of work, updated live." },
      { property: "og:title", content: "Job Pulse | Jobira" },
      { property: "og:description", content: "Live insight into job activity on Jobira, so you can stay ahead and make the right moves." },
      { property: "og:type", content: "website" },
    ],
  }),
  component: JobPulsePage,
});

// Series colours, in order of how busy the category is. "Other" is always last.
const seriesColours = ["var(--brand-leaf)", "var(--brand-blue)", "var(--violet)", "var(--warning)"];
const otherColour = "var(--muted-foreground)";

const features: [LucideIcon, string, string][] = [
  [BarChart3, "Live activity", "See new opportunities as they're posted."],
  [MapPin, "Local demand", "Understand which areas and types of work are busiest."],
  [Target, "Relevant opportunities", "Spot the demand that matches what you do."],
  [Bell, "Smarter alerts", "Be the first to know when new work comes up."],
];

function JobPulsePage() {
  const market = useQuery({
    queryKey: ["job-pulse", "market"],
    queryFn: fetchOpenJobs,
    staleTime: 60_000,
    refetchInterval: 5 * 60_000,
  });

  const jobs = useMemo(() => market.data?.jobs ?? [], [market.data]);
  const summary = useMemo(() => summariseMarket(jobs), [jobs]);
  const topCategories = summary.categories.slice(0, seriesColours.length).map((category) => category.name);
  const colourOf = (category: string) => {
    const index = topCategories.indexOf(category);
    return index >= 0 ? seriesColours[index] : otherColour;
  };

  return (
    <PublicShell>
      <section className="relative overflow-hidden border-b border-border bg-secondary/60">
        <LeafArcs />
        <div className="page-wrap relative grid gap-10 py-14 lg:grid-cols-[minmax(0,0.85fr)_minmax(0,1.15fr)] lg:items-center lg:py-20">
          <div className="reveal">
            <p className="section-kicker">Job Pulse</p>
            <h1 className="mt-5 font-display text-4xl font-medium leading-[1.06] sm:text-5xl lg:text-6xl">
              See where opportunity
              <br />
              is <em className="font-normal text-brand-leaf">moving.</em>
            </h1>
            <p className="mt-5 max-w-lg text-base leading-7 text-muted-foreground sm:text-lg">Live insight into job activity on Jobira, so you can stay ahead and make the right moves.</p>
            <ul className="mt-8 space-y-5">
              {features.map(([Icon, title, copy]) => (
                <li key={title} className="flex items-start gap-4">
                  <span className="flex h-11 w-11 shrink-0 items-center justify-center rounded-full bg-soft-green text-brand-leaf">
                    <Icon className="h-5 w-5" aria-hidden="true" />
                  </span>
                  <span>
                    <span className="block font-display font-semibold">{title}</span>
                    <span className="block text-sm text-muted-foreground">{copy}</span>
                  </span>
                </li>
              ))}
            </ul>
          </div>

          <div className="reveal min-w-0">
            {market.isLoading ? (
              <StatePanel kind="loading" title="Reading the pulse…" />
            ) : market.isError ? (
              <ErrorState error={market.error} onRetry={() => void market.refetch()} />
            ) : summary.total === 0 ? (
              <StatePanel kind="empty" title="No open jobs yet" message="As soon as jobs are posted you'll see where the demand is." />
            ) : (
              <LiveCard summary={summary} updatedAt={market.dataUpdatedAt} />
            )}
          </div>
        </div>
      </section>

      {summary.total > 0 && (
        <section className="py-10">
          <div className="page-wrap space-y-4">
            <MatchedToYou />
            <div className="grid gap-4 lg:grid-cols-[minmax(0,1.6fr)_minmax(0,1fr)]">
              <TrendCard jobs={jobs} topCategories={topCategories} colourOf={colourOf} />
              <TopAreas areas={summary.areas} />
            </div>
            <div className="grid gap-4 lg:grid-cols-[minmax(0,1.6fr)_minmax(0,1fr)] lg:items-start">
              <RecentJobs jobs={summary.recent} />
              <AlertsCard />
            </div>
            <p className="text-xs text-muted-foreground">
              Job Pulse counts open jobs on Jobira by the day they were posted. Closed and filled jobs aren't included.
              {market.data?.capped && ` Based on the ${jobs.length} most recent open jobs.`}
            </p>
          </div>
        </section>
      )}

      <section className="border-y border-border bg-secondary py-10">
        <div className="page-wrap flex flex-col justify-between gap-4 md:flex-row md:items-center">
          <p className="flex items-center gap-3 font-display text-lg">
            <Sparkles className="h-5 w-5 text-brand-leaf" aria-hidden="true" />
            Real-time insight. Real opportunities. Real people.
          </p>
          <Button asChild>
            <Link to="/jobs">
              Browse open jobs <ArrowRight />
            </Link>
          </Button>
        </div>
      </section>
    </PublicShell>
  );
}

function LeafArcs() {
  return (
    <svg aria-hidden="true" viewBox="0 0 1440 600" preserveAspectRatio="xMidYMid slice" className="pointer-events-none absolute inset-0 h-full w-full">
      <defs>
        <linearGradient id="pulse-arc" x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" stopColor="var(--brand-leaf)" />
          <stop offset="1" stopColor="var(--brand-blue)" stopOpacity="0.35" />
        </linearGradient>
      </defs>
      <path d="M1440 0 L1440 170 Q1300 40 1040 0 Z" fill="url(#pulse-arc)" opacity="0.18" />
      <path d="M0 600 L0 450 Q90 540 240 600 Z" fill="url(#pulse-arc)" opacity="0.18" />
    </svg>
  );
}

function SectionTitle({ icon: Icon, children, action }: { icon: LucideIcon; children: string; action?: ReactNode }) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-3">
      <h2 className="flex items-center gap-2 text-[0.7rem] font-extrabold uppercase tracking-[0.17em]">
        <Icon className="h-4 w-4 text-brand-blue" aria-hidden="true" />
        {children}
      </h2>
      {action}
    </div>
  );
}

function LiveCard({ summary, updatedAt }: { summary: MarketPulse; updatedAt: number }) {
  const topArea = summary.areas[0];
  const rising = summary.rising;

  return (
    <div className="dashboard-card p-5 shadow-sm sm:p-6">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="flex items-center gap-2 text-[0.7rem] font-extrabold uppercase tracking-[0.17em]">
          <span className="relative flex h-2.5 w-2.5" aria-hidden="true">
            <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-brand-leaf opacity-60" />
            <span className="relative inline-flex h-2.5 w-2.5 rounded-full bg-brand-leaf" />
          </span>
          Job Pulse · <span className="text-brand-leaf">Live</span>
        </p>
        {updatedAt > 0 && <p className="text-xs text-muted-foreground">Updated {timeAgo(new Date(updatedAt).toISOString())}</p>}
      </div>

      <div className="mt-5 grid gap-4 sm:grid-cols-[1.1fr_1fr_1fr]">
        <div>
          <p className="font-display text-6xl font-semibold leading-none tracking-tight">{summary.total}</p>
          <p className="mt-2 font-display text-lg font-semibold text-brand-blue">open {summary.total === 1 ? "opportunity" : "opportunities"}</p>
          <p className="text-sm text-muted-foreground">{summary.newLast24h > 0 ? `+${summary.newLast24h} new in the last 24 hours` : "None new in the last 24 hours"}</p>
        </div>

        {rising ? (
          <div className="rounded-lg bg-soft-green/60 p-4">
            <TrendingUp className="h-5 w-5 text-brand-leaf" aria-hidden="true" />
            <p className="mt-2 font-display font-semibold leading-snug">
              {rising.name}
              {rising.changePercent !== null && rising.changePercent > 0 ? ` is up ${rising.changePercent}%` : " is busiest this week"}
            </p>
            <p className="mt-1 text-xs text-muted-foreground">
              {rising.thisWeek} posted in the last 7 days{rising.lastWeek > 0 ? `, ${rising.lastWeek} the week before` : ""}.
            </p>
          </div>
        ) : (
          <div className="rounded-lg bg-secondary p-4 text-sm text-muted-foreground">Nothing posted in the last 7 days.</div>
        )}

        {topArea && (
          <div className="flex flex-col rounded-lg bg-accent/5 p-4">
            <MapPin className="h-5 w-5 text-brand-blue" aria-hidden="true" />
            <p className="mt-2 font-display font-semibold">{topArea.name}</p>
            <p className="text-xs text-muted-foreground">Busiest area · {topArea.count} open</p>
            <Link to="/jobs" className="mt-auto inline-flex items-center gap-1 pt-3 text-sm font-semibold text-brand-blue underline-offset-2 hover:underline">
              View opportunities <ArrowRight className="h-4 w-4" aria-hidden="true" />
            </Link>
          </div>
        )}
      </div>
    </div>
  );
}

// For signed-in professionals: how many open jobs fit their profile.
function MatchedToYou() {
  const { user } = useAuth();
  const isPro = user?.role === "cleaner";
  const matches = useQuery({ queryKey: ["match-score", "mine"], queryFn: () => matchScoreApi.getMyJobMatches(), enabled: isPro, retry: false });

  if (!isPro || !matches.data) return null;
  const count = matches.data.total_matches;

  return (
    <div className="flex flex-col justify-between gap-3 rounded-lg border border-primary/40 bg-soft-green/40 p-4 sm:flex-row sm:items-center">
      <p className="flex items-center gap-3 text-sm">
        <Target className="h-5 w-5 shrink-0 text-brand-leaf" aria-hidden="true" />
        <span>
          <strong className="font-display text-base">{count}</strong> open {count === 1 ? "job matches" : "jobs match"} your profile, services and travel radius.
        </span>
      </p>
      <Button asChild size="sm" variant="outline">
        <Link to="/cleaner/matches">
          See your matches <ArrowRight />
        </Link>
      </Button>
    </div>
  );
}

function TrendCard({ jobs, topCategories, colourOf }: { jobs: Job[]; topCategories: string[]; colourOf: (category: string) => string }) {
  const rangeId = useId();
  const [days, setDays] = useState(30);
  const trend = useMemo(() => dailyTrend(jobs, days, topCategories), [jobs, days, topCategories]);
  // How many were posted in the period, per type of work (busiest four, then "Other").
  const slices = trend.series.filter((s) => s.posted > 0).map((s) => ({ name: s.name, value: s.posted, colour: colourOf(s.name) }));
  const total = slices.reduce((sum, s) => sum + s.value, 0);

  return (
    <section className="dashboard-card min-w-0 p-5" aria-labelledby={`${rangeId}-title`}>
      <SectionTitle
        icon={BarChart3}
        action={
          <>
            <label htmlFor={rangeId} className="sr-only">
              Period
            </label>
            <select id={rangeId} className={cn(selectClassName, "h-9 w-auto")} value={days} onChange={(e) => setDays(Number(e.target.value))}>
              <option value={7}>Last 7 days</option>
              <option value={14}>Last 14 days</option>
              <option value={30}>Last 30 days</option>
            </select>
          </>
        }
      >
        Opportunity trends
      </SectionTitle>
      <p id={`${rangeId}-title`} className="mt-1 text-xs text-muted-foreground">
        Open jobs posted in the last {days} days, by type of work.
      </p>
      {slices.length === 0 ? (
        <p className="mt-6 text-sm text-muted-foreground">No open jobs were posted in this period.</p>
      ) : (
        <div className="mt-5">
          <DonutChart
            items={slices}
            centreLabel={total === 1 ? "job" : "jobs"}
            ariaLabel={`Open jobs posted in the last ${days} days by type of work: ${slices.map((s) => `${s.name} ${s.value}`).join(", ")}.`}
          />
        </div>
      )}
    </section>
  );
}

function TopAreas({ areas }: { areas: { name: string; count: number }[] }) {
  const [showAll, setShowAll] = useState(false);
  const visible = showAll ? areas.slice(0, 15) : areas.slice(0, 5);
  const max = areas[0]?.count ?? 1;

  return (
    <section className="dashboard-card p-5">
      <SectionTitle icon={MapPin}>Top locations</SectionTitle>
      {areas.length === 0 ? (
        <p className="mt-4 text-sm text-muted-foreground">Jobs don't include a postcode yet, so we can't group them by area.</p>
      ) : (
        <>
          <ol className="mt-3 divide-y divide-border">
            {visible.map((area, index) => (
              <li key={area.name} className="py-2.5">
                <div className="flex items-center gap-3 text-sm">
                  <span className="w-4 text-muted-foreground">{index + 1}</span>
                  <span className="flex-1 font-semibold">{area.name}</span>
                  <span className="font-display font-semibold">{area.count}</span>
                </div>
                <div className="ml-7 mt-1.5 h-1 overflow-hidden rounded-full bg-muted" aria-hidden="true">
                  <div className="h-full rounded-full bg-brand-leaf" style={{ width: `${(area.count / max) * 100}%` }} />
                </div>
              </li>
            ))}
          </ol>
          {areas.length > 5 && (
            <button type="button" onClick={() => setShowAll(!showAll)} className="mt-2 inline-flex items-center gap-1 text-sm font-semibold text-brand-blue underline-offset-2 hover:underline">
              {showAll ? "Show fewer" : "View more locations"} <ArrowRight className={cn("h-4 w-4 transition-transform", showAll && "-rotate-90")} aria-hidden="true" />
            </button>
          )}
        </>
      )}
    </section>
  );
}

function RecentJobs({ jobs }: { jobs: Job[] }) {
  return (
    <section className="dashboard-card p-5">
      <SectionTitle
        icon={FileText}
        action={
          <Link to="/jobs" className="inline-flex items-center gap-1 text-xs font-semibold text-brand-blue underline-offset-2 hover:underline">
            All jobs <ArrowUpRight className="h-3.5 w-3.5" aria-hidden="true" />
          </Link>
        }
      >
        Recent opportunities
      </SectionTitle>
      <ul className="mt-3 divide-y divide-border">
        {jobs.map((job) => {
          const category = jobCategory(job.job_type);
          const area = jobArea(job.location);
          return (
            <li key={job.id} className="flex items-center gap-3 py-2.5 text-sm">
              <span className="h-2.5 w-2.5 shrink-0 rounded-full bg-brand-blue" aria-hidden="true" />
              <span className="min-w-0 flex-1">
                <span className="block truncate font-semibold">{job.title}</span>
                <span className="block truncate text-xs text-muted-foreground">
                  {category}
                  {area && ` · ${area}`}
                </span>
              </span>
              <span className="shrink-0 text-xs text-muted-foreground">{timeAgo(job.created_at)}</span>
            </li>
          );
        })}
      </ul>
    </section>
  );
}

function AlertsCard() {
  const { user } = useAuth();
  const hiring = user != null && portalPathForRole(user.role) === "/client";

  const content =
    user?.role === "cleaner"
      ? { copy: "Get notified when new jobs match the work you do and where you want it.", action: "Turn on alerts", to: "/cleaner/alerts" as const }
      : hiring
        ? { copy: "Demand is moving fast. Post your job and let local professionals come to you.", action: "Post a job", to: "/client/post-job" as const }
        : { copy: "Create a free account to get notified when new opportunities match what you do.", action: "Get started", to: "/register" as const };

  return (
    <section className="dashboard-card flex flex-col p-5">
      <SectionTitle icon={Bell}>{hiring ? "Hiring?" : "Set alerts"}</SectionTitle>
      <p className="mb-4 mt-3 text-sm text-muted-foreground">{content.copy}</p>
      <Button asChild variant="outline" className="mt-auto self-start">
        <Link to={content.to}>
          {content.action} <ArrowRight />
        </Link>
      </Button>
    </section>
  );
}

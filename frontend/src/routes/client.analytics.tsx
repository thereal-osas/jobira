import { useId, useMemo, useState } from "react";
import { createFileRoute, Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { BriefcaseBusiness, CalendarCheck, CheckCircle2, Clock, FileText, RefreshCw, Star, Users } from "lucide-react";
import { applicationsApi, bookingsApi, jobsApi, parseApiDate, reviewsApi, type Application, type Job } from "@/lib/api";
import { selectClassName } from "@/components/jobira/dialog";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { BarChart, BarList, ChartLegend, DonutChart } from "@/components/jobira/charts";
import { InsightCard, LeafBanner, PortalHero, StatGrid, StatTile } from "@/components/jobira/insights";
import { Button } from "@/components/ui/button";
import { changeNote, chartColours, countBy, countByMonth, lastMonths, percent, topWithOther } from "@/lib/insights";
import { jobCategory, timeAgo } from "@/lib/job-pulse";
import { cn } from "@/lib/utils";

export const Route = createFileRoute("/client/analytics")({
  head: () => ({ meta: [{ title: "Your Insights | Jobira" }, { name: "description", content: "How your jobs are performing, so you can make smarter hiring decisions." }] }),
  component: ClientAnalyticsPage,
});

// Applications are listed per job, so only the most recent jobs are read.
const MAX_JOBS_FOR_APPLICATIONS = 20;

function ClientAnalyticsPage() {
  const periodId = useId();
  const [months, setMonths] = useState(6);

  const jobs = useQuery({ queryKey: ["jobs", "mine"], queryFn: jobsApi.listMine });
  const bookings = useQuery({ queryKey: ["bookings", "mine"], queryFn: bookingsApi.listMine });
  const reviews = useQuery({ queryKey: ["reviews", "mine"], queryFn: reviewsApi.listMine, retry: false });
  const recentJobs = useMemo(
    () => [...(jobs.data ?? [])].sort((a, b) => (parseApiDate(b.created_at)?.getTime() ?? 0) - (parseApiDate(a.created_at)?.getTime() ?? 0)).slice(0, MAX_JOBS_FOR_APPLICATIONS),
    [jobs.data],
  );
  const applications = useQuery({
    queryKey: ["applications", "for-my-jobs", recentJobs.map((j) => j.id)],
    queryFn: async () => {
      const lists = await Promise.all(recentJobs.map((job) => applicationsApi.listForJob(job.id).catch(() => [] as Application[])));
      return lists.flatMap((list, index) => (list ?? []).map((application) => ({ ...application, jobId: recentJobs[index].id })));
    },
    enabled: recentJobs.length > 0,
    // One request per job, so keep the result for a while.
    staleTime: 5 * 60_000,
  });

  const buckets = useMemo(() => lastMonths(months), [months]);
  const previousBuckets = useMemo(() => lastMonths(months * 2).slice(0, months), [months]);

  if (jobs.isLoading || bookings.isLoading) return <StatePanel kind="loading" title="Adding up your numbers…" />;
  if (jobs.isError) return <ErrorState error={jobs.error} onRetry={() => void jobs.refetch()} />;
  if (bookings.isError) return <ErrorState error={bookings.error} onRetry={() => void bookings.refetch()} />;

  const allJobs = jobs.data ?? [];
  const apps = applications.data ?? [];
  const completed = (bookings.data ?? []).filter((b) => b.status === "completed" || b.status === "closed");
  const sum = (values: number[]) => values.reduce((a, b) => a + b, 0);

  const jobsByMonth = countByMonth(allJobs.map((j) => j.created_at), buckets);
  const appsByMonth = countByMonth(apps.map((a) => a.created_at), buckets);
  const doneByMonth = countByMonth(completed.map((b) => b.completed_at ?? b.updated_at), buckets);
  const before = {
    jobs: sum(countByMonth(allJobs.map((j) => j.created_at), previousBuckets)),
    apps: sum(countByMonth(apps.map((a) => a.created_at), previousBuckets)),
    done: sum(countByMonth(completed.map((b) => b.completed_at ?? b.updated_at), previousBuckets)),
  };
  const period = `previous ${months} months`;
  const myReviews = reviews.data ?? [];
  const averageGiven = myReviews.length ? myReviews.reduce((s, r) => s + r.rating, 0) / myReviews.length : 0;

  const jobTypes = topWithOther(countBy(allJobs, (j) => jobCategory(j.job_type)), 4);
  const appsByType = topWithOther(
    countBy(apps, (a) => {
      const job = allJobs.find((j) => j.id === a.jobId);
      return job ? jobCategory(job.job_type) : null;
    }),
    4,
  );

  // Rehire rate: of the professionals you've finished a booking with, how many you booked again.
  const perCleaner = countBy(completed, (b) => String(b.cleaner_id));
  const rehired = perCleaner.filter((c) => c.value > 1).length;

  return (
    <>
      <PortalHero
        kicker="Client analytics"
        title="Your insights"
        copy="See how your jobs are performing and make smarter hiring decisions."
        aside={
          <div className="rounded-lg border border-border bg-card/90 p-3 backdrop-blur">
            <label htmlFor={periodId} className="text-xs font-semibold text-muted-foreground">
              Period
            </label>
            <select id={periodId} className={cn(selectClassName, "mt-1 h-9")} value={months} onChange={(e) => setMonths(Number(e.target.value))}>
              <option value={3}>Last 3 months</option>
              <option value={6}>Last 6 months</option>
              <option value={12}>Last 12 months</option>
            </select>
          </div>
        }
        quote="Great people create brighter spaces."
      />
      <div className="mb-4 md:hidden">
        <label htmlFor={`${periodId}-m`} className="text-xs font-semibold text-muted-foreground">
          Period
        </label>
        <select id={`${periodId}-m`} className={cn(selectClassName, "mt-1 h-9")} value={months} onChange={(e) => setMonths(Number(e.target.value))}>
          <option value={3}>Last 3 months</option>
          <option value={6}>Last 6 months</option>
          <option value={12}>Last 12 months</option>
        </select>
      </div>

      <StatGrid>
        <StatTile icon={FileText} value={sum(jobsByMonth)} label="Jobs posted" note={changeNote(sum(jobsByMonth), before.jobs, period) ?? `In the last ${months} months`} tone="blue" />
        <StatTile icon={Users} value={applications.isLoading ? "…" : sum(appsByMonth)} label="Applications received" note={changeNote(sum(appsByMonth), before.apps, period) ?? `In the last ${months} months`} />
        <StatTile icon={CalendarCheck} value={sum(doneByMonth)} label="Bookings completed" note={changeNote(sum(doneByMonth), before.done, period) ?? `In the last ${months} months`} tone="violet" />
        <StatTile icon={Star} value={myReviews.length ? averageGiven.toFixed(1) : "—"} label="Average rating you've given" note={myReviews.length ? `Across ${myReviews.length} ${myReviews.length === 1 ? "review" : "reviews"}` : "No reviews yet"} tone="orange" />
      </StatGrid>

      <div className="grid gap-5 lg:grid-cols-[minmax(0,1.6fr)_minmax(0,1fr)]">
        <InsightCard title="Job activity" description="Your job posts, the applications they got and completed bookings, by month.">
          <ChartLegend
            className="mb-2"
            series={[
              { name: "Jobs posted", colour: chartColours[1] },
              { name: "Applications", colour: chartColours[0] },
              { name: "Completed bookings", colour: chartColours[3] },
            ]}
          />
          <BarChart
            labels={buckets.map((b) => b.label)}
            series={[
              { name: "Jobs posted", colour: chartColours[1], points: jobsByMonth },
              { name: "Applications", colour: chartColours[0], points: appsByMonth },
              { name: "Completed bookings", colour: chartColours[3], points: doneByMonth },
            ]}
            ariaLabel={`Per month: ${buckets.map((b, i) => `${b.label} ${jobsByMonth[i]} jobs, ${appsByMonth[i]} applications, ${doneByMonth[i]} completed`).join("; ")}`}
          />
        </InsightCard>
        <InsightCard title="Job type breakdown" description="The types of work you post.">
          {jobTypes.length === 0 ? (
            <p className="text-sm text-muted-foreground">Post your first job to see the breakdown.</p>
          ) : (
            <DonutChart
              items={jobTypes.map((item, index) => ({ ...item, colour: chartColours[index] ?? chartColours[4] }))}
              centreLabel={allJobs.length === 1 ? "job" : "jobs"}
              ariaLabel={`Jobs by type of work: ${jobTypes.map((t) => `${t.name} ${t.value}`).join(", ")}`}
            />
          )}
        </InsightCard>
      </div>

      <div className="mt-5 grid gap-5 lg:grid-cols-3">
        <InsightCard title="Popular job types" description="Which types of work attract the most applications.">
          {appsByType.length === 0 ? <p className="text-sm text-muted-foreground">No applications yet.</p> : <BarList items={appsByType} />}
        </InsightCard>
        <ResponseTimeCard jobs={recentJobs} applications={apps} loading={applications.isLoading} />
        <InsightCard title="Rehire rate" description="How often you book the same professional again.">
          {perCleaner.length === 0 ? (
            <p className="text-sm text-muted-foreground">Complete a booking to start tracking this.</p>
          ) : (
            <div className="flex items-center gap-4">
              <span className="flex h-20 w-20 shrink-0 items-center justify-center rounded-full border-[6px] border-brand-leaf/70">
                <RefreshCw className="h-6 w-6 text-brand-leaf" aria-hidden="true" />
              </span>
              <div>
                <p className="font-display text-3xl font-semibold">{percent(rehired, perCleaner.length)}%</p>
                <p className="text-xs text-muted-foreground">
                  {rehired} of {perCleaner.length} professionals booked more than once
                </p>
              </div>
            </div>
          )}
        </InsightCard>
      </div>

      <RecentActivity jobs={allJobs} applications={apps} completed={completed} />

      <LeafBanner
        title="Your impact"
        copy={
          completed.length > 0
            ? `You've created work for ${perCleaner.length} local ${perCleaner.length === 1 ? "professional" : "professionals"} through ${completed.length} completed ${completed.length === 1 ? "booking" : "bookings"}.`
            : "Every booking you make creates work for a local professional."
        }
        action={
          <Button asChild>
            <Link to="/client/post-job">Post a job</Link>
          </Button>
        }
      />
    </>
  );
}

// Average time from posting a job to its first application.
function ResponseTimeCard({ jobs, applications, loading }: { jobs: Job[]; applications: (Application & { jobId: number })[]; loading: boolean }) {
  const waits = jobs
    .map((job) => {
      const posted = parseApiDate(job.created_at)?.getTime();
      const first = applications
        .filter((a) => a.jobId === job.id)
        .map((a) => parseApiDate(a.created_at)?.getTime() ?? Infinity)
        .reduce((min, t) => Math.min(min, t), Infinity);
      return posted && Number.isFinite(first) ? Math.max(0, first - posted) : null;
    })
    .filter((v): v is number => v !== null);
  const averageHours = waits.length ? waits.reduce((a, b) => a + b, 0) / waits.length / 3_600_000 : null;

  return (
    <InsightCard title="How quickly professionals respond" description="Average time from posting to the first application.">
      {loading ? (
        <StatePanel kind="loading" compact />
      ) : averageHours === null ? (
        <p className="text-sm text-muted-foreground">We'll show this once your jobs get applications.</p>
      ) : (
        <div className="flex items-center gap-4">
          <span className="flex h-20 w-20 shrink-0 items-center justify-center rounded-full border-[6px] border-accent/60">
            <Clock className="h-6 w-6 text-accent" aria-hidden="true" />
          </span>
          <div>
            <p className="font-display text-3xl font-semibold">{averageHours < 1 ? `${Math.max(1, Math.round(averageHours * 60))} min` : averageHours < 48 ? `${averageHours.toFixed(1)} h` : `${Math.round(averageHours / 24)} days`}</p>
            <p className="text-xs text-muted-foreground">
              Across {waits.length} {waits.length === 1 ? "job" : "jobs"}
            </p>
          </div>
        </div>
      )}
    </InsightCard>
  );
}

function RecentActivity({ jobs, applications, completed }: { jobs: Job[]; applications: (Application & { jobId: number })[]; completed: { id: number; job_id: number; completed_at: string | null; updated_at: string }[] }) {
  const titleOf = (jobId: number) => jobs.find((j) => j.id === jobId)?.title ?? "your job";
  const events = [
    ...jobs.map((j) => ({ key: `job-${j.id}`, when: j.created_at, icon: BriefcaseBusiness, text: `You posted ${j.title}` })),
    ...applications.map((a) => ({ key: `app-${a.id}`, when: a.created_at, icon: Users, text: `${a.cleaner_name || "A professional"} applied for ${titleOf(a.jobId)}` })),
    ...completed.map((b) => ({ key: `booking-${b.id}`, when: b.completed_at ?? b.updated_at, icon: CheckCircle2, text: `Booking completed for ${titleOf(b.job_id)}` })),
  ]
    .sort((a, b) => (parseApiDate(b.when)?.getTime() ?? 0) - (parseApiDate(a.when)?.getTime() ?? 0))
    .slice(0, 6);

  return (
    <InsightCard title="Recent activity" className="mt-5">
      {events.length === 0 ? (
        <p className="text-sm text-muted-foreground">Your job posts, applications and bookings will show here.</p>
      ) : (
        <ul className="divide-y divide-border">
          {events.map((event) => (
            <li key={event.key} className="flex items-center gap-3 py-2.5 text-sm">
              <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-soft-green text-brand-leaf">
                <event.icon className="h-4 w-4" aria-hidden="true" />
              </span>
              <span className="min-w-0 flex-1 truncate">{event.text}</span>
              <span className="shrink-0 text-xs text-muted-foreground">{timeAgo(event.when)}</span>
            </li>
          ))}
        </ul>
      )}
    </InsightCard>
  );
}

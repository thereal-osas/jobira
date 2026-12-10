import { useId, useMemo, useState } from "react";
import { createFileRoute, Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { CalendarCheck, Check, ChevronLeft, ChevronRight, Clock, Crown, Repeat, Send, Star } from "lucide-react";
import { useAuth } from "@/lib/auth-context";
import { applicationsApi, bookingsApi, cleanerDashboardApi, parseApiDate, profilesApi, reputationApi, reviewsApi, workHistoryApi } from "@/lib/api";
import { selectClassName } from "@/components/jobira/dialog";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { BarList, ChartLegend, DonutChart, LineChart } from "@/components/jobira/charts";
import { InsightCard, LeafBanner, PortalHero, StatGrid, StatTile } from "@/components/jobira/insights";
import { Button } from "@/components/ui/button";
import { changeNote, chartColours, countBy, countByMonth, lastMonths, topWithOther } from "@/lib/insights";
import { jobArea, jobCategory, timeAgo } from "@/lib/job-pulse";
import { cn } from "@/lib/utils";

export const Route = createFileRoute("/cleaner/analytics")({
  head: () => ({ meta: [{ title: "Your Analytics | Jobira" }, { name: "description", content: "How your applications turn into bookings, and where your work comes from." }] }),
  component: CleanerAnalyticsPage,
});

function CleanerAnalyticsPage() {
  const { user } = useAuth();
  const periodId = useId();
  const [months, setMonths] = useState(6);

  const applications = useQuery({ queryKey: ["applications", "mine"], queryFn: async () => (await applicationsApi.listMine()) ?? [] });
  const bookings = useQuery({ queryKey: ["bookings", "mine"], queryFn: bookingsApi.listMine });
  const history = useQuery({ queryKey: ["work-history", "mine"], queryFn: workHistoryApi.listMine, retry: false });
  const dashboard = useQuery({ queryKey: ["cleaner-dashboard-me"], queryFn: () => cleanerDashboardApi.getMine() });
  const reputation = useQuery({ queryKey: ["reputation", user?.id], queryFn: () => reputationApi.get(user!.id), enabled: Boolean(user?.id), retry: false });
  const reviews = useQuery({ queryKey: ["reviews", "cleaner", user?.id], queryFn: () => reviewsApi.listByCleaner(user!.id), enabled: Boolean(user?.id), retry: false });

  const buckets = useMemo(() => lastMonths(months), [months]);
  const previousBuckets = useMemo(() => lastMonths(months * 2).slice(0, months), [months]);

  if (applications.isLoading || bookings.isLoading || dashboard.isLoading) return <StatePanel kind="loading" title="Adding up your numbers…" />;
  if (applications.isError) return <ErrorState error={applications.error} onRetry={() => void applications.refetch()} />;
  if (bookings.isError) return <ErrorState error={bookings.error} onRetry={() => void bookings.refetch()} />;

  const apps = applications.data ?? [];
  const secured = (bookings.data ?? []).filter((b) => b.status !== "cancelled");
  const sum = (values: number[]) => values.reduce((a, b) => a + b, 0);
  const appsByMonth = countByMonth(apps.map((a) => a.created_at), buckets);
  const bookingsByMonth = countByMonth(secured.map((b) => b.created_at), buckets);
  const appsBefore = sum(countByMonth(apps.map((a) => a.created_at), previousBuckets));
  const bookingsBefore = sum(countByMonth(secured.map((b) => b.created_at), previousBuckets));
  const period = `previous ${months} months`;

  const worked = (history.data ?? []).filter((entry) => entry.status !== "cancelled");
  const jobTypes = topWithOther(countBy(worked, (entry) => jobCategory(entry.job_type)), 4);
  const areas = topWithOther(countBy(worked, (entry) => jobArea(entry.location)), 4);
  const d = dashboard.data;

  return (
    <>
      <PortalHero
        kicker="Your performance"
        title={
          <>
            Your journey <em className="font-normal text-brand-leaf">in numbers.</em>
          </>
        }
        copy="See your progress and where your next opportunities are coming from."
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
      />
      {/* The period picker sits in the banner on wide screens; repeat it here for phones. */}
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
        <StatTile icon={Send} value={sum(appsByMonth)} label="Jobs applied for" note={changeNote(sum(appsByMonth), appsBefore, period) ?? `In the last ${months} months`} tone="blue" />
        <StatTile icon={CalendarCheck} value={sum(bookingsByMonth)} label="Bookings secured" note={changeNote(sum(bookingsByMonth), bookingsBefore, period) ?? `In the last ${months} months`} />
        <StatTile
          icon={Star}
          value={d && d.total_reviews > 0 ? d.average_rating.toFixed(1) : "—"}
          label="Average rating"
          note={d && d.total_reviews > 0 ? `From ${d.total_reviews} ${d.total_reviews === 1 ? "review" : "reviews"}` : "No reviews yet"}
          tone="orange"
        />
        <StatTile icon={Repeat} value={d?.repeat_clients ?? 0} label="Repeat clients" note="Clients who booked you again" tone="violet" />
      </StatGrid>

      <div className="grid gap-5 lg:grid-cols-[minmax(0,1.6fr)_minmax(0,1fr)]">
        <InsightCard title="Applications vs bookings" description="How your activity turns into real work, by month.">
          <LineChart
            labels={buckets.map((b) => b.label)}
            series={[
              { name: "Applications", colour: chartColours[1], points: appsByMonth },
              { name: "Bookings", colour: chartColours[0], points: bookingsByMonth },
            ]}
            ariaLabel={`Applications and bookings per month: ${buckets.map((b, i) => `${b.label} ${appsByMonth[i]} applications, ${bookingsByMonth[i]} bookings`).join("; ")}`}
          />
          <ChartLegend
            className="mt-2"
            series={[
              { name: "Applications", colour: chartColours[1], value: sum(appsByMonth) },
              { name: "Bookings", colour: chartColours[0], value: sum(bookingsByMonth) },
            ]}
          />
        </InsightCard>
        <InsightCard title="Job type performance" description="The types of work you get booked for.">
          {jobTypes.length === 0 ? (
            <p className="text-sm text-muted-foreground">Once you've been booked, you'll see which types of work come your way most.</p>
          ) : (
            <DonutChart
              items={jobTypes.map((item, index) => ({ ...item, colour: chartColours[index] ?? chartColours[4] }))}
              centreLabel={worked.length === 1 ? "booking" : "bookings"}
              ariaLabel={`Bookings by type of work: ${jobTypes.map((t) => `${t.name} ${t.value}`).join(", ")}`}
            />
          )}
        </InsightCard>
      </div>

      <div className="mt-5 grid gap-5 lg:grid-cols-3">
        <InsightCard title="Top locations" description="Where you get the most bookings.">
          {areas.length === 0 ? <p className="text-sm text-muted-foreground">No bookings with a location yet.</p> : <BarList items={areas} />}
        </InsightCard>
        <FeedbackCard reviews={reviews.data ?? []} average={d?.average_rating ?? 0} total={d?.total_reviews ?? 0} />
        <InsightCard title="Response time" description="How quickly you reply to clients' messages.">
          {!reputation.data || reputation.data.eligible_response_messages === 0 ? (
            <p className="text-sm text-muted-foreground">We'll show this once clients have messaged you.</p>
          ) : (
            <div className="flex items-center gap-4">
              <span className="flex h-20 w-20 shrink-0 flex-col items-center justify-center rounded-full border-[6px] border-brand-leaf/70">
                <Clock className="h-4 w-4 text-brand-leaf" aria-hidden="true" />
                <span className="font-display text-sm font-semibold">{formatMinutes(reputation.data.average_response_minutes)}</span>
              </span>
              <p className="text-sm text-muted-foreground">
                You've replied to <strong className="text-foreground">{Math.round(reputation.data.response_rate)}%</strong> of messages ({reputation.data.responded_messages} of {reputation.data.eligible_response_messages}).
              </p>
            </div>
          )}
        </InsightCard>
      </div>

      <GrowthJourney completedJobs={d?.completed_jobs ?? 0} premium={d?.premium ?? false} />
    </>
  );
}

function formatMinutes(minutes: number) {
  if (minutes < 60) return `${Math.max(1, Math.round(minutes))} min`;
  const hours = minutes / 60;
  return hours < 24 ? `${hours.toFixed(1)} h` : `${Math.round(hours / 24)} d`;
}

function FeedbackCard({ reviews, average, total }: { reviews: { id: number; rating: number; comment: string; created_at: string }[]; average: number; total: number }) {
  const withComments = reviews.filter((r) => r.comment.trim()).sort((a, b) => (parseApiDate(b.created_at)?.getTime() ?? 0) - (parseApiDate(a.created_at)?.getTime() ?? 0));
  const [index, setIndex] = useState(0);
  const current = withComments[index % Math.max(1, withComments.length)];

  return (
    <InsightCard title="Client feedback" description="What clients are saying about you.">
      {total === 0 ? (
        <p className="text-sm text-muted-foreground">Reviews from your bookings will appear here.</p>
      ) : (
        <div className="text-center">
          <p className="font-display text-3xl font-semibold">{average.toFixed(1)}</p>
          <p className="flex justify-center gap-0.5 text-warning" aria-label={`${average.toFixed(1)} out of 5`}>
            {[1, 2, 3, 4, 5].map((n) => (
              <Star key={n} className={cn("h-4 w-4", n <= Math.round(average) ? "fill-current" : "opacity-30")} aria-hidden="true" />
            ))}
          </p>
          <p className="text-xs text-muted-foreground">Based on {total} {total === 1 ? "review" : "reviews"}</p>
          {current && (
            <figure className="mt-3 rounded-lg bg-secondary/60 p-3 text-sm">
              <blockquote className="italic">"{current.comment}"</blockquote>
              <figcaption className="mt-1 text-xs text-muted-foreground">{timeAgo(current.created_at)}</figcaption>
            </figure>
          )}
          {withComments.length > 1 && (
            <div className="mt-2 flex items-center justify-center gap-2">
              <Button variant="ghost" size="icon" aria-label="Previous review" onClick={() => setIndex((i) => (i - 1 + withComments.length) % withComments.length)}>
                <ChevronLeft />
              </Button>
              <span className="text-xs text-muted-foreground">
                {(index % withComments.length) + 1} of {withComments.length}
              </span>
              <Button variant="ghost" size="icon" aria-label="Next review" onClick={() => setIndex((i) => (i + 1) % withComments.length)}>
                <ChevronRight />
              </Button>
            </div>
          )}
        </div>
      )}
    </InsightCard>
  );
}

// Real milestones only: profile complete, verified, 5+ completed jobs, Premium.
function GrowthJourney({ completedJobs, premium }: { completedJobs: number; premium: boolean }) {
  const strength = useQuery({ queryKey: ["cleaner-profile-strength"], queryFn: () => profilesApi.getStrength(), retry: false });
  const profile = useQuery({ queryKey: ["cleaner-profile-me"], queryFn: () => profilesApi.getMine(), retry: false });
  const steps = [
    { label: "Profile complete", done: Boolean(strength.data?.is_complete), to: "/cleaner/profile" },
    { label: "Identity verified", done: Boolean(profile.data?.is_verified), to: "/cleaner/verification" },
    { label: "5+ jobs completed", done: completedJobs >= 5, to: "/cleaner/matches" },
    { label: "Premium", done: premium, to: "/pricing" },
  ];

  return (
    <LeafBanner
      title="Your growth journey"
      copy="Complete these steps to unlock more opportunities."
      action={
        <ol className="flex flex-wrap items-center gap-2 sm:gap-0">
          {steps.map((step, index) => (
            <li key={step.label} className="flex items-center">
              <Link to={step.to} className="flex flex-col items-center gap-1 px-2 text-center text-[11px] font-semibold">
                <span className={cn("flex h-8 w-8 items-center justify-center rounded-full border-2", step.done ? "border-brand-leaf bg-brand-leaf text-primary-foreground" : "border-border bg-card text-muted-foreground")}>
                  {step.done ? <Check className="h-4 w-4" aria-hidden="true" /> : index === steps.length - 1 ? <Crown className="h-4 w-4" aria-hidden="true" /> : index + 1}
                </span>
                {step.label}
                <span className="sr-only">{step.done ? "(done)" : "(to do)"}</span>
              </Link>
              {index < steps.length - 1 && <span className={cn("hidden h-0.5 w-8 sm:block", step.done ? "bg-brand-leaf" : "bg-border")} aria-hidden="true" />}
            </li>
          ))}
        </ol>
      }
    />
  );
}

import { createFileRoute, Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { ArrowRight, BadgeCheck, BriefcaseBusiness, CalendarDays, CalendarPlus, CheckCircle2, Clock, Heart, MapPin, Plus, Repeat, Star, Users } from "lucide-react";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { JobPulseBadge } from "@/components/jobira/engagement";
import { DateTile, InsightCard, PortalHero, StatGrid, StatTile, ViewAll } from "@/components/jobira/insights";
import { firstName, greeting } from "@/lib/insights";
import { Button } from "@/components/ui/button";
import { clientDashboardApi, reputationApi, workHistoryApi } from "@/lib/api";
import { useAuth } from "@/lib/auth-context";
import { jobCategory } from "@/lib/job-pulse";

export const Route = createFileRoute("/client/")({
  head: () => ({
    meta: [
      { title: "Client Dashboard | Jobira" },
      { name: "description", content: "Manage jobs, bookings and trusted professionals on Jobira." },
      { property: "og:title", content: "Client Dashboard | Jobira" },
      { property: "og:description", content: "Manage jobs, bookings and trusted professionals on Jobira." },
      { property: "og:type", content: "website" },
      { name: "twitter:card", content: "summary_large_image" },
    ],
  }),
  component: ClientOverview,
});

const statusTone: Record<string, string> = {
  open: "bg-soft-green text-secondary-foreground",
  paused: "bg-warning/15 text-warning",
  pending_payment: "bg-accent/10 text-accent",
  closed: "bg-muted text-muted-foreground",
};

function ClientOverview() {
  const { user } = useAuth();
  const name = firstName(user?.full_name);

  const dashboardQuery = useQuery({ queryKey: ["client", "dashboard"], queryFn: () => clientDashboardApi.getMine() });
  const historyQuery = useQuery({ queryKey: ["work-history", "mine"], queryFn: workHistoryApi.listMine, retry: false });

  const hero = (
    <PortalHero
      kicker={greeting()}
      title={`Hi${name ? `, ${name}` : ""}`}
      copy={
        <>
          <span className="block font-display text-lg font-semibold text-foreground">Your space, your standards.</span>
          Post a job, manage bookings and connect with trusted professionals.
        </>
      }
      actions={
        <>
          <Button asChild>
            <Link to="/client/post-job">
              <Plus /> Post a job
            </Link>
          </Button>
          <Button variant="outline" asChild>
            <Link to="/professionals">Find professionals</Link>
          </Button>
        </>
      }
      quote="Reliable professionals. Happier spaces."
    />
  );

  if (dashboardQuery.isLoading) {
    return (
      <>
        {hero}
        <StatePanel kind="loading" title="Loading your dashboard…" />
      </>
    );
  }
  if (dashboardQuery.isError || !dashboardQuery.data) {
    return (
      <>
        {hero}
        <ErrorState error={dashboardQuery.error} onRetry={() => void dashboardQuery.refetch()} />
      </>
    );
  }

  const d = dashboardQuery.data;
  const activeJobs = d.active_jobs ?? [];
  const upcoming = d.upcoming_bookings ?? [];
  const historyByBooking = new Map((historyQuery.data ?? []).map((entry) => [entry.booking_id, entry]));

  return (
    <>
      {hero}

      <StatGrid>
        <StatTile icon={BriefcaseBusiness} value={d.active_job_count} label="Active jobs" tone="blue" to="/client/jobs" />
        <StatTile icon={Users} value={d.applications_received} label="Applications received" to="/client/jobs" />
        <StatTile icon={CalendarDays} value={d.active_booking_count} label="Upcoming bookings" note={`${d.completed_booking_count} completed`} tone="violet" to="/client/bookings" />
        <StatTile icon={Heart} value={d.favourite_cleaner_count} label="Favourite professionals" note={`${d.preferred_cleaner_count} preferred`} tone="rose" to="/client/favourites" />
      </StatGrid>

      <div className="grid gap-5 lg:grid-cols-[minmax(0,1.6fr)_minmax(0,1fr)]">
        <InsightCard title="Your recent jobs" action={<ViewAll to="/client/jobs">View all jobs</ViewAll>}>
          {activeJobs.length === 0 ? (
            <StatePanel
              kind="empty"
              compact
              title="No active jobs"
              message="Post a job and local professionals will start applying."
              action={
                <Button size="sm" asChild>
                  <Link to="/client/post-job">Post a job</Link>
                </Button>
              }
            />
          ) : (
            <ul className="space-y-3">
              {activeJobs.slice(0, 4).map((job) => (
                <li key={job.id} className="grid gap-3 rounded-lg border border-border p-4 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-center">
                  <div className="min-w-0">
                    <p className="truncate font-semibold">{job.title}</p>
                    <p className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
                      <span className="inline-flex items-center gap-1">
                        <MapPin className="h-3.5 w-3.5" aria-hidden="true" />
                        {job.location}
                      </span>
                      <span>£{job.budget}</span>
                      <span className="rounded-full bg-secondary px-2 py-0.5 font-semibold text-secondary-foreground">{jobCategory(job.job_type)}</span>
                    </p>
                    <div className="mt-2 flex flex-wrap items-center gap-2">
                      <span className={`rounded-full px-2 py-0.5 text-[11px] font-semibold capitalize ${statusTone[job.status] ?? "bg-secondary"}`}>{job.status.replaceAll("_", " ")}</span>
                      {job.status === "open" && <JobPulseBadge jobId={job.id} />}
                    </div>
                  </div>
                  <div className="flex items-center gap-3 sm:flex-col sm:items-end">
                    <p className="text-sm font-semibold">
                      {job.application_count} {job.application_count === 1 ? "application" : "applications"}
                    </p>
                    <Button size="sm" variant="outline" asChild>
                      <Link to="/client/jobs">View applicants</Link>
                    </Button>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </InsightCard>

        <div className="space-y-5">
          <section className="rounded-xl border border-primary/30 bg-soft-green/50 p-5">
            <div className="flex items-start justify-between gap-3">
              <div>
                <h2 className="font-display text-lg font-semibold">Post a new job</h2>
                <p className="mt-1 text-sm text-muted-foreground">Tell us what you need and get applications from trusted local professionals.</p>
              </div>
              <span className="flex h-11 w-11 shrink-0 items-center justify-center rounded-full bg-card text-brand-leaf">
                <CalendarPlus className="h-5 w-5" aria-hidden="true" />
              </span>
            </div>
            {d.can_post_job ? (
              <Button asChild className="mt-4">
                <Link to="/client/post-job">
                  Post a job <ArrowRight />
                </Link>
              </Button>
            ) : (
              <>
                <p className="mt-3 text-xs text-muted-foreground">{d.upgrade_message || "You've used your free job posts. Choose a plan or pay once to post more."}</p>
                <Button asChild className="mt-3" variant="outline">
                  <Link to="/pricing">See plans</Link>
                </Button>
              </>
            )}
            {!d.premium && (
              <p className="mt-3 text-xs text-muted-foreground">
                {d.jobs_posted_today} of {d.daily_job_post_limit} free posts used today · {d.job_post_count} of {d.free_job_post_limit} in total
              </p>
            )}
          </section>

          <InsightCard title="Upcoming bookings" action={<ViewAll to="/client/bookings" />}>
            {upcoming.length === 0 ? (
              <p className="text-sm text-muted-foreground">Nothing scheduled yet.</p>
            ) : (
              <ul className="space-y-3">
                {upcoming.slice(0, 3).map((booking, index) => {
                  const detail = historyByBooking.get(booking.id);
                  const date = booking.scheduled_at ? new Date(booking.scheduled_at) : null;
                  return (
                    <li key={booking.id} className="flex items-center gap-3">
                      {date ? <DateTile date={date} tone={index === 0 ? "green" : "rose"} /> : <span className="h-14 w-12 rounded-lg bg-secondary" aria-hidden="true" />}
                      <span className="min-w-0 flex-1 text-sm">
                        <span className="block truncate font-semibold">{detail?.job_title || `Booking #${booking.id}`}</span>
                        {detail?.cleaner_name && <span className="block truncate text-xs text-muted-foreground">with {detail.cleaner_name}</span>}
                        <span className="flex items-center gap-1 text-xs text-muted-foreground">
                          <Clock className="h-3.5 w-3.5" aria-hidden="true" />
                          {date ? date.toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" }) : "Time not set"} · <span className="capitalize">{booking.status.replaceAll("_", " ")}</span>
                        </span>
                      </span>
                    </li>
                  );
                })}
              </ul>
            )}
          </InsightCard>
        </div>
      </div>

      <div className="mt-5 grid gap-5 lg:grid-cols-[minmax(0,1.6fr)_minmax(0,1fr)]">
        <RecommendedProfessionals />
        <InsightCard title="Build your trusted team" description="Save professionals you like and make rebooking easier." action={<ViewAll to="/client/team">My professionals</ViewAll>}>
          <dl className="grid grid-cols-3 gap-2 text-center">
            {[
              { icon: Star, label: "Preferred", value: d.preferred_cleaner_count },
              { icon: Heart, label: "Favourites", value: d.favourite_cleaner_count },
              { icon: Repeat, label: "Repeat bookings", value: d.repeat_booking_count },
            ].map((item) => (
              <div key={item.label} className="rounded-lg bg-secondary/60 p-3">
                <item.icon className="mx-auto h-4 w-4 text-brand-leaf" aria-hidden="true" />
                <dd className="mt-1 font-display text-xl font-semibold">{item.value}</dd>
                <dt className="text-[11px] text-muted-foreground">{item.label}</dt>
              </div>
            ))}
          </dl>
          <Button asChild variant="outline" className="mt-4 w-full">
            <Link to="/client/rebook">Book someone again</Link>
          </Button>
        </InsightCard>
      </div>
    </>
  );
}

// The three most reliable professionals on the public leaderboard.
function RecommendedProfessionals() {
  const board = useQuery({ queryKey: ["leaderboard", "recommended"], queryFn: () => reputationApi.leaderboard({ sort_by: "reliability", limit: 20 }), retry: false });
  // Only recommend people with a real track record.
  const items = (board.data?.items ?? []).filter((entry) => entry.completed_jobs > 0 || entry.total_reviews > 0).slice(0, 3);

  return (
    <InsightCard title="Top professionals" description="The most reliable professionals on Jobira right now." action={<ViewAll to="/professionals">Find more</ViewAll>}>
      {board.isLoading ? (
        <StatePanel kind="loading" compact />
      ) : items.length === 0 ? (
        <p className="text-sm text-muted-foreground">Professionals appear here once they've completed bookings on Jobira.</p>
      ) : (
        <ul className="grid gap-3 sm:grid-cols-3">
          {items.map((entry) => (
            <li key={entry.cleaner_id} className="flex flex-col rounded-lg border border-border p-4">
              <span className="flex h-12 w-12 items-center justify-center rounded-full bg-soft-green font-display font-semibold text-secondary-foreground" aria-hidden="true">
                {entry.full_name
                  .split(/\s+/)
                  .slice(0, 2)
                  .map((p) => p[0]?.toUpperCase())
                  .join("")}
              </span>
              <p className="mt-2 flex items-center gap-1 font-semibold">
                <span className="truncate">{entry.full_name}</span>
                {entry.is_verified && <BadgeCheck className="h-4 w-4 shrink-0 text-brand-leaf" aria-label="Verified" />}
              </p>
              <p className="flex items-center gap-1 text-xs">
                <Star className="h-3.5 w-3.5 fill-current text-warning" aria-hidden="true" />
                {entry.total_reviews > 0 ? `${entry.average_rating.toFixed(1)} (${entry.total_reviews})` : "No reviews yet"}
              </p>
              <ul className="mt-2 space-y-1 text-xs text-muted-foreground">
                <li className="flex items-center gap-1">
                  <CheckCircle2 className="h-3.5 w-3.5 text-brand-leaf" aria-hidden="true" />
                  {entry.completed_jobs} completed {entry.completed_jobs === 1 ? "job" : "jobs"}
                </li>
                {(entry.city || entry.location) && (
                  <li className="flex items-center gap-1 truncate">
                    <MapPin className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                    {entry.city || entry.location}
                  </li>
                )}
              </ul>
              <Button asChild size="sm" variant="outline" className="mt-3">
                <Link to="/professionals/$cleanerId" params={{ cleanerId: String(entry.cleaner_id) }}>
                  View profile
                </Link>
              </Button>
            </li>
          ))}
        </ul>
      )}
    </InsightCard>
  );
}

import { createFileRoute, Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { ArrowRight, BriefcaseBusiness, CalendarDays, Heart, MapPin, Plus, Repeat, Star, Users } from "lucide-react";
import { PortalTitle } from "@/components/jobira/portal-shell";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { Button } from "@/components/ui/button";
import heroImage from "@/assets/jobira-hero.jpg";
import { clientDashboardApi } from "@/lib/api";
import { useAuth } from "@/lib/auth-context";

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

function ClientOverview() {
  const { user } = useAuth();
  const firstName = user?.full_name ? user.full_name.split(" ")[0] : "there";

  const dashboardQuery = useQuery({
    queryKey: ["client", "dashboard"],
    queryFn: () => clientDashboardApi.getMine(),
  });

  const title = (
    <PortalTitle
      title={`Hi, ${firstName}`}
      description="Find trusted professionals and get the job done with confidence."
      action={
        <div className="flex gap-2">
          <Button asChild>
            <Link to="/client/post-job">
              <Plus />
              Post a job
            </Link>
          </Button>
          <Button variant="outline" asChild>
            <Link to="/professionals">Find professionals</Link>
          </Button>
        </div>
      }
    />
  );

  if (dashboardQuery.isLoading) {
    return (
      <>
        {title}
        <StatePanel kind="loading" title="Loading your dashboard…" />
      </>
    );
  }

  if (dashboardQuery.isError || !dashboardQuery.data) {
    return (
      <>
        {title}
        <ErrorState error={dashboardQuery.error} onRetry={() => void dashboardQuery.refetch()} />
      </>
    );
  }

  const d = dashboardQuery.data;
  const activeJobs = d.active_jobs ?? [];
  const upcomingBookings = d.upcoming_bookings ?? [];

  const metrics = [
    { icon: BriefcaseBusiness, value: d.active_job_count, label: "Active jobs" },
    { icon: Users, value: d.applications_received, label: "Applications received" },
    { icon: CalendarDays, value: d.active_booking_count, label: "Active bookings" },
    { icon: Heart, value: d.favourite_cleaner_count, label: "Saved favourites" },
  ];

  return (
    <>
      {title}

      <section className="dashboard-card relative min-h-52 overflow-hidden">
        <img
          src={heroImage}
          width={1600}
          height={1000}
          alt=""
          className="absolute inset-0 h-full w-full object-cover object-center dark:brightness-[.35]"
        />
        <div className="absolute inset-0 bg-[linear-gradient(90deg,var(--card),color-mix(in_oklab,var(--card)_90%,transparent)_46%,transparent)]" />
        <div className="relative max-w-lg p-7">
          <p className="section-kicker">Welcome back</p>
          <h2 className="mt-3 font-display text-3xl font-semibold">
            Reliable professionals.
            <br />
            Happier spaces.
          </h2>
          <p className="mt-3 text-sm text-muted-foreground">
            {d.can_post_job
              ? "Your next trusted cleaner could be one conversation away."
              : d.upgrade_message || "You've reached your free job post limit. Upgrade to post more jobs."}
          </p>
          {!d.can_post_job && (
            <Button className="mt-4" size="sm" asChild>
              <Link to="/pricing">See plans</Link>
            </Button>
          )}
        </div>
      </section>

      <section className="mt-4 grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        {metrics.map((metric) => (
          <article key={metric.label} className="dashboard-card flex items-center gap-4 p-4">
            <span className="flex h-10 w-10 items-center justify-center rounded-full bg-soft-green">
              <metric.icon className="h-4 w-4 text-brand-leaf" aria-hidden="true" />
            </span>
            <div>
              <strong className="font-display text-xl">{metric.value}</strong>
              <p className="text-xs text-muted-foreground">{metric.label}</p>
            </div>
          </article>
        ))}
      </section>

      {!d.premium && (
        <p className="mt-3 text-xs text-muted-foreground">
          {d.jobs_posted_today} of {d.daily_job_post_limit} free job posts used today · {d.job_post_count} of {d.free_job_post_limit} in total
        </p>
      )}

      <div className="mt-4 grid gap-4 xl:grid-cols-[1.5fr_0.7fr]">
        <section className="dashboard-card">
          <div className="flex items-center justify-between border-b border-border p-4">
            <h2 className="font-display font-semibold">Your active jobs</h2>
            <Button variant="link" size="sm" asChild>
              <Link to="/client/jobs">
                View all <ArrowRight />
              </Link>
            </Button>
          </div>

          {activeJobs.length === 0 ? (
            <div className="p-4">
              <StatePanel
                kind="empty"
                compact
                title="No active jobs"
                message="Post a job and local cleaners will start applying."
                action={
                  <Button size="sm" asChild>
                    <Link to="/client/post-job">Post a job</Link>
                  </Button>
                }
              />
            </div>
          ) : (
            activeJobs.map((job) => (
              <article
                key={job.id}
                className="grid gap-3 border-b border-border p-4 last:border-b-0 sm:grid-cols-[1fr_auto] sm:items-center"
              >
                <div>
                  <h3 className="text-sm font-semibold">{job.title}</h3>
                  <p className="mt-1 flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                    <span className="flex items-center gap-1">
                      <MapPin className="h-3 w-3" aria-hidden="true" /> {job.location}
                    </span>
                    <span>•</span>
                    <span>£{job.budget}</span>
                  </p>
                </div>
                <div className="flex items-center gap-3">
                  <span className="rounded-sm bg-secondary px-2 py-1 text-xs capitalize text-secondary-foreground">
                    {job.status.replaceAll("_", " ")}
                  </span>
                  <Button size="sm" variant="outline" asChild>
                    <Link to="/client/jobs">
                      {job.application_count} {job.application_count === 1 ? "application" : "applications"}
                    </Link>
                  </Button>
                </div>
              </article>
            ))
          )}
        </section>

        <div className="space-y-4">
          <section className="dashboard-card p-5">
            <div className="flex items-center justify-between gap-3">
              <div className="flex items-center gap-3">
                <CalendarDays className="h-5 w-5 text-accent" aria-hidden="true" />
                <h2 className="font-display font-semibold">Upcoming bookings</h2>
              </div>
              <Button variant="link" size="sm" asChild>
                <Link to="/client/bookings">All</Link>
              </Button>
            </div>
            {upcomingBookings.length === 0 ? (
              <p className="mt-4 text-xs text-muted-foreground">Nothing scheduled yet.</p>
            ) : (
              <ul className="mt-2 divide-y divide-border">
                {upcomingBookings.map((booking) => (
                  <li key={booking.id} className="py-3 text-xs">
                    <p className="font-semibold">Booking #{booking.id}</p>
                    <p className="mt-0.5 text-muted-foreground">
                      {booking.scheduled_at
                        ? new Date(booking.scheduled_at).toLocaleString("en-GB", { dateStyle: "medium", timeStyle: "short" })
                        : "Time not set"}{" "}
                      · <span className="capitalize">{booking.status.replaceAll("_", " ")}</span>
                    </p>
                  </li>
                ))}
              </ul>
            )}
          </section>

          <section className="dashboard-card p-5">
            <h2 className="font-display font-semibold">Your trusted team</h2>
            <div className="mt-3 grid grid-cols-3 gap-2 text-center text-xs">
              <div className="rounded-md bg-secondary/50 p-2">
                <Star className="mx-auto h-4 w-4 text-brand-leaf" aria-hidden="true" />
                <p className="mt-1 font-display text-lg font-semibold">{d.preferred_cleaner_count}</p>
                <p className="text-muted-foreground">Preferred</p>
              </div>
              <div className="rounded-md bg-secondary/50 p-2">
                <Heart className="mx-auto h-4 w-4 text-brand-leaf" aria-hidden="true" />
                <p className="mt-1 font-display text-lg font-semibold">{d.favourite_cleaner_count}</p>
                <p className="text-muted-foreground">Favourites</p>
              </div>
              <div className="rounded-md bg-secondary/50 p-2">
                <Repeat className="mx-auto h-4 w-4 text-brand-leaf" aria-hidden="true" />
                <p className="mt-1 font-display text-lg font-semibold">{d.repeat_booking_count}</p>
                <p className="text-muted-foreground">Repeat</p>
              </div>
            </div>
            <Button className="mt-4 w-full" size="sm" variant="outline" asChild>
              <Link to="/professionals">Find professionals</Link>
            </Button>
          </section>
        </div>
      </div>
    </>
  );
}

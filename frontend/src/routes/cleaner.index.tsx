import { useState } from "react";
import { createFileRoute, Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Activity, ArrowRight, CalendarDays, CheckCircle2, Circle, ClipboardList, Clock, Crown, Eye, Loader2, MapPin, Repeat, Sparkles, Star, Zap } from "lucide-react";
import { useAuth } from "@/lib/auth-context";
import {
  applicationsApi,
  availableNowApi,
  cleanerDashboardApi,
  matchScoreApi,
  profilesApi,
  recentViewsApi,
  workHistoryApi,
  type AvailableNowStatus,
} from "@/lib/api";
import { Button } from "@/components/ui/button";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { MyJobiraId } from "@/components/jobira/cleaner-name";
import { DateTile, InsightCard, PortalHero, StatGrid, StatTile, ViewAll } from "@/components/jobira/insights";
import { firstName, greeting } from "@/lib/insights";
import { ProgressRing } from "@/components/jobira/charts";
import { fetchOpenJobs, jobCategory, summariseMarket } from "@/lib/job-pulse";
import { cn } from "@/lib/utils";

export const Route = createFileRoute("/cleaner/")({
  head: () => ({
    meta: [
      { title: "Professional Dashboard | Jobira" },
      { name: "description", content: "Your jobs, bookings, rating and availability at a glance." },
    ],
  }),
  component: CleanerDashboardPage,
});

// Applications that are still in play (not withdrawn, rejected or done).
const liveApplicationStatuses = new Set(["pending", "shortlisted", "invited"]);

function CleanerDashboardPage() {
  const { user } = useAuth();

  const dashboardQuery = useQuery({ queryKey: ["cleaner-dashboard-me"], queryFn: () => cleanerDashboardApi.getMine() });
  const matchesQuery = useQuery({ queryKey: ["match-score", "mine"], queryFn: () => matchScoreApi.getMyJobMatches(), retry: false });
  const applicationsQuery = useQuery({ queryKey: ["applications", "mine"], queryFn: async () => (await applicationsApi.listMine()) ?? [] });
  const historyQuery = useQuery({ queryKey: ["work-history", "mine"], queryFn: workHistoryApi.listMine, retry: false });
  const viewsQuery = useQuery({ queryKey: ["profile-views", "mine"], queryFn: recentViewsApi.myAnalytics, retry: false });

  if (dashboardQuery.isLoading) return <StatePanel kind="loading" title="Loading your dashboard…" />;
  if (dashboardQuery.isError || !dashboardQuery.data) return <ErrorState error={dashboardQuery.error} onRetry={() => void dashboardQuery.refetch()} />;

  const d = dashboardQuery.data;
  const liveApplications = (applicationsQuery.data ?? []).filter((a) => liveApplicationStatuses.has(a.status)).length;
  const views = viewsQuery.data;
  const historyByBooking = new Map((historyQuery.data ?? []).map((entry) => [entry.booking_id, entry]));

  return (
    <>
      <PortalHero
        kicker={`${greeting()}${user?.full_name ? `, ${firstName(user.full_name)}` : ""}`}
        title="New opportunities are waiting."
        copy={
          <>
            Find work, build your reputation and grow on your own terms.
            <span className="mt-2 block">
              <MyJobiraId code={user?.public_code} />
            </span>
          </>
        }
        actions={
          <>
            <Button asChild>
              <Link to="/cleaner/matches">
                Find jobs <ArrowRight />
              </Link>
            </Button>
            <Button asChild variant="outline">
              <Link to="/cleaner/availability">Update availability</Link>
            </Button>
            <AvailableNowSwitch />
          </>
        }
        quote="Good work opens more doors."
      />

      <StatGrid>
        <StatTile
          icon={ClipboardList}
          value={liveApplications}
          label="Active applications"
          note={d.premium ? `${d.applications_today} sent today` : `${d.applications_today} of ${d.daily_application_limit} used today`}
          tone="blue"
          to="/cleaner/applications"
        />
        <StatTile icon={CalendarDays} value={d.upcoming_booking_count} label="Upcoming bookings" note="View schedule" to="/cleaner/bookings" />
        <StatTile
          icon={Star}
          value={d.total_reviews > 0 ? d.average_rating.toFixed(1) : "—"}
          label="Your rating"
          note={d.total_reviews > 0 ? `Based on ${d.total_reviews} ${d.total_reviews === 1 ? "review" : "reviews"}` : "No reviews yet"}
          tone="orange"
          to="/cleaner/reputation"
        />
        <StatTile
          icon={Eye}
          value={views ? views.views_this_week : "—"}
          label="Profile views this week"
          note={views ? (views.views_last_week > 0 || views.views_this_week > 0 ? `${views.views_last_week} the week before` : "No views yet") : undefined}
          tone="violet"
          to="/cleaner/analytics"
        />
      </StatGrid>

      <div className="grid gap-5 lg:grid-cols-[minmax(0,1.6fr)_minmax(0,1fr)]">
        <InsightCard title="Jobs for you" description="Open jobs that fit your services and travel radius." action={<ViewAll to="/cleaner/matches">See all matches</ViewAll>}>
          {matchesQuery.isLoading ? (
            <StatePanel kind="loading" compact title="Finding jobs for you…" />
          ) : matchesQuery.isError ? (
            <ErrorState compact error={matchesQuery.error} onRetry={() => void matchesQuery.refetch()} />
          ) : (matchesQuery.data?.matches ?? []).length === 0 ? (
            <StatePanel
              kind="empty"
              compact
              title="No matches yet"
              message="Add your services and postcode area to your profile so we can match you with nearby jobs."
              action={
                <Button asChild size="sm" variant="outline">
                  <Link to="/cleaner/profile">Update profile</Link>
                </Button>
              }
            />
          ) : (
            <ul className="divide-y divide-border">
              {(matchesQuery.data?.matches ?? []).slice(0, 4).map((match) => (
                <li key={match.job_id} className="flex flex-col gap-3 py-3 sm:flex-row sm:items-center">
                  <span className="flex h-14 w-16 shrink-0 flex-col items-center justify-center rounded-lg bg-soft-green text-secondary-foreground">
                    <span className="font-display text-base font-semibold leading-none">{Math.round(match.match_score)}%</span>
                    <span className="mt-0.5 text-[9px] font-bold uppercase">match</span>
                  </span>
                  <span className="min-w-0 flex-1">
                    <span className="block truncate font-semibold">{match.title}</span>
                    <span className="mt-0.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
                      <span className="inline-flex items-center gap-1">
                        <MapPin className="h-3.5 w-3.5" aria-hidden="true" />
                        {match.location}
                        {typeof match.distance_miles === "number" && ` · ${match.distance_miles.toFixed(1)} mi`}
                      </span>
                      <span className="rounded-full bg-secondary px-2 py-0.5 font-semibold text-secondary-foreground">{jobCategory(match.job_type)}</span>
                    </span>
                  </span>
                  <span className="flex items-center gap-3 sm:flex-col sm:items-end sm:gap-1">
                    <strong className="font-display text-lg">£{match.budget}</strong>
                    <Button asChild size="sm">
                      <Link to="/cleaner/matches">View &amp; apply</Link>
                    </Button>
                  </span>
                </li>
              ))}
            </ul>
          )}
        </InsightCard>

        <div className="space-y-5">
          <InsightCard title="Your upcoming bookings" action={<ViewAll to="/cleaner/bookings" />}>
            {(d.upcoming_bookings ?? []).length === 0 ? (
              <p className="text-sm text-muted-foreground">Nothing booked yet. Bookings you confirm will show here.</p>
            ) : (
              <ul className="space-y-3">
                {(d.upcoming_bookings ?? []).slice(0, 3).map((booking, index) => {
                  const date = new Date(booking.scheduled_at);
                  const detail = historyByBooking.get(booking.id);
                  return (
                    <li key={booking.id}>
                      <Link to="/cleaner/bookings" className="flex items-center gap-3 rounded-lg border border-border p-2.5 transition-colors hover:border-primary/50">
                        <DateTile date={date} tone={index === 0 ? "green" : "rose"} />
                        <span className="min-w-0 flex-1">
                          <span className="block truncate text-sm font-semibold">{detail?.job_title || `Booking #${booking.id}`}</span>
                          <span className="mt-0.5 flex items-center gap-1 text-xs text-muted-foreground">
                            <Clock className="h-3.5 w-3.5" aria-hidden="true" />
                            {date.toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" })}
                          </span>
                          {detail?.location && (
                            <span className="mt-0.5 flex items-center gap-1 truncate text-xs text-muted-foreground">
                              <MapPin className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                              {detail.location}
                            </span>
                          )}
                        </span>
                      </Link>
                    </li>
                  );
                })}
              </ul>
            )}
          </InsightCard>

          <PlanCard premium={d.premium} trial={d.trial_active} launchGrace={d.launch_grace_active} used={d.applications_today} limit={d.daily_application_limit} canApply={d.can_apply} />
        </div>
      </div>

      <div className="mt-5 grid gap-5 lg:grid-cols-3">
        <ProfileStrengthCard />
        <InsightCard title="Your reputation" description={d.badge || "New on Jobira"} action={<ViewAll to="/cleaner/reputation">Details</ViewAll>}>
          <dl className="grid grid-cols-3 gap-2 text-center">
            {[
              { icon: CheckCircle2, label: "Completed", value: d.completed_jobs },
              { icon: Repeat, label: "Repeat clients", value: d.repeat_clients },
              { icon: Star, label: "Would hire again", value: d.total_reviews > 0 ? `${d.recommendation_percentage}%` : "—" },
            ].map((item) => (
              <div key={item.label} className="rounded-lg bg-secondary/60 p-3">
                <item.icon className="mx-auto h-4 w-4 text-brand-leaf" aria-hidden="true" />
                <dd className="mt-1 font-display text-xl font-semibold">{item.value}</dd>
                <dt className="text-[11px] text-muted-foreground">{item.label}</dt>
              </div>
            ))}
          </dl>
        </InsightCard>
        <MarketInsightCard />
      </div>
    </>
  );
}

function AvailableNowSwitch() {
  const queryClient = useQueryClient();
  const [message, setMessage] = useState<{ tone: "ok" | "error"; text: string } | null>(null);
  const { data: profile } = useQuery({ queryKey: ["cleaner-profile-me"], queryFn: () => profilesApi.getMine(), retry: false });
  const liveQuery = useQuery<AvailableNowStatus | null>({
    queryKey: ["available-now-me"],
    queryFn: async () => {
      try {
        return await availableNowApi.getMine();
      } catch {
        return null;
      }
    },
  });
  const live = liveQuery.data?.is_available ?? false;

  const toggle = useMutation({
    mutationFn: async () => {
      if (live) return availableNowApi.disableMine();
      if (!profile?.location) throw new Error("Add a location to your profile before going live.");
      return availableNowApi.setMine({
        duration_minutes: 4 * 60,
        location: profile.location,
        travel_radius_miles: profile.travel_radius_miles || 10,
        job_types: ["standard", "deep_clean", "end_of_tenancy"],
      });
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["available-now-me"] });
      setMessage({ tone: "ok", text: live ? "You're no longer shown as available now." : "You're live for the next 4 hours. Nearby clients can see you're free today." });
    },
    onError: (error: Error) => setMessage({ tone: "error", text: error.message || "Could not update Available Now." }),
  });

  return (
    <span className="inline-flex flex-col">
      <button
        type="button"
        role="switch"
        aria-checked={live}
        onClick={() => toggle.mutate()}
        disabled={toggle.isPending || liveQuery.isLoading}
        className={cn(
          "inline-flex h-10 items-center gap-2 rounded-full border px-4 text-sm font-semibold transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
          live ? "border-primary bg-soft-green text-secondary-foreground" : "border-border bg-card text-muted-foreground hover:text-foreground",
        )}
      >
        {toggle.isPending ? <Loader2 className="h-4 w-4 animate-spin" /> : live ? <span className="h-2.5 w-2.5 animate-pulse rounded-full bg-brand-leaf" aria-hidden="true" /> : <Zap className="h-4 w-4" aria-hidden="true" />}
        {live ? "Available now" : "Go available now"}
      </button>
      {message && (
        <span role={message.tone === "error" ? "alert" : "status"} className={cn("mt-1 max-w-xs text-xs", message.tone === "error" ? "text-destructive" : "text-muted-foreground")}>
          {message.text}
        </span>
      )}
    </span>
  );
}

function PlanCard({ premium, trial, launchGrace, used, limit, canApply }: { premium: boolean; trial: boolean; launchGrace: boolean; used: number; limit: number; canApply: boolean }) {
  const percentUsed = limit > 0 ? Math.min(100, Math.round((used / limit) * 100)) : 100;
  return (
    <section className={cn("rounded-xl border p-5", premium ? "border-warning/40 bg-warning/5" : "border-border bg-card")}>
      <div className="flex items-start justify-between gap-2">
        <div>
          <p className="flex items-center gap-2 font-display text-lg font-semibold">
            <Crown className={cn("h-5 w-5", premium ? "text-warning" : "text-muted-foreground")} aria-hidden="true" />
            {premium ? "Premium plan" : trial ? "Free trial" : "Free plan"}
          </p>
          <p className="mt-1 text-xs text-muted-foreground">
            {launchGrace ? "Launch access is active on your account." : "Clients pay you directly. Jobira never takes a cut of your work."}
          </p>
        </div>
        {premium && <span className="rounded-full bg-soft-green px-2 py-0.5 text-[11px] font-semibold text-secondary-foreground">Active</span>}
      </div>
      {!premium && (
        <>
          <div className="mt-4 flex justify-between text-xs">
            <span className="font-semibold">Applications today</span>
            <span className="text-muted-foreground">
              {used} of {limit}
            </span>
          </div>
          <div className="mt-1.5 h-2 overflow-hidden rounded-full bg-muted" role="progressbar" aria-label="Applications used today" aria-valuenow={used} aria-valuemin={0} aria-valuemax={limit}>
            <div className={cn("h-full rounded-full", percentUsed >= 80 ? "bg-warning" : "bg-brand-leaf")} style={{ width: `${percentUsed}%` }} />
          </div>
          <p className="mt-2 text-xs text-muted-foreground">{canApply ? `${Math.max(0, limit - used)} left today. Resets tomorrow.` : "Daily limit reached. It resets tomorrow."}</p>
        </>
      )}
      <Button asChild variant="outline" size="sm" className="mt-4 w-full">
        <Link to={premium ? "/cleaner/billing" : "/pricing"}>{premium ? "Manage plan" : "See plans"}</Link>
      </Button>
    </section>
  );
}

function ProfileStrengthCard() {
  const strength = useQuery({ queryKey: ["cleaner-profile-strength"], queryFn: () => profilesApi.getStrength(), retry: false });

  return (
    <InsightCard title="Your progress" description="Profile strength" action={<ViewAll to="/cleaner/profile">Improve</ViewAll>}>
      {strength.isLoading ? (
        <StatePanel kind="loading" compact title="Checking your profile…" />
      ) : !strength.data ? (
        <p className="text-sm text-muted-foreground">Set up your profile to see how complete it is.</p>
      ) : (
        <div className="flex items-start gap-4">
          <ProgressRing value={strength.data.percentage} size={88} label={`Profile ${strength.data.percentage}% complete`} />
          <ul className="min-w-0 flex-1 space-y-1.5 text-xs">
            {/* What is left to do first. */}
            {[...strength.data.items].sort((a, b) => Number(a.completed) - Number(b.completed)).slice(0, 5).map((item) => (
              <li key={item.code} className="flex items-center gap-2">
                {item.completed ? <CheckCircle2 className="h-4 w-4 shrink-0 text-brand-leaf" aria-hidden="true" /> : <Circle className="h-4 w-4 shrink-0 text-muted-foreground" aria-hidden="true" />}
                <span className={cn("truncate", !item.completed && "text-muted-foreground")}>{item.label}</span>
                <span className="sr-only">{item.completed ? "(done)" : "(to do)"}</span>
              </li>
            ))}
          </ul>
        </div>
      )}
    </InsightCard>
  );
}

// A one-line read of the market from Job Pulse (shares its cached query).
function MarketInsightCard() {
  const market = useQuery({ queryKey: ["job-pulse", "market"], queryFn: fetchOpenJobs, staleTime: 60_000 });
  const summary = market.data ? summariseMarket(market.data.jobs) : null;

  return (
    <InsightCard title="Job market insight" action={<ViewAll to="/job-pulse">Job Pulse</ViewAll>}>
      {!summary ? (
        <StatePanel kind="loading" compact title="Reading the market…" />
      ) : summary.total === 0 ? (
        <p className="text-sm text-muted-foreground">No open jobs right now. We'll show where demand is as soon as jobs are posted.</p>
      ) : (
        <div className="flex items-start gap-3">
          <span className="flex h-11 w-11 shrink-0 items-center justify-center rounded-full bg-soft-green text-brand-leaf">
            <Activity className="h-5 w-5" aria-hidden="true" />
          </span>
          <div className="text-sm">
            <p>
              <strong className="font-display text-lg">{summary.total}</strong> open {summary.total === 1 ? "job" : "jobs"} on Jobira
              {summary.newLast24h > 0 && <>, {summary.newLast24h} new today</>}.
            </p>
            {summary.rising && (
              <p className="mt-1 text-muted-foreground">
                <Sparkles className="mr-1 inline h-3.5 w-3.5 text-brand-leaf" aria-hidden="true" />
                {summary.rising.name} is the busiest this week{summary.areas[0] ? `, most of all in ${summary.areas[0].name}` : ""}.
              </p>
            )}
          </div>
        </div>
      )}
    </InsightCard>
  );
}

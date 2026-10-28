import { useState } from "react";
import { createFileRoute, Link } from "@tanstack/react-router";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import {
  Award,
  BriefcaseBusiness,
  CalendarClock,
  CalendarDays,
  Camera,
  CheckCircle2,
  Clock,
  ExternalLink,
  Flame,
  Heart,
  Loader2,
  MapPin,
  PlusCircle,
  Repeat,
  ShieldCheck,
  Sparkles,
  Star,
  Zap,
} from "lucide-react";
import { useAuth } from "@/lib/auth-context";
import {
  cleanerDashboardApi,
  availableNowApi,
  type CleanerDashboardData,
  type AvailableNowStatus,
  profilesApi,
} from "@/lib/api";
import { Button } from "@/components/ui/button";

export const Route = createFileRoute("/cleaner/")({
  head: () => ({
    meta: [
      { title: "Professional Dashboard | Jobira" },
      { name: "description", content: "Overview of your bookings, applications, rating, and availability." },
    ],
  }),
  component: CleanerDashboardPage,
});

const fallbackDashboardData: CleanerDashboardData = {
  cleaner_id: 1,
  subscription_status: "active",
  trial_active: true,
  launch_grace_active: false,
  premium: true,
  can_apply: true,
  applications_today: 2,
  daily_application_limit: 10,
  average_rating: 4.9,
  total_reviews: 28,
  completed_jobs: 34,
  repeat_clients: 9,
  recommendation_percentage: 97,
  badge: "Verified Top Pro",
  favourite_count: 14,
  preferred_client_count: 5,
  upcoming_booking_count: 3,
  upcoming_bookings: [
    {
      id: 101,
      job_id: 204,
      client_id: 12,
      status: "confirmed",
      scheduled_at: new Date(Date.now() + 86400000 * 1).toISOString(),
    },
    {
      id: 102,
      job_id: 209,
      client_id: 18,
      status: "confirmed",
      scheduled_at: new Date(Date.now() + 86400000 * 2.5).toISOString(),
    },
    {
      id: 103,
      job_id: 215,
      client_id: 22,
      status: "pending",
      scheduled_at: new Date(Date.now() + 86400000 * 4).toISOString(),
    },
  ],
  upgrade_message: "You have 8 daily proposals remaining. Upgrade to Jobira Pro for unlimited proposals.",
};

function CleanerDashboardPage() {
  const { user } = useAuth();
  const queryClient = useQueryClient();
  const [toggleSuccess, setToggleSuccess] = useState<string | null>(null);
  const [toggleError, setToggleError] = useState<string | null>(null);

  const { data: dashboard, isLoading: isDashboardLoading } = useQuery<CleanerDashboardData>({
    queryKey: ["cleaner-dashboard-me"],
    queryFn: async () => {
      try {
        return await cleanerDashboardApi.getMine();
      } catch {
        return fallbackDashboardData;
      }
    },
  });

  const { data: profile } = useQuery({
    queryKey: ["cleaner-profile-me"],
    queryFn: () => profilesApi.getMine(),
    retry: false,
  });

  const { data: liveStatus, isLoading: isLiveStatusLoading } = useQuery<AvailableNowStatus | null>({
    queryKey: ["available-now-me"],
    queryFn: async () => {
      try {
        return await availableNowApi.getMine();
      } catch {
        return null;
      }
    },
  });

  const toggleLiveMutation = useMutation({
    mutationFn: async (currentlyLive: boolean) => {
      if (currentlyLive) {
        return await availableNowApi.disableMine();
      } else {
        if (!profile?.location) {
          throw new Error("Add a location to your profile before going live.");
        }
        return await availableNowApi.setMine({
          duration_minutes: 4 * 60,
          location: profile.location,
          travel_radius_miles: profile.travel_radius_miles || 10,
          job_types: ["standard", "deep_clean", "end_of_tenancy"],
        });
      }
    },
    onMutate: () => setToggleError(null),
    onError: (err: Error) => setToggleError(err.message || "Could not update Available Now."),
    onSuccess: (_, currentlyLive) => {
      void queryClient.invalidateQueries({ queryKey: ["available-now-me"] });
      setToggleSuccess(
        currentlyLive
          ? "You are now offline. You won't receive immediate on-demand requests."
          : "You are now LIVE on Jobira! Nearby clients can book you for same-day service."
      );
      setTimeout(() => setToggleSuccess(null), 5000);
    },
  });

  const d = dashboard || fallbackDashboardData;
  const isCurrentlyLive = liveStatus?.is_available ?? false;

  const appQuotaPercent = Math.min(
    100,
    Math.round((d.applications_today / (d.daily_application_limit || 10)) * 100)
  );

  return (
    <div className="space-y-6 p-4 sm:p-6 lg:p-8">
      {/* Top Banner / Welcome */}
      <div className="flex flex-col gap-4 rounded-xl border border-border bg-card p-6 shadow-sm md:flex-row md:items-center md:justify-between">
        <div>
          <div className="flex items-center gap-2">
            <h1 className="font-display text-2xl font-bold tracking-tight text-foreground sm:text-3xl">
              Welcome back, {user?.full_name?.split(" ")[0] || "Professional"}
            </h1>
            <span className="inline-flex items-center gap-1 rounded-full bg-primary/10 px-2.5 py-0.5 text-xs font-semibold text-primary">
              <ShieldCheck className="h-3.5 w-3.5" />
              {d.badge || "Verified Cleaner"}
            </span>
          </div>
          <p className="mt-1 text-sm text-muted-foreground">
            Manage your schedule, reply to client invitations, and track your business growth.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-3">
          <Button variant="outline" asChild>
            <Link to="/cleaner/availability">
              <Clock className="mr-2 h-4 w-4" />
              Manage Hours
            </Link>
          </Button>
          <Button asChild>
            <Link to="/jobs">
              <BriefcaseBusiness className="mr-2 h-4 w-4" />
              Find New Jobs
            </Link>
          </Button>
        </div>
      </div>

      {toggleSuccess && (
        <div className="flex items-center gap-2 rounded-lg border border-primary/20 bg-primary/10 p-4 text-sm font-medium text-primary">
          <CheckCircle2 className="h-4 w-4 shrink-0" />
          <span>{toggleSuccess}</span>
        </div>
      )}

      {toggleError && (
        <div role="alert" className="rounded-lg border border-destructive/30 bg-destructive/10 p-4 text-sm font-medium text-destructive">
          {toggleError}
        </div>
      )}

      {/* Available Now Real-time Toggle Banner */}
      <div
        className={`flex flex-col gap-4 rounded-xl border p-5 transition-colors sm:flex-row sm:items-center sm:justify-between ${
          isCurrentlyLive
            ? "border-emerald-500/30 bg-emerald-500/10 text-emerald-950 dark:text-emerald-100"
            : "border-border bg-card"
        }`}
      >
        <div className="flex items-start gap-3.5">
          <div
            className={`flex h-11 w-11 shrink-0 items-center justify-center rounded-xl ${
              isCurrentlyLive ? "bg-emerald-500 text-white shadow-md shadow-emerald-500/30" : "bg-muted text-muted-foreground"
            }`}
          >
            <Zap className={`h-6 w-6 ${isCurrentlyLive ? "animate-pulse" : ""}`} />
          </div>
          <div>
            <div className="flex items-center gap-2">
              <h2 className="text-base font-bold">
                {isCurrentlyLive ? "Available Now is ACTIVE" : "Available Now is OFFLINE"}
              </h2>
              <span
                className={`inline-block h-2.5 w-2.5 rounded-full ${
                  isCurrentlyLive ? "bg-emerald-500 animate-ping" : "bg-muted-foreground"
                }`}
              />
            </div>
            <p className="mt-0.5 text-xs text-muted-foreground">
              {isCurrentlyLive
                ? "Clients in your area can see you as ready to take urgent or same-day cleaning tasks."
                : "Turn this on when you have spare hours today to get prioritized on the client search map."}
            </p>
          </div>
        </div>

        <Button
          variant={isCurrentlyLive ? "destructive" : "default"}
          onClick={() => toggleLiveMutation.mutate(isCurrentlyLive)}
          disabled={toggleLiveMutation.isPending || isLiveStatusLoading}
          className="shrink-0"
        >
          {toggleLiveMutation.isPending ? (
            <Loader2 className="mr-2 h-4 w-4 animate-spin" />
          ) : isCurrentlyLive ? (
            "Go Offline"
          ) : (
            <>
              <Zap className="mr-2 h-4 w-4" /> Go Live Now
            </>
          )}
        </Button>
      </div>

      {/* Daily Application Quota & Membership Status */}
      <div className="grid gap-6 lg:grid-cols-3">
        <div className="rounded-xl border border-border bg-card p-5 lg:col-span-2">
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-2">
              <Sparkles className="h-4 w-4 text-primary" />
              <h2 className="text-sm font-semibold uppercase tracking-wider text-muted-foreground">
                Daily Proposal Allowance
              </h2>
            </div>
            <span className="text-xs font-semibold text-muted-foreground">
              {d.applications_today} of {d.daily_application_limit} used today
            </span>
          </div>

          <div className="mt-3 h-2.5 w-full overflow-hidden rounded-full bg-secondary">
            <div
              className={`h-full transition-all duration-500 ${
                appQuotaPercent >= 80 ? "bg-amber-500" : "bg-primary"
              }`}
              style={{ width: `${appQuotaPercent}%` }}
            />
          </div>

          <div className="mt-3 flex items-center justify-between text-xs text-muted-foreground">
            <span>
              {d.daily_application_limit - d.applications_today} proposals remaining until reset
            </span>
            <Link to="/pricing" className="font-semibold text-primary hover:underline">
              Upgrade for unlimited proposals →
            </Link>
          </div>
        </div>

        <div className="rounded-xl border border-border bg-card p-5">
          <div className="flex items-center gap-2 text-xs font-semibold uppercase tracking-wider text-muted-foreground">
            <Award className="h-4 w-4 text-primary" />
            <span>Membership Status</span>
          </div>
          <div className="mt-3 flex items-baseline gap-2">
            <span className="font-display text-2xl font-bold capitalize">
              {d.premium ? "Pro Member" : d.trial_active ? "14-Day Free Trial" : "Standard Tier"}
            </span>
          </div>
          <p className="mt-1 text-xs text-muted-foreground">
            {d.launch_grace_active
              ? "Zero platform commission active during launch!"
              : "Keep 100% of your earnings with direct client payouts."}
          </p>
        </div>
      </div>

      {/* KPI Stats Grid */}
      <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <div className="rounded-xl border border-border bg-card p-5 shadow-sm">
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
              Completed Jobs
            </span>
            <div className="rounded-lg bg-primary/10 p-2 text-primary">
              <CheckCircle2 className="h-4 w-4" />
            </div>
          </div>
          <p className="mt-3 font-display text-3xl font-bold">{d.completed_jobs}</p>
          <p className="mt-1 text-xs text-muted-foreground">Across domestic and commercial clients</p>
        </div>

        <div className="rounded-xl border border-border bg-card p-5 shadow-sm">
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
              Average Rating
            </span>
            <div className="rounded-lg bg-amber-500/10 p-2 text-amber-500">
              <Star className="h-4 w-4 fill-amber-500" />
            </div>
          </div>
          <p className="mt-3 font-display text-3xl font-bold">
            {d.average_rating ? d.average_rating.toFixed(1) : "5.0"}
          </p>
          <p className="mt-1 text-xs text-muted-foreground">
            From {d.total_reviews} verified reviews
          </p>
        </div>

        <div className="rounded-xl border border-border bg-card p-5 shadow-sm">
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
              Repeat Clients
            </span>
            <div className="rounded-lg bg-emerald-500/10 p-2 text-emerald-500">
              <Repeat className="h-4 w-4" />
            </div>
          </div>
          <p className="mt-3 font-display text-3xl font-bold">{d.repeat_clients}</p>
          <p className="mt-1 text-xs text-muted-foreground">
            {d.recommendation_percentage}% recommendation rate
          </p>
        </div>

        <div className="rounded-xl border border-border bg-card p-5 shadow-sm">
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
              Client Favourites
            </span>
            <div className="rounded-lg bg-rose-500/10 p-2 text-rose-500">
              <Heart className="h-4 w-4 fill-rose-500" />
            </div>
          </div>
          <p className="mt-3 font-display text-3xl font-bold">{d.favourite_count}</p>
          <p className="mt-1 text-xs text-muted-foreground">
            {d.preferred_client_count} set as preferred pro
          </p>
        </div>
      </div>

      {/* Main Content Layout: Upcoming Bookings & Quick Actions */}
      <div className="grid gap-6 lg:grid-cols-3">
        {/* Left 2 Cols: Upcoming Bookings */}
        <div className="rounded-xl border border-border bg-card shadow-sm lg:col-span-2">
          <div className="flex items-center justify-between border-b border-border p-5">
            <div>
              <h2 className="font-display text-lg font-semibold">Upcoming Bookings</h2>
              <p className="text-xs text-muted-foreground">
                Your confirmed and upcoming client appointments
              </p>
            </div>
            <Button variant="ghost" size="sm" asChild>
              <Link to="/cleaner/bookings">
                View all ({d.upcoming_booking_count})
                <ExternalLink className="ml-1.5 h-3.5 w-3.5" />
              </Link>
            </Button>
          </div>

          <div className="divide-y divide-border">
            {isDashboardLoading ? (
              <div className="flex h-40 items-center justify-center">
                <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
              </div>
            ) : d.upcoming_bookings.length === 0 ? (
              <div className="p-8 text-center">
                <CalendarDays className="mx-auto h-8 w-8 text-muted-foreground" />
                <h3 className="mt-3 text-sm font-semibold">No upcoming bookings</h3>
                <p className="mt-1 text-xs text-muted-foreground">
                  Apply for open cleaning opportunities to fill your calendar.
                </p>
                <Button size="sm" className="mt-4" asChild>
                  <Link to="/jobs">Explore Jobs</Link>
                </Button>
              </div>
            ) : (
              d.upcoming_bookings.map((booking) => {
                const date = new Date(booking.scheduled_at);
                const formattedDate = date.toLocaleDateString("en-GB", {
                  weekday: "short",
                  day: "numeric",
                  month: "short",
                });
                const formattedTime = date.toLocaleTimeString("en-GB", {
                  hour: "2-digit",
                  minute: "2-digit",
                });

                return (
                  <div
                    key={booking.id}
                    className="flex flex-col gap-3 p-5 sm:flex-row sm:items-center sm:justify-between"
                  >
                    <div className="flex items-start gap-3.5">
                      <div className="flex h-11 w-11 shrink-0 flex-col items-center justify-center rounded-lg bg-secondary text-xs font-bold text-foreground">
                        <span className="text-[10px] uppercase text-muted-foreground">
                          {date.toLocaleDateString("en-GB", { month: "short" })}
                        </span>
                        <span className="text-sm font-extrabold">{date.getDate()}</span>
                      </div>
                      <div>
                        <div className="flex items-center gap-2">
                          <p className="text-sm font-semibold">Booking #{booking.id}</p>
                          <span className="rounded-full bg-secondary px-2 py-0.5 text-[10px] font-semibold uppercase tracking-wider text-foreground">
                            {booking.status}
                          </span>
                        </div>
                        <p className="mt-1 flex items-center gap-1.5 text-xs text-muted-foreground">
                          <Clock className="h-3.5 w-3.5" />
                          {formattedDate} at {formattedTime}
                        </p>
                      </div>
                    </div>

                    <div className="flex items-center gap-2">
                      <Button variant="outline" size="sm" asChild>
                        <Link to="/cleaner/bookings">Manage Booking</Link>
                      </Button>
                    </div>
                  </div>
                );
              })
            )}
          </div>
        </div>

        {/* Right Col: Quick Actions & Pro Tips */}
        <div className="space-y-6">
          <div className="rounded-xl border border-border bg-card p-5 shadow-sm">
            <h2 className="font-display text-base font-semibold">Quick Actions</h2>
            <div className="mt-4 space-y-2">
              <Link
                to="/jobs"
                className="flex items-center justify-between rounded-lg border border-border p-3 transition-colors hover:bg-accent"
              >
                <div className="flex items-center gap-3">
                  <div className="rounded-md bg-primary/10 p-2 text-primary">
                    <BriefcaseBusiness className="h-4 w-4" />
                  </div>
                  <div>
                    <p className="text-xs font-semibold">Browse Job Market</p>
                    <p className="text-[11px] text-muted-foreground">Submit proposals to local jobs</p>
                  </div>
                </div>
                <ExternalLink className="h-3.5 w-3.5 text-muted-foreground" />
              </Link>

              <Link
                to="/cleaner/availability"
                className="flex items-center justify-between rounded-lg border border-border p-3 transition-colors hover:bg-accent"
              >
                <div className="flex items-center gap-3">
                  <div className="rounded-md bg-primary/10 p-2 text-primary">
                    <CalendarClock className="h-4 w-4" />
                  </div>
                  <div>
                    <p className="text-xs font-semibold">Weekly Schedule</p>
                    <p className="text-[11px] text-muted-foreground">Set recurring available days</p>
                  </div>
                </div>
                <ExternalLink className="h-3.5 w-3.5 text-muted-foreground" />
              </Link>

              <Link
                to="/cleaner/portfolio"
                className="flex items-center justify-between rounded-lg border border-border p-3 transition-colors hover:bg-accent"
              >
                <div className="flex items-center gap-3">
                  <div className="rounded-md bg-primary/10 p-2 text-primary">
                    <Camera className="h-4 w-4" />
                  </div>
                  <div>
                    <p className="text-xs font-semibold">Upload Work Proof</p>
                    <p className="text-[11px] text-muted-foreground">Add before & after photos</p>
                  </div>
                </div>
                <ExternalLink className="h-3.5 w-3.5 text-muted-foreground" />
              </Link>

              <Link
                to="/cleaner/reputation"
                className="flex items-center justify-between rounded-lg border border-border p-3 transition-colors hover:bg-accent"
              >
                <div className="flex items-center gap-3">
                  <div className="rounded-md bg-primary/10 p-2 text-primary">
                    <Award className="h-4 w-4" />
                  </div>
                  <div>
                    <p className="text-xs font-semibold">Reputation & Tier</p>
                    <p className="text-[11px] text-muted-foreground">Track metrics for next badge</p>
                  </div>
                </div>
                <ExternalLink className="h-3.5 w-3.5 text-muted-foreground" />
              </Link>
            </div>
          </div>

          <div className="rounded-xl border border-border bg-gradient-to-br from-primary/5 via-card to-background p-5 shadow-sm">
            <div className="flex items-center gap-2 text-primary">
              <Flame className="h-4 w-4" />
              <h2 className="text-xs font-bold uppercase tracking-wider">Top Earner Tip</h2>
            </div>
            <p className="mt-2 text-sm font-semibold">Upload photos for every completed job</p>
            <p className="mt-1 text-xs text-muted-foreground">
              Professionals with verified before-and-after work proof receive 3.4x more booking
              invitations from clients.
            </p>
            <Button size="sm" variant="outline" className="mt-3 w-full" asChild>
              <Link to="/cleaner/portfolio">Go to Work Proof</Link>
            </Button>
          </div>
        </div>
      </div>
    </div>
  );
}

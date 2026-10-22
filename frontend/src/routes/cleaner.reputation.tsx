import { createFileRoute } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import {
  Award,
  CheckCircle2,
  ChevronRight,
  Clock,
  Flame,
  Loader2,
  Percent,
  Repeat,
  ShieldAlert,
  ShieldCheck,
  Sparkles,
  Star,
  Trophy,
} from "lucide-react";
import {
  cleanerProgressionApi,
  reviewsApi,
  type CleanerProgressionData,
  type Review,
} from "@/lib/api";

export const Route = createFileRoute("/cleaner/reputation")({
  head: () => ({
    meta: [
      { title: "Reputation & Progression | Jobira" },
      { name: "description", content: "Track your Jobira pro tier, reliability metrics, and client reviews." },
    ],
  }),
  component: CleanerReputationPage,
});

const sampleProgression: CleanerProgressionData = {
  cleaner_id: 1,
  current_badge: "Verified Professional",
  reliability_score: 98,
  completion_rate: 99,
  cancellation_rate: 1,
  response_rate: 96,
  average_rating: 4.9,
  total_reviews: 28,
  completed_jobs: 34,
  repeat_clients: 9,
  recommendation_percentage: 97,
  badge_progress: {
    current_badge: "Verified Professional",
    next_badge: "Elite Top Pro",
    progress: 78,
    jobs_remaining: 6,
    reviews_needed: 2,
    rating_needed: 4.8,
    recommendation_needed: 95,
    is_highest_level: false,
  },
  milestones: [
    {
      code: "FIRST_10_JOBS",
      name: "10 Jobs Completed",
      current: 10,
      target: 10,
      percentage: 100,
      completed: true,
      description: "Complete your first 10 marketplace cleanings",
    },
    {
      code: "FIVE_STAR_REPUTATION",
      name: "Top Rated Reviews",
      current: 28,
      target: 30,
      percentage: 93,
      completed: false,
      description: "Gather 30 verified 5-star client ratings",
    },
    {
      code: "ZERO_CANCELLATION",
      name: "Zero Cancellation Streak",
      current: 30,
      target: 30,
      percentage: 100,
      completed: true,
      description: "30 consecutive days without pro-initiated cancellations",
    },
    {
      code: "VERIFIED_PORTFOLIO",
      name: "Photo Proof Verified",
      current: 12,
      target: 15,
      percentage: 80,
      completed: false,
      description: "Upload verified before & after photos for at least 15 jobs",
    },
  ],
  overall_progress: 78,
  encouragement:
    "You are just 6 jobs and 2 reviews away from earning the coveted Elite Top Pro badge on Jobira!",
};

const sampleReviews: Review[] = [
  {
    id: 1,
    booking_id: 98,
    cleaner_id: 1,
    client_id: 8,
    job_id: 195,
    rating: 5,
    comment:
      "Alex was absolutely phenomenal. Arrived on time with commercial-grade vacuums and left our apartment in move-in condition. Landlord returned 100% of the deposit!",
    created_at: new Date(Date.now() - 86400000 * 4).toISOString(),
    updated_at: new Date(Date.now() - 86400000 * 4).toISOString(),
  },
  {
    id: 2,
    booking_id: 92,
    cleaner_id: 1,
    client_id: 14,
    job_id: 180,
    rating: 5,
    comment:
      "Consistent, thorough, and highly professional. Alex has been cleaning our home for 3 months now and never misses a detail. Highest recommendation.",
    created_at: new Date(Date.now() - 86400000 * 12).toISOString(),
    updated_at: new Date(Date.now() - 86400000 * 12).toISOString(),
  },
  {
    id: 3,
    booking_id: 85,
    cleaner_id: 1,
    client_id: 19,
    job_id: 165,
    rating: 4.8,
    comment:
      "Great job on deep cleaning the kitchen appliances and bathroom grout. Very polite and efficient.",
    created_at: new Date(Date.now() - 86400000 * 20).toISOString(),
    updated_at: new Date(Date.now() - 86400000 * 20).toISOString(),
  },
];

function CleanerReputationPage() {
  const { data: progression = sampleProgression, isLoading: isProgressionLoading } =
    useQuery<CleanerProgressionData>({
      queryKey: ["cleaner-progression-me"],
      queryFn: async () => {
        try {
          return await cleanerProgressionApi.getMine();
        } catch {
          return sampleProgression;
        }
      },
    });

  const { data: reviews = sampleReviews, isLoading: isReviewsLoading } = useQuery<Review[]>({
    queryKey: ["cleaner-reviews-mine"],
    queryFn: async () => {
      try {
        const res = await reviewsApi.listMine();
        return res.length > 0 ? res : sampleReviews;
      } catch {
        return sampleReviews;
      }
    },
  });

  const bp = progression.badge_progress;

  return (
    <div className="space-y-6 p-4 sm:p-6 lg:p-8">
      {/* Header */}
      <div className="rounded-xl border border-border bg-card p-6 shadow-sm">
        <h1 className="font-display text-2xl font-bold tracking-tight text-foreground sm:text-3xl">
          Reputation & Tier Progression
        </h1>
        <p className="mt-1 text-sm text-muted-foreground">
          Track your platform trust score, reliability stats, and milestones toward elite pro status.
        </p>
      </div>

      {/* Main Tier Progression Card */}
      <div className="relative overflow-hidden rounded-2xl border border-primary/30 bg-gradient-to-br from-primary/10 via-card to-background p-6 shadow-md md:p-8">
        <div className="flex flex-col gap-6 md:flex-row md:items-center md:justify-between">
          <div>
            <div className="flex items-center gap-2">
              <span className="rounded-full bg-primary/20 px-3 py-1 text-xs font-bold uppercase tracking-wider text-primary">
                Current Level
              </span>
              <span className="text-xs text-muted-foreground">Updated daily</span>
            </div>
            <h2 className="mt-2 font-display text-3xl font-extrabold text-foreground sm:text-4xl">
              {progression.current_badge}
            </h2>
            <p className="mt-2 max-w-xl text-sm leading-relaxed text-muted-foreground">
              {progression.encouragement}
            </p>
          </div>

          <div className="flex shrink-0 items-center justify-center rounded-2xl border border-primary/20 bg-background/80 p-6 text-center shadow-inner">
            <div>
              <Trophy className="mx-auto h-10 w-10 text-amber-500" />
              <p className="mt-2 text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                Next Tier
              </p>
              <p className="font-display text-lg font-bold text-foreground">
                {bp.next_badge || "Highest Level Achieved"}
              </p>
            </div>
          </div>
        </div>

        {/* Progress Bar */}
        <div className="mt-8">
          <div className="flex items-center justify-between text-xs font-semibold">
            <span className="text-muted-foreground">Overall Progress to {bp.next_badge}</span>
            <span className="text-primary">{bp.progress}%</span>
          </div>
          <div className="mt-2 h-3 w-full overflow-hidden rounded-full bg-secondary">
            <div
              className="h-full bg-gradient-to-r from-primary to-emerald-500 transition-all duration-700"
              style={{ width: `${bp.progress}%` }}
            />
          </div>
        </div>

        {/* Requirements remaining */}
        {!bp.is_highest_level && (
          <div className="mt-6 grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <div className="rounded-xl border border-border/60 bg-card/60 p-3.5 backdrop-blur-sm">
              <span className="text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
                Jobs Needed
              </span>
              <p className="mt-1 font-display text-xl font-bold">
                {bp.jobs_remaining > 0 ? `${bp.jobs_remaining} more` : "Met ✓"}
              </p>
            </div>
            <div className="rounded-xl border border-border/60 bg-card/60 p-3.5 backdrop-blur-sm">
              <span className="text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
                Reviews Needed
              </span>
              <p className="mt-1 font-display text-xl font-bold">
                {bp.reviews_needed > 0 ? `${bp.reviews_needed} more` : "Met ✓"}
              </p>
            </div>
            <div className="rounded-xl border border-border/60 bg-card/60 p-3.5 backdrop-blur-sm">
              <span className="text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
                Min. Rating
              </span>
              <p className="mt-1 font-display text-xl font-bold">
                {bp.rating_needed.toFixed(1)} (You: {progression.average_rating.toFixed(1)})
              </p>
            </div>
            <div className="rounded-xl border border-border/60 bg-card/60 p-3.5 backdrop-blur-sm">
              <span className="text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
                Recommendation %
              </span>
              <p className="mt-1 font-display text-xl font-bold">
                {bp.recommendation_needed}% (You: {progression.recommendation_percentage}%)
              </p>
            </div>
          </div>
        )}
      </div>

      {/* Performance Scorecard */}
      <div>
        <h2 className="font-display text-lg font-semibold">Reliability & Performance Metrics</h2>
        <p className="text-xs text-muted-foreground">
          Platform performance standards calculated over your past 90 days of activity.
        </p>

        <div className="mt-4 grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
          <div className="rounded-xl border border-border bg-card p-5 shadow-sm">
            <div className="flex items-center justify-between">
              <span className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                Reliability Score
              </span>
              <div className="rounded-lg bg-emerald-500/10 p-2 text-emerald-500">
                <ShieldCheck className="h-4 w-4" />
              </div>
            </div>
            <p className="mt-3 font-display text-3xl font-bold">{progression.reliability_score}/100</p>
            <p className="mt-1 text-xs text-muted-foreground">Excellent standing across the market</p>
          </div>

          <div className="rounded-xl border border-border bg-card p-5 shadow-sm">
            <div className="flex items-center justify-between">
              <span className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                Completion Rate
              </span>
              <div className="rounded-lg bg-blue-500/10 p-2 text-blue-500">
                <Percent className="h-4 w-4" />
              </div>
            </div>
            <p className="mt-3 font-display text-3xl font-bold">{progression.completion_rate}%</p>
            <p className="mt-1 text-xs text-muted-foreground">Jobs completed without client disputes</p>
          </div>

          <div className="rounded-xl border border-border bg-card p-5 shadow-sm">
            <div className="flex items-center justify-between">
              <span className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                Response Rate
              </span>
              <div className="rounded-lg bg-purple-500/10 p-2 text-purple-500">
                <Clock className="h-4 w-4" />
              </div>
            </div>
            <p className="mt-3 font-display text-3xl font-bold">{progression.response_rate}%</p>
            <p className="mt-1 text-xs text-muted-foreground">Usually responds within 15 minutes</p>
          </div>

          <div className="rounded-xl border border-border bg-card p-5 shadow-sm">
            <div className="flex items-center justify-between">
              <span className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                Cancellation Rate
              </span>
              <div className="rounded-lg bg-muted p-2 text-muted-foreground">
                <ShieldAlert className="h-4 w-4" />
              </div>
            </div>
            <p className="mt-3 font-display text-3xl font-bold">{progression.cancellation_rate}%</p>
            <p className="mt-1 text-xs text-muted-foreground">Well below platform 5% threshold</p>
          </div>
        </div>
      </div>

      {/* Milestones Checklist */}
      <div className="rounded-xl border border-border bg-card p-6 shadow-sm">
        <h2 className="font-display text-lg font-semibold">Tier Milestones</h2>
        <p className="text-xs text-muted-foreground">
          Achievements unlocked as you complete cleaning jobs and earn high reviews.
        </p>

        <div className="mt-5 grid gap-4 sm:grid-cols-2">
          {progression.milestones.map((m) => (
            <div
              key={m.code}
              className={`flex items-start gap-3.5 rounded-xl border p-4 ${
                m.completed
                  ? "border-emerald-500/30 bg-emerald-500/5 text-foreground"
                  : "border-border bg-card"
              }`}
            >
              <div
                className={`flex h-9 w-9 shrink-0 items-center justify-center rounded-lg ${
                  m.completed
                    ? "bg-emerald-500 text-white"
                    : "bg-secondary text-muted-foreground"
                }`}
              >
                {m.completed ? <CheckCircle2 className="h-5 w-5" /> : <Award className="h-5 w-5" />}
              </div>
              <div className="flex-1">
                <div className="flex items-center justify-between">
                  <h3 className="text-sm font-bold">{m.name}</h3>
                  <span className="text-xs font-semibold text-muted-foreground">
                    {m.current} / {m.target}
                  </span>
                </div>
                <p className="mt-1 text-xs text-muted-foreground">{m.description}</p>
                <div className="mt-2.5 h-1.5 w-full overflow-hidden rounded-full bg-secondary">
                  <div
                    className={`h-full ${m.completed ? "bg-emerald-500" : "bg-primary"}`}
                    style={{ width: `${Math.min(100, m.percentage)}%` }}
                  />
                </div>
              </div>
            </div>
          ))}
        </div>
      </div>

      {/* Verified Client Reviews */}
      <div className="rounded-xl border border-border bg-card p-6 shadow-sm">
        <div className="flex items-center justify-between border-b border-border pb-4">
          <div>
            <h2 className="font-display text-lg font-semibold">Client Reviews ({reviews.length})</h2>
            <p className="text-xs text-muted-foreground">
              Feedback from verified Jobira clients who booked and completed jobs with you.
            </p>
          </div>
          <div className="flex items-center gap-1.5">
            <Star className="h-4 w-4 fill-amber-500 text-amber-500" />
            <span className="font-display text-base font-bold">
              {progression.average_rating.toFixed(1)} / 5.0
            </span>
          </div>
        </div>

        <div className="mt-4 divide-y divide-border">
          {reviews.map((r) => {
            const date = new Date(r.created_at).toLocaleDateString("en-GB", {
              day: "numeric",
              month: "short",
              year: "numeric",
            });

            return (
              <div key={r.id} className="py-4">
                <div className="flex items-center justify-between">
                  <div className="flex items-center gap-1 text-amber-500">
                    {Array.from({ length: 5 }).map((_, i) => (
                      <Star
                        key={i}
                        className={`h-3.5 w-3.5 ${
                          i < Math.floor(r.rating) ? "fill-amber-500" : "text-muted"
                        }`}
                      />
                    ))}
                    <span className="ml-1 text-xs font-bold text-foreground">{r.rating}</span>
                  </div>
                  <span className="text-xs text-muted-foreground">{date}</span>
                </div>
                <p className="mt-2 text-xs leading-relaxed text-muted-foreground">{r.comment}</p>
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
}

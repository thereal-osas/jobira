import { useId, useMemo, useState } from "react";
import { createFileRoute, Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { ArrowRight, Award, BadgeCheck, BarChart3, CheckCircle2, Eye, MessageSquareText, Repeat, Star, ThumbsUp, Trophy, Zap } from "lucide-react";
import { AchievementList, LeaderboardView, ReputationSummary } from "@/components/jobira/reputation";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { selectClassName } from "@/components/jobira/dialog";
import { InsightCard, LeafBanner, PortalHero, StatTile } from "@/components/jobira/insights";
import { Button } from "@/components/ui/button";
import { cleanerProgressionApi, parseApiDate, recentViewsApi, reputationApi, reviewsApi, workHistoryApi, type CleanerReputation, type LeaderboardEntry, type Review } from "@/lib/api";
import { useAuth } from "@/lib/auth-context";
import { jobCategory, timeAgo } from "@/lib/job-pulse";
import { cn } from "@/lib/utils";

export const Route = createFileRoute("/cleaner/reputation")({
  head: () => ({
    meta: [
      { title: "Reputation | Jobira" },
      { name: "description", content: "Your rating, reviews, badges and where you stand on the Jobira leaderboard." },
    ],
  }),
  component: CleanerReputationPage,
});

const tabs = [
  { id: "overview", label: "Overview", icon: BarChart3 },
  { id: "reviews", label: "Reviews", icon: MessageSquareText },
  { id: "leaderboard", label: "Leaderboard", icon: Trophy },
  { id: "progression", label: "Badges & progression", icon: Award },
] as const;
type TabId = (typeof tabs)[number]["id"];

function CleanerReputationPage() {
  const { user } = useAuth();
  const cleanerId = user?.id ?? 0;
  const [tab, setTab] = useState<TabId>("overview");

  const reputation = useQuery({ queryKey: ["reputation", cleanerId], queryFn: () => reputationApi.get(cleanerId), enabled: cleanerId > 0 });
  // /reviews/me lists reviews a client has written, so a cleaner reads their
  // own from the public per-cleaner list, joined to work history for job titles.
  const reviews = useQuery({ queryKey: ["reviews", "cleaner", cleanerId], queryFn: () => reviewsApi.listByCleaner(cleanerId), enabled: cleanerId > 0 });
  const history = useQuery({ queryKey: ["work-history", "mine"], queryFn: workHistoryApi.listMine, retry: false });

  const jobByBooking = useMemo(() => new Map((history.data ?? []).map((entry) => [entry.booking_id, entry])), [history.data]);
  const sortedReviews = useMemo(() => [...(reviews.data ?? [])].sort((a, b) => (parseApiDate(b.created_at)?.getTime() ?? 0) - (parseApiDate(a.created_at)?.getTime() ?? 0)), [reviews.data]);

  return (
    <>
      <PortalHero
        kicker="Reputation"
        title={
          <>
            Your reputation grows with every <em className="font-normal text-brand-leaf">great job.</em>
          </>
        }
        copy="Build trust. Get more opportunities. These are the numbers clients see on your profile."
        actions={
          cleanerId > 0 && (
            <Button asChild variant="outline">
              <Link to="/professionals/$cleanerId" params={{ cleanerId: String(cleanerId) }}>
                See your public profile
              </Link>
            </Button>
          )
        }
        quote="Great work leads to more."
      />

      <div role="tablist" aria-label="Reputation sections" className="mb-5 flex gap-1 overflow-x-auto rounded-lg border border-border bg-card p-1">
        {tabs.map((t) => (
          <button
            key={t.id}
            type="button"
            role="tab"
            id={`tab-${t.id}`}
            aria-selected={tab === t.id}
            aria-controls={`panel-${t.id}`}
            onClick={() => setTab(t.id)}
            className={cn(
              "flex shrink-0 items-center gap-2 rounded-md px-3 py-2 text-sm font-semibold transition-colors",
              tab === t.id ? "bg-soft-green text-secondary-foreground" : "text-muted-foreground hover:bg-muted hover:text-foreground",
            )}
          >
            <t.icon className="h-4 w-4" aria-hidden="true" />
            {t.label}
          </button>
        ))}
      </div>

      <div role="tabpanel" id={`panel-${tab}`} aria-labelledby={`tab-${tab}`}>
        {reputation.isLoading ? (
          <StatePanel kind="loading" title="Loading your reputation…" />
        ) : reputation.isError || !reputation.data ? (
          <ErrorState error={reputation.error} onRetry={() => void reputation.refetch()} />
        ) : tab === "overview" ? (
          <Overview reputation={reputation.data} reviews={sortedReviews} jobByBooking={jobByBooking} onSeeReviews={() => setTab("reviews")} />
        ) : tab === "reviews" ? (
          <ReviewsTab reputation={reputation.data} reviews={sortedReviews} jobByBooking={jobByBooking} loading={reviews.isLoading} />
        ) : tab === "leaderboard" ? (
          <LeaderboardTab cleanerId={cleanerId} reputation={reputation.data} />
        ) : (
          <ProgressionTab reputation={reputation.data} />
        )}
      </div>
    </>
  );
}

type JobLookup = Map<number, { job_title: string; job_type: string; client_name: string }>;

function Stars({ value, className }: { value: number; className?: string }) {
  return (
    <span className={cn("inline-flex gap-0.5 text-warning", className)} aria-label={`${value.toFixed(1)} out of 5`}>
      {[1, 2, 3, 4, 5].map((n) => (
        <Star key={n} className={cn("h-4 w-4", n <= Math.round(value) ? "fill-current" : "opacity-30")} aria-hidden="true" />
      ))}
    </span>
  );
}

function initials(name: string) {
  return (
    name
      .split(/\s+/)
      .filter(Boolean)
      .slice(0, 2)
      .map((part) => part[0]?.toUpperCase())
      .join("") || "?"
  );
}

function Overview({ reputation, reviews, jobByBooking, onSeeReviews }: { reputation: CleanerReputation; reviews: Review[]; jobByBooking: JobLookup; onSeeReviews: () => void }) {
  const views = useQuery({ queryKey: ["profile-view-analytics"], queryFn: recentViewsApi.myAnalytics, retry: false });
  const quote = reviews.find((r) => r.comment.trim());
  const earned = (reputation.achievements ?? []).filter((a) => a.earned);

  return (
    <>
      <div className="mb-5 grid gap-5 lg:grid-cols-[minmax(0,1.1fr)_minmax(0,1fr)]">
        <section className="dashboard-card grid gap-5 p-6 sm:grid-cols-[auto_1fr] sm:items-center">
          <div>
            <p className="text-sm font-semibold">Overall rating</p>
            <p className="font-display text-6xl font-semibold leading-none">{reputation.total_reviews > 0 ? reputation.average_rating.toFixed(1) : "—"}</p>
            <Stars value={reputation.average_rating} className="mt-2" />
            <p className="mt-1 text-xs text-muted-foreground">{reputation.total_reviews > 0 ? `Based on ${reputation.total_reviews} ${reputation.total_reviews === 1 ? "review" : "reviews"}` : "No reviews yet"}</p>
          </div>
          {quote ? (
            <figure className="border-border sm:border-l sm:pl-5">
              <blockquote className="font-display text-lg leading-snug">"{quote.comment}"</blockquote>
              <figcaption className="mt-2 text-xs text-muted-foreground">Recent client · {timeAgo(quote.created_at)}</figcaption>
            </figure>
          ) : (
            <p className="text-sm text-muted-foreground sm:border-l sm:border-border sm:pl-5">When clients leave a written review, the latest one shows here.</p>
          )}
        </section>
        <div className="grid grid-cols-2 gap-3">
          <StatTile icon={MessageSquareText} value={reputation.total_reviews} label="Total reviews" tone="blue" />
          <StatTile icon={Repeat} value={reputation.repeat_clients} label="Repeat clients" tone="violet" />
          <StatTile icon={CheckCircle2} value={reputation.completed_jobs} label="Completed jobs" />
          <StatTile icon={ThumbsUp} value={reputation.total_reviews > 0 ? `${reputation.recommendation_percentage}%` : "—"} label="Would hire again" tone="orange" />
        </div>
      </div>

      <div className="grid gap-5 lg:grid-cols-[minmax(0,1.6fr)_minmax(0,1fr)]">
        <InsightCard
          title="Recent reviews"
          action={
            reviews.length > 0 && (
              <button type="button" onClick={onSeeReviews} className="inline-flex items-center gap-1 text-xs font-semibold text-brand-blue underline-offset-2 hover:underline">
                View all <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />
              </button>
            )
          }
        >
          {reviews.length === 0 ? (
            <StatePanel kind="empty" compact title="No reviews yet" message="Clients can review you once a booking is completed." />
          ) : (
            <ul className="space-y-2">
              {reviews.slice(0, 5).map((review) => {
                const job = jobByBooking.get(review.booking_id);
                const name = job?.client_name || "Jobira client";
                return (
                  <li key={review.id} className="flex items-start gap-3 rounded-lg border border-border p-3">
                    <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-soft-green text-sm font-semibold text-secondary-foreground" aria-hidden="true">
                      {initials(name)}
                    </span>
                    <div className="min-w-0 flex-1">
                      <p className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm">
                        <span className="font-semibold">{name}</span>
                        <Stars value={review.rating} />
                        <span className="text-xs text-muted-foreground">{timeAgo(review.created_at)}</span>
                      </p>
                      {review.comment && <p className="mt-1 text-sm text-muted-foreground">{review.comment}</p>}
                    </div>
                    {job && <span className="hidden shrink-0 rounded-full bg-secondary px-2 py-0.5 text-[11px] font-semibold sm:inline">{jobCategory(job.job_type)}</span>}
                  </li>
                );
              })}
            </ul>
          )}
        </InsightCard>

        <div className="space-y-5">
          <InsightCard title="Your badges">
            {earned.length === 0 ? (
              <p className="text-sm text-muted-foreground">Complete jobs and collect reviews to earn your first badge.</p>
            ) : (
              <ul className="grid grid-cols-3 gap-2 text-center">
                {earned.slice(0, 6).map((achievement) => (
                  <li key={achievement.code} className="rounded-lg p-2">
                    <span className="mx-auto flex h-12 w-12 items-center justify-center rounded-xl bg-soft-green text-brand-leaf [clip-path:polygon(50%_0,100%_25%,100%_75%,50%_100%,0_75%,0_25%)]">
                      <Award className="h-5 w-5" aria-hidden="true" />
                    </span>
                    <p className="mt-1.5 text-xs font-semibold capitalize">{achievement.name.replace(/_/g, " ")}</p>
                  </li>
                ))}
              </ul>
            )}
          </InsightCard>
          {views.data && (
            <InsightCard title="Profile views" description="How often clients opened your profile.">
              <dl className="grid grid-cols-3 gap-2 text-center">
                {[
                  ["This week", views.data.views_this_week],
                  ["All time", views.data.total_views],
                  ["Clients", views.data.unique_viewers],
                ].map(([label, value]) => (
                  <div key={label} className="rounded-lg bg-secondary/60 p-2.5">
                    <dd className="font-display text-xl font-semibold">{value}</dd>
                    <dt className="text-[11px] text-muted-foreground">{label}</dt>
                  </div>
                ))}
              </dl>
              <p className="mt-2 flex items-center gap-1 text-xs text-muted-foreground">
                <Eye className="h-3.5 w-3.5" aria-hidden="true" />
                {views.data.views_last_week === 0 ? (views.data.views_this_week > 0 ? "New this week" : "No views in the last two weeks") : `${views.data.weekly_change_precent > 0 ? "+" : ""}${Math.round(views.data.weekly_change_precent)}% on last week`}
              </p>
            </InsightCard>
          )}
        </div>
      </div>

      <LeafBanner
        title="Keep building"
        copy="The more great jobs you complete, the more opportunities you unlock."
        action={
          <Button asChild>
            <Link to="/cleaner/matches">
              Find more jobs <ArrowRight />
            </Link>
          </Button>
        }
      />
    </>
  );
}

function ReviewsTab({ reputation, reviews, jobByBooking, loading }: { reputation: CleanerReputation; reviews: Review[]; jobByBooking: JobLookup; loading: boolean }) {
  const typeId = useId();
  const sortId = useId();
  const [type, setType] = useState("");
  const [sort, setSort] = useState<"newest" | "highest" | "lowest">("newest");

  const types = [...new Set(reviews.map((r) => jobByBooking.get(r.booking_id)).filter(Boolean).map((job) => jobCategory(job!.job_type)))].sort();
  const shown = reviews
    .filter((r) => !type || jobCategory(jobByBooking.get(r.booking_id)?.job_type ?? "") === type)
    .sort((a, b) => (sort === "highest" ? b.rating - a.rating : sort === "lowest" ? a.rating - b.rating : 0));
  const counts = [5, 4, 3, 2, 1].map((stars) => ({ stars, count: reviews.filter((r) => Math.round(r.rating) === stars).length }));
  const max = Math.max(1, ...counts.map((c) => c.count));

  return (
    <div className="grid gap-5 lg:grid-cols-[minmax(0,1fr)_18rem]">
      <section className="dashboard-card min-w-0">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border p-4">
          <h2 className="font-display text-lg font-semibold">All reviews ({reviews.length})</h2>
          <div className="flex flex-wrap gap-2">
            <label htmlFor={typeId} className="sr-only">
              Type of work
            </label>
            <select id={typeId} className={cn(selectClassName, "h-9 w-auto")} value={type} onChange={(e) => setType(e.target.value)}>
              <option value="">All types of work</option>
              {types.map((t) => (
                <option key={t}>{t}</option>
              ))}
            </select>
            <label htmlFor={sortId} className="sr-only">
              Sort
            </label>
            <select id={sortId} className={cn(selectClassName, "h-9 w-auto")} value={sort} onChange={(e) => setSort(e.target.value as typeof sort)}>
              <option value="newest">Newest first</option>
              <option value="highest">Highest rated</option>
              <option value="lowest">Lowest rated</option>
            </select>
          </div>
        </div>
        {loading ? (
          <div className="p-4">
            <StatePanel kind="loading" compact />
          </div>
        ) : shown.length === 0 ? (
          <div className="p-4">
            <StatePanel kind="empty" compact title={reviews.length ? "No reviews for this type of work" : "No reviews yet"} message={reviews.length ? undefined : "Clients can review you once a booking is completed."} />
          </div>
        ) : (
          <ul className="divide-y divide-border">
            {shown.map((review) => {
              const job = jobByBooking.get(review.booking_id);
              return (
                <li key={review.id} className="grid gap-2 p-4 sm:grid-cols-[minmax(0,12rem)_auto_minmax(0,1fr)_auto] sm:items-center sm:gap-4">
                  <div className="min-w-0">
                    <p className="truncate text-sm font-semibold">{job?.client_name || "Jobira client"}</p>
                    <p className="truncate text-xs text-muted-foreground">{job?.job_title || "Booking"}</p>
                  </div>
                  <Stars value={review.rating} />
                  <p className="text-sm text-muted-foreground">{review.comment || <span className="italic">No comment</span>}</p>
                  <span className="text-xs text-muted-foreground">{timeAgo(review.created_at)}</span>
                </li>
              );
            })}
          </ul>
        )}
      </section>

      <div className="space-y-5">
        <InsightCard title="Overall rating">
          <p className="font-display text-5xl font-semibold">{reputation.total_reviews > 0 ? reputation.average_rating.toFixed(1) : "—"}</p>
          <Stars value={reputation.average_rating} className="mt-1" />
          <p className="mt-1 text-xs text-muted-foreground">Based on {reputation.total_reviews} reviews</p>
        </InsightCard>
        <InsightCard title="Rating breakdown">
          <ul className="space-y-2">
            {counts.map(({ stars, count }) => (
              <li key={stars} className="flex items-center gap-2 text-sm">
                <span className="flex w-8 items-center gap-0.5">
                  {stars}
                  <Star className="h-3.5 w-3.5 fill-current text-warning" aria-hidden="true" />
                </span>
                <span className="h-2 flex-1 overflow-hidden rounded-full bg-muted" aria-hidden="true">
                  <span className="block h-full rounded-full bg-brand-leaf" style={{ width: `${(count / max) * 100}%` }} />
                </span>
                <span className="w-6 text-right font-semibold">{count}</span>
              </li>
            ))}
          </ul>
        </InsightCard>
      </div>
    </div>
  );
}

const PAGE = 100;
const MAX_PAGES = 10;

// The leaderboard ranks whatever list it's given, so "your position" walks
// the unfiltered board (sorted by reliability, its default) until it finds you.
async function findMyPosition(cleanerId: number): Promise<{ entry: LeaderboardEntry | null; total: number; top: LeaderboardEntry[] }> {
  let total = 0;
  let top: LeaderboardEntry[] = [];
  for (let page = 0; page < MAX_PAGES; page++) {
    const result = await reputationApi.leaderboard({ sort_by: "reliability", limit: PAGE, offset: page * PAGE });
    const items = result.items ?? [];
    total = result.total;
    if (page === 0) top = items.slice(0, 3);
    const mine = items.find((entry) => entry.cleaner_id === cleanerId);
    if (mine) return { entry: mine, total, top };
    if ((page + 1) * PAGE >= total) break;
  }
  return { entry: null, total, top };
}

function LeaderboardTab({ cleanerId, reputation }: { cleanerId: number; reputation: CleanerReputation }) {
  const position = useQuery({ queryKey: ["leaderboard", "my-position", cleanerId], queryFn: () => findMyPosition(cleanerId), enabled: cleanerId > 0 });

  return (
    <div className="grid gap-5 xl:grid-cols-[minmax(0,1fr)_18rem]">
      <div className="min-w-0">
        <LeaderboardView queryKey="cleaner-leaderboard" fetcher={reputationApi.leaderboard} profileLinks highlightId={cleanerId} />
      </div>
      <div className="space-y-5">
        <InsightCard title="Your position">
          {position.isLoading ? (
            <StatePanel kind="loading" compact />
          ) : position.data?.entry ? (
            <div className="flex items-center justify-between gap-3">
              <div>
                <p className="font-display text-4xl font-semibold">#{position.data.entry.rank}</p>
                <p className="text-xs text-muted-foreground">out of {position.data.total} on reliability</p>
              </div>
              <div className="rounded-lg bg-soft-green px-3 py-2 text-center">
                <p className="flex items-center gap-1 font-display text-xl font-semibold">
                  <Star className="h-4 w-4 fill-current text-warning" aria-hidden="true" />
                  {reputation.total_reviews > 0 ? reputation.average_rating.toFixed(1) : "—"}
                </p>
                <p className="text-[11px] text-muted-foreground">Your rating</p>
              </div>
            </div>
          ) : (
            <p className="text-sm text-muted-foreground">You'll appear on the leaderboard once you've completed bookings or received reviews.</p>
          )}
        </InsightCard>
        {(position.data?.top ?? []).length > 0 && (
          <InsightCard title="Top performers">
            <ol className="space-y-3">
              {position.data!.top.map((entry) => (
                <li key={entry.cleaner_id} className="flex items-center gap-3 text-sm">
                  <span className={cn("flex h-7 w-7 shrink-0 items-center justify-center rounded-full text-xs font-bold", entry.rank === 1 ? "bg-warning/20 text-warning" : "bg-secondary")}>{entry.rank}</span>
                  <span className="min-w-0 flex-1">
                    <span className="flex items-center gap-1 truncate font-semibold">
                      {entry.full_name}
                      {entry.is_verified && <BadgeCheck className="h-3.5 w-3.5 shrink-0 text-brand-leaf" aria-label="Verified" />}
                    </span>
                    <span className="block truncate text-xs text-muted-foreground">{entry.city || entry.location || "Location not set"}</span>
                  </span>
                  <span className="flex items-center gap-0.5 font-semibold">
                    <Star className="h-3.5 w-3.5 fill-current text-warning" aria-hidden="true" />
                    {entry.total_reviews > 0 ? entry.average_rating.toFixed(1) : "—"}
                  </span>
                </li>
              ))}
            </ol>
          </InsightCard>
        )}
        <InsightCard title="What makes a top professional?">
          <ul className="space-y-3 text-sm">
            {[
              [Star, "Great reviews", "Consistent five-star work"],
              [CheckCircle2, "Complete more jobs", "Build your experience"],
              [Repeat, "Repeat clients", "Happy clients book again"],
              [Zap, "Fast replies", "Answer messages quickly"],
            ].map(([Icon, title, copy]) => {
              const I = Icon as typeof Star;
              return (
                <li key={title as string} className="flex items-start gap-3">
                  <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-secondary">
                    <I className="h-4 w-4" aria-hidden="true" />
                  </span>
                  <span>
                    <span className="block font-semibold">{title as string}</span>
                    <span className="block text-xs text-muted-foreground">{copy as string}</span>
                  </span>
                </li>
              );
            })}
          </ul>
        </InsightCard>
      </div>
    </div>
  );
}

function ProgressionTab({ reputation }: { reputation: CleanerReputation }) {
  const progression = useQuery({ queryKey: ["cleaner-progression-me"], queryFn: cleanerProgressionApi.getMine });

  return (
    <div className="space-y-5">
      {progression.isLoading ? (
        <StatePanel kind="loading" title="Loading your progression…" />
      ) : progression.isError || !progression.data ? (
        <ErrorState error={progression.error} onRetry={() => void progression.refetch()} />
      ) : (
        <BadgeProgress data={progression.data} />
      )}
      <InsightCard title="Track record" description="Clients see these numbers on your profile.">
        <ReputationSummary reputation={reputation} />
      </InsightCard>
      <InsightCard title="Achievements">
        <AchievementList reputation={reputation} />
      </InsightCard>
    </div>
  );
}

function BadgeProgress({ data }: { data: Awaited<ReturnType<typeof cleanerProgressionApi.getMine>> }) {
  const bp = data.badge_progress;
  return (
    <section className="dashboard-card p-6" aria-labelledby="progression-heading">
      <div className="flex flex-col gap-4 md:flex-row md:items-center md:justify-between">
        <div>
          <p className="section-kicker">Current badge</p>
          <h2 id="progression-heading" className="mt-1 font-display text-2xl font-semibold">
            {data.current_badge || "New on Jobira"}
          </h2>
          {data.encouragement && <p className="mt-1 max-w-xl text-sm text-muted-foreground">{data.encouragement}</p>}
        </div>
        <div className="rounded-xl border border-border p-4 text-center">
          <Trophy className="mx-auto h-8 w-8 text-warning" aria-hidden="true" />
          <p className="mt-1 text-xs text-muted-foreground">Next badge</p>
          <p className="font-display font-semibold">{bp.is_highest_level ? "Top level reached" : bp.next_badge}</p>
        </div>
      </div>
      {!bp.is_highest_level && (
        <>
          <div className="mt-6">
            <div className="flex justify-between text-xs font-semibold">
              <span className="text-muted-foreground">Progress to {bp.next_badge}</span>
              <span>{bp.progress}%</span>
            </div>
            <div className="mt-2 h-2.5 overflow-hidden rounded-full bg-secondary" role="progressbar" aria-valuemin={0} aria-valuemax={100} aria-valuenow={bp.progress} aria-label={`Progress to ${bp.next_badge}`}>
              <div className="h-full bg-primary" style={{ width: `${Math.min(100, bp.progress)}%` }} />
            </div>
          </div>
          <dl className="mt-4 grid gap-2 text-sm sm:grid-cols-2 lg:grid-cols-4">
            <Requirement label="Jobs" met={bp.jobs_remaining <= 0} text={bp.jobs_remaining > 0 ? `${bp.jobs_remaining} more` : "Done"} />
            <Requirement label="Reviews" met={bp.reviews_needed <= 0} text={bp.reviews_needed > 0 ? `${bp.reviews_needed} more` : "Done"} />
            <Requirement label="Rating" met={data.average_rating >= bp.rating_needed} text={`${bp.rating_needed.toFixed(1)} needed · you ${data.total_reviews > 0 ? data.average_rating.toFixed(1) : "—"}`} />
            <Requirement label="Would hire again" met={data.recommendation_percentage >= bp.recommendation_needed} text={`${bp.recommendation_needed}% needed · you ${data.recommendation_percentage}%`} />
          </dl>
        </>
      )}
      {data.milestones.length > 0 && (
        <ul className="mt-6 grid gap-2 sm:grid-cols-2">
          {data.milestones.map((m) => (
            <li key={m.code} className="flex items-start gap-3 rounded-lg border border-border p-3">
              {m.completed ? <CheckCircle2 className="mt-0.5 h-4 w-4 text-brand-leaf" aria-hidden="true" /> : <Award className="mt-0.5 h-4 w-4 text-muted-foreground" aria-hidden="true" />}
              <div className="min-w-0 flex-1">
                <p className="flex justify-between text-sm font-semibold">
                  {m.name}
                  <span className="text-xs text-muted-foreground">
                    {m.current} / {m.target}
                  </span>
                </p>
                <p className="text-xs text-muted-foreground">{m.description}</p>
              </div>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

function Requirement({ label, met, text }: { label: string; met: boolean; text: string }) {
  return (
    <div className="rounded-lg border border-border p-3">
      <dt className="text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">{label}</dt>
      <dd className={met ? "font-semibold text-brand-leaf" : "font-semibold"}>{text}</dd>
    </div>
  );
}

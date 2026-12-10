import { useDeferredValue, useId, useState } from "react";
import { Link } from "@tanstack/react-router";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Award, BadgeCheck, CheckCircle2, Clock, Repeat, Star, ThumbsUp } from "lucide-react";
import { selectClassName } from "@/components/jobira/dialog";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { DataTable, Pager, SearchField } from "@/components/jobira/trust";
import type { CleanerReputation, LeaderboardEntry, LeaderboardFilters, LeaderboardResponse } from "@/lib/api";
import { ratingText, responseTimeText } from "@/lib/reputation";
import { cn } from "@/lib/utils";

// reputation.normaliseLeaderboardFilters
const leaderboardSorts = [
  { value: "reliability", label: "Reliability" },
  { value: "rating", label: "Rating" },
  { value: "completed_jobs", label: "Completed jobs" },
  { value: "repeat_clients", label: "Repeat clients" },
  { value: "response_rate", label: "Response rate" },
  { value: "recommendation", label: "Recommendation" },
] as const;



const PAGE_SIZE = 25;

function rankTone(rank: number) {
  if (rank === 1) return "bg-warning/25 text-warning";
  if (rank === 2) return "bg-muted text-foreground";
  if (rank === 3) return "bg-warning/10 text-warning/80";
  return "bg-secondary text-secondary-foreground";
}

export function LeaderboardView({
  queryKey,
  fetcher,
  profileLinks = false,
  highlightId,
  onSelect,
}: {
  queryKey: string;
  fetcher: (filters: LeaderboardFilters) => Promise<LeaderboardResponse>;
  profileLinks?: boolean;
  // A cleaner to mark as "You" (the signed-in professional).
  highlightId?: number;
  // Makes names buttons that report the chosen row (admin details panel).
  onSelect?: (entry: LeaderboardEntry) => void;
}) {
  const sortId = useId();
  const [search, setSearch] = useState("");
  const [location, setLocation] = useState("");
  const [verifiedOnly, setVerifiedOnly] = useState(false);
  const [sortBy, setSortBy] = useState<string>("reliability");
  const [offset, setOffset] = useState(0);
  const deferredSearch = useDeferredValue(search.trim());
  const deferredLocation = useDeferredValue(location.trim());

  const filters: LeaderboardFilters = {
    search: deferredSearch,
    location: deferredLocation,
    verified: verifiedOnly ? true : undefined,
    sort_by: sortBy,
    limit: PAGE_SIZE,
    offset,
  };

  const board = useQuery({ queryKey: [queryKey, filters], queryFn: () => fetcher(filters), placeholderData: keepPreviousData });
  const items = board.data?.items ?? [];
  const reset = <T,>(setter: (v: T) => void) => (v: T) => {
    setter(v);
    setOffset(0);
  };

  return (
    <>
      <section className="dashboard-card grid gap-3 p-3 md:grid-cols-[1.3fr_1fr_1fr_auto] md:items-center">
        <SearchField label="Search cleaners" value={search} onChange={reset(setSearch)} placeholder="Cleaner or company name" />
        <SearchField label="Location" value={location} onChange={reset(setLocation)} placeholder="City, region or postcode area" />
        <div>
          <label htmlFor={sortId} className="sr-only">
            Sort by
          </label>
          <select id={sortId} className={selectClassName} value={sortBy} onChange={(e) => reset(setSortBy)(e.target.value)}>
            {leaderboardSorts.map((sort) => (
              <option key={sort.value} value={sort.value}>
                Sort by {sort.label.toLowerCase()}
              </option>
            ))}
          </select>
        </div>
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" checked={verifiedOnly} onChange={(e) => reset(setVerifiedOnly)(e.target.checked)} />
          Verified only
        </label>
      </section>

      <section className="dashboard-card mt-4">
        {board.isLoading ? (
          <div className="p-4">
            <StatePanel kind="loading" title="Loading the leaderboard…" />
          </div>
        ) : board.isError ? (
          <div className="p-4">
            <ErrorState error={board.error} onRetry={() => void board.refetch()} />
          </div>
        ) : items.length === 0 ? (
          <div className="p-4">
            <StatePanel kind="empty" title="No cleaners match" message="Cleaners appear here once they've completed bookings or received reviews." />
          </div>
        ) : (
          <>
            <DataTable
              caption="Cleaner leaderboard"
              head={
                <tr>
                  <th scope="col" className="px-4 py-3">#</th>
                  <th scope="col">Cleaner</th>
                  <th scope="col">Rating</th>
                  <th scope="col">Jobs</th>
                  <th scope="col">Reliability</th>
                  <th scope="col">Response</th>
                  <th scope="col" className="pr-4">Badge</th>
                </tr>
              }
            >
              {items.map((entry) => (
                <tr key={entry.cleaner_id} className={cn("border-t border-border align-top", entry.cleaner_id === highlightId && "bg-soft-green/50")}>
                  <td className="px-4 py-3">
                    <span className={cn("flex h-7 w-7 items-center justify-center rounded-full text-xs font-bold", rankTone(entry.rank))}>{entry.rank}</span>
                  </td>
                  <td className="py-3">
                    {onSelect ? (
                      <button type="button" onClick={() => onSelect(entry)} className="font-semibold text-primary hover:underline">
                        {entry.full_name}
                      </button>
                    ) : profileLinks ? (
                      <Link to="/professionals/$cleanerId" params={{ cleanerId: String(entry.cleaner_id) }} className="font-semibold text-primary hover:underline">
                        {entry.full_name}
                      </Link>
                    ) : (
                      <span className="font-semibold">{entry.full_name}</span>
                    )}
                    {entry.is_verified && <BadgeCheck className="ml-1 inline h-3.5 w-3.5 text-brand-leaf" aria-label="Verified" />}
                    {entry.cleaner_id === highlightId && <span className="ml-1.5 rounded-full bg-primary px-1.5 py-0.5 text-[10px] font-bold text-primary-foreground">You</span>}
                    <span className="block text-muted-foreground">
                      {[entry.city || entry.location, entry.postcode_area].filter(Boolean).join(" · ") || "Location not set"}
                      {entry.company_name && ` · ${entry.company_name}`}
                    </span>
                  </td>
                  <td className="py-3">
                    {entry.total_reviews > 0 ? (
                      <span className="inline-flex items-center gap-1 font-semibold">
                        <Star className="h-3.5 w-3.5 fill-current text-warning" aria-hidden="true" />
                        {entry.average_rating.toFixed(1)}
                      </span>
                    ) : (
                      "—"
                    )}
                    <span className="block text-muted-foreground">{ratingText(entry.average_rating, entry.total_reviews)}</span>
                  </td>
                  <td className="py-3">
                    {entry.completed_jobs}
                    {entry.repeat_clients > 0 && <span className="block text-muted-foreground">{entry.repeat_clients} repeat</span>}
                  </td>
                  <td className="py-3">
                    {entry.reliability_score}
                    <span className="block text-muted-foreground">{entry.reliability_status}</span>
                  </td>
                  <td className="py-3">{entry.eligible_response_messages > 0 ? `${entry.response_rate}%` : "—"}</td>
                  <td className="py-3 pr-4">{entry.badge}</td>
                </tr>
              ))}
            </DataTable>
            <Pager total={board.data?.total ?? 0} limit={PAGE_SIZE} offset={offset} onChange={setOffset} />
          </>
        )}
      </section>
    </>
  );
}

function Metric({ icon: Icon, label, value, note }: { icon: typeof Star; label: string; value: string; note?: string }) {
  return (
    <div className="rounded-lg border border-border bg-secondary/40 p-3">
      <dt className="flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
        <Icon className="h-3.5 w-3.5" aria-hidden="true" />
        {label}
      </dt>
      <dd className="mt-1 font-display text-lg font-semibold">{value}</dd>
      {note && <dd className="text-[11px] text-muted-foreground">{note}</dd>}
    </div>
  );
}

/** The public trust signals for a cleaner, all from GET /reputation/{id}. */
export function ReputationSummary({ reputation }: { reputation: CleanerReputation }) {
  return (
    <dl className="grid grid-cols-2 gap-2 sm:grid-cols-3">
      <Metric icon={Star} label="Rating" value={reputation.total_reviews > 0 ? reputation.average_rating.toFixed(1) : "—"} note={ratingText(reputation.average_rating, reputation.total_reviews)} />
      <Metric icon={CheckCircle2} label="Jobs done" value={String(reputation.completed_jobs)} note={reputation.total_bookings > 0 ? `${reputation.completion_rate}% completion` : "No bookings yet"} />
      <Metric icon={Award} label="Reliability" value={String(reputation.reliability_score)} note={reputation.reliability_status} />
      <Metric icon={Repeat} label="Repeat clients" value={String(reputation.repeat_clients)} />
      <Metric
        icon={ThumbsUp}
        label="Would hire again"
        value={reputation.total_reviews > 0 ? `${reputation.recommendation_percentage}%` : "—"}
        note={reputation.total_reviews > 0 ? `${reputation.would_hire_again_count} of ${reputation.total_reviews} clients` : undefined}
      />
      <Metric icon={Clock} label="Response" value={reputation.eligible_response_messages > 0 ? `${reputation.response_rate}%` : "—"} note={responseTimeText(reputation.average_response_minutes, reputation.eligible_response_messages)} />
    </dl>
  );
}

export function AchievementList({ reputation, earnedOnly = false }: { reputation: CleanerReputation; earnedOnly?: boolean }) {
  const achievements = (reputation.achievements ?? []).filter((a) => !earnedOnly || a.earned);

  if (achievements.length === 0) {
    return <p className="text-xs text-muted-foreground">{earnedOnly ? "No badges earned yet." : "No achievements available."}</p>;
  }

  return (
    <ul className="grid gap-2 sm:grid-cols-2">
      {achievements.map((achievement) => {
        const progress = achievement.target > 0 ? Math.min(100, Math.round((achievement.current / achievement.target) * 100)) : 0;
        return (
          <li key={achievement.code} className={cn("rounded-lg border p-3", achievement.earned ? "border-brand-leaf/40 bg-soft-green/40" : "border-border")}>
            <p className="flex items-center gap-1.5 text-sm font-semibold">
              <Award className={cn("h-4 w-4", achievement.earned ? "text-brand-leaf" : "text-muted-foreground")} aria-hidden="true" />
              {achievement.name.replace(/_/g, " ")}
            </p>
            <p className="mt-0.5 text-xs text-muted-foreground">{achievement.description}</p>
            {!achievement.earned && (
              <div className="mt-2">
                <div className="h-1.5 overflow-hidden rounded-full bg-muted" role="progressbar" aria-valuemin={0} aria-valuemax={achievement.target} aria-valuenow={achievement.current} aria-label={`${achievement.name} progress`}>
                  <div className="h-full bg-primary" style={{ width: `${progress}%` }} />
                </div>
                <p className="mt-1 text-[11px] text-muted-foreground">
                  {achievement.current} / {achievement.target}
                </p>
              </div>
            )}
          </li>
        );
      })}
    </ul>
  );
}

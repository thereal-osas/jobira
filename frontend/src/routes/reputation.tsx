import { useState } from "react";
import { createFileRoute, Link } from "@tanstack/react-router";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import type { LucideIcon } from "lucide-react";
import { BadgeCheck, BarChart3, ShieldCheck, Sparkles, Star, Users } from "lucide-react";
import { PublicShell } from "@/components/jobira/shell";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { Pager } from "@/components/jobira/trust";
import { Button } from "@/components/ui/button";
import { reputationApi } from "@/lib/api";
import { useAuth } from "@/lib/auth-context";
import { cn } from "@/lib/utils";

export const Route = createFileRoute("/reputation")({
  head: () => ({
    meta: [
      { title: "Reputation | Jobira" },
      { name: "description", content: "Reputation you can see: Jobira professionals ranked on real reviews, completed jobs and reliability." },
      { property: "og:title", content: "Reputation you can see | Jobira" },
      { property: "og:description", content: "Make informed decisions with real data, real reviews and real track records." },
    ],
  }),
  component: ReputationPage,
});

const pillars: [LucideIcon, string, string][] = [
  [ShieldCheck, "Verified professionals", "ID and background checks where they apply, reviewed by the Jobira team."],
  [Star, "Real reviews", "Only clients who booked through Jobira can leave one."],
  [BarChart3, "Performance data", "Completed jobs, repeat clients and reliability, worked out from real bookings."],
  [Users, "Fair ranking", "Paid plans give better tools. They don't buy a better reputation."],
];

// reputation.normaliseLeaderboardFilters sort keys.
const tabs = [
  { sort: "reliability", label: "Top professionals" },
  { sort: "rating", label: "Highest rated" },
  { sort: "completed_jobs", label: "Most booked" },
  { sort: "repeat_clients", label: "Most rebooked" },
] as const;

const PAGE_SIZE = 10;

function ReputationPage() {
  const { isAuthenticated } = useAuth();
  const [sort, setSort] = useState<(typeof tabs)[number]["sort"]>("reliability");
  const [offset, setOffset] = useState(0);

  const board = useQuery({
    queryKey: ["public-leaderboard", sort, offset],
    queryFn: () => reputationApi.leaderboard({ sort_by: sort, limit: PAGE_SIZE, offset }),
    placeholderData: keepPreviousData,
  });
  const items = board.data?.items ?? [];

  return (
    <PublicShell>
      <section className="relative overflow-hidden">
        <svg aria-hidden="true" viewBox="0 0 1440 700" preserveAspectRatio="xMidYMid slice" className="pointer-events-none absolute inset-0 h-full w-full">
          <defs>
            <linearGradient id="rep-arc" x1="0" y1="0" x2="1" y2="1">
              <stop offset="0" stopColor="var(--brand-leaf)" />
              <stop offset="1" stopColor="var(--brand-blue)" stopOpacity="0.35" />
            </linearGradient>
          </defs>
          <path d="M1440 0 L1440 190 Q1290 50 1020 0 Z" fill="url(#rep-arc)" opacity="0.2" />
          <path d="M0 700 L0 520 Q100 620 260 700 Z" fill="url(#rep-arc)" opacity="0.2" />
        </svg>
        <div className="page-wrap relative grid gap-10 py-14 lg:grid-cols-[minmax(0,0.8fr)_minmax(0,1.2fr)] lg:py-20">
          <div className="reveal">
            <p className="section-kicker">Reputation</p>
            <h1 className="mt-5 font-display text-5xl font-medium leading-[1.02] sm:text-6xl">
              Trust you
              <br />
              <em className="font-normal text-brand-leaf">can see.</em>
            </h1>
            <p className="mt-5 max-w-md text-base leading-7 text-muted-foreground sm:text-lg">Make smarter hiring decisions with real data, real reviews and real track records.</p>
            <ul className="mt-8 space-y-5">
              {pillars.map(([Icon, title, copy]) => (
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

          <section className="dashboard-card reveal min-w-0 self-start p-5 shadow-sm" aria-labelledby="top-professionals">
            <h2 id="top-professionals" className="font-display text-xl font-semibold">
              Top professionals
            </h2>
            <p className="text-sm text-muted-foreground">Compare ratings, experience and reliability to find the right professional.</p>
            <div role="tablist" aria-label="Rank by" className="mt-4 flex gap-1 overflow-x-auto">
              {tabs.map((tab) => (
                <button
                  key={tab.sort}
                  type="button"
                  role="tab"
                  aria-selected={sort === tab.sort}
                  onClick={() => {
                    setSort(tab.sort);
                    setOffset(0);
                  }}
                  className={cn("shrink-0 rounded-full px-3 py-1.5 text-xs font-semibold transition-colors", sort === tab.sort ? "bg-soft-green text-secondary-foreground" : "text-muted-foreground hover:bg-muted hover:text-foreground")}
                >
                  {tab.label}
                </button>
              ))}
            </div>

            <div className="mt-4">
              {board.isLoading ? (
                <StatePanel kind="loading" title="Loading the leaderboard…" />
              ) : board.isError ? (
                <ErrorState error={board.error} onRetry={() => void board.refetch()} />
              ) : items.length === 0 ? (
                <StatePanel kind="empty" title="No professionals ranked yet" message="Professionals appear here once they've completed bookings or received reviews." />
              ) : (
                <div className="overflow-x-auto">
                  <table className="w-full min-w-[34rem] text-left text-sm">
                    <caption className="sr-only">Professionals ranked by {tabs.find((t) => t.sort === sort)?.label.toLowerCase()}</caption>
                    <thead className="text-xs text-muted-foreground">
                      <tr className="border-b border-border">
                        <th scope="col" className="py-2 pr-2">#</th>
                        <th scope="col" className="py-2">Professional</th>
                        <th scope="col" className="py-2">Rating</th>
                        <th scope="col" className="py-2">Jobs</th>
                        <th scope="col" className="py-2">Repeat clients</th>
                        <th scope="col" className="py-2">Reliability</th>
                        <th scope="col" className="py-2">
                          <span className="sr-only">Profile</span>
                        </th>
                      </tr>
                    </thead>
                    <tbody>
                      {items.map((entry) => (
                        <tr key={entry.cleaner_id} className="border-b border-border last:border-0">
                          <td className="py-3 pr-2">
                            <span className={cn("flex h-7 w-7 items-center justify-center rounded-full text-xs font-bold", entry.rank === 1 ? "bg-warning/25 text-warning" : entry.rank <= 3 ? "bg-secondary" : "text-muted-foreground")}>{entry.rank}</span>
                          </td>
                          <td className="py-3">
                            <span className="flex items-center gap-1 font-semibold">
                              {entry.full_name}
                              {entry.is_verified && <BadgeCheck className="h-4 w-4 shrink-0 text-brand-leaf" aria-label="Verified" />}
                            </span>
                            <span className="block text-xs text-muted-foreground">{entry.company_name || entry.city || entry.location || "Location not set"}</span>
                          </td>
                          <td className="py-3">
                            {entry.total_reviews > 0 ? (
                              <>
                                <span className="inline-flex items-center gap-1 font-semibold">
                                  <Star className="h-3.5 w-3.5 fill-current text-warning" aria-hidden="true" />
                                  {entry.average_rating.toFixed(1)}
                                </span>
                                <span className="block text-xs text-muted-foreground">{entry.total_reviews} reviews</span>
                              </>
                            ) : (
                              <span className="text-xs text-muted-foreground">No reviews yet</span>
                            )}
                          </td>
                          <td className="py-3">{entry.completed_jobs}</td>
                          <td className="py-3">{entry.repeat_clients}</td>
                          <td className="py-3">{entry.reliability_score}</td>
                          <td className="py-3 text-right">
                            {isAuthenticated ? (
                              <Button asChild size="sm" variant="outline">
                                <Link to="/professionals/$cleanerId" params={{ cleanerId: String(entry.cleaner_id) }}>
                                  View profile
                                </Link>
                              </Button>
                            ) : null}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
              {(board.data?.total ?? 0) > PAGE_SIZE && <Pager total={board.data?.total ?? 0} limit={PAGE_SIZE} offset={offset} onChange={setOffset} />}
              {!isAuthenticated && items.length > 0 && (
                <p className="mt-3 text-xs text-muted-foreground">
                  <Link to="/login" search={{ redirect: "/reputation" }} className="font-semibold text-primary hover:underline">
                    Sign in
                  </Link>{" "}
                  to see full profiles, availability and reviews.
                </p>
              )}
            </div>
          </section>
        </div>
      </section>

      <section className="border-y border-border bg-secondary py-10">
        <div className="page-wrap flex flex-col justify-between gap-4 md:flex-row md:items-center">
          <p className="flex items-center gap-3 font-display text-lg">
            <Sparkles className="h-5 w-5 text-brand-leaf" aria-hidden="true" />
            Real people. Real work. Real reputation.
          </p>
          <Button asChild>
            <Link to="/professionals">Find a professional</Link>
          </Button>
        </div>
      </section>
    </PublicShell>
  );
}

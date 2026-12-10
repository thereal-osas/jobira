import { useState } from "react";
import { createFileRoute, Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { BadgeCheck, BriefcaseBusiness, ShieldCheck, Star, Trophy, X } from "lucide-react";
import { PortalTitle } from "@/components/jobira/portal-shell";
import { LeaderboardView, ReputationSummary } from "@/components/jobira/reputation";
import { StatePanel } from "@/components/jobira/state-panel";
import { StatGrid, StatTile } from "@/components/jobira/insights";
import { Button } from "@/components/ui/button";
import { adminApi, reputationApi, type LeaderboardEntry } from "@/lib/api";
import { percent } from "@/lib/insights";

export const Route = createFileRoute("/admin/reputation")({
  head: () => ({ meta: [{ title: "Reputation | Jobira Admin" }, { name: "description", content: "Review professional performance and trust signals." }] }),
  component: AdminReputationPage,
});

const PAGE = 100;
const MAX_PAGES = 10;

// Platform-wide totals, added up from the whole leaderboard.
async function fetchAll(): Promise<{ entries: LeaderboardEntry[]; total: number }> {
  const entries: LeaderboardEntry[] = [];
  let total = 0;
  for (let page = 0; page < MAX_PAGES; page++) {
    const result = await adminApi.leaderboard({ limit: PAGE, offset: page * PAGE });
    entries.push(...(result.items ?? []));
    total = result.total;
    if (entries.length >= total) break;
  }
  return { entries, total };
}

function AdminReputationPage() {
  const [selected, setSelected] = useState<LeaderboardEntry | null>(null);
  const all = useQuery({ queryKey: ["admin", "leaderboard", "all"], queryFn: fetchAll });
  const entries = all.data?.entries ?? [];
  const reviewed = entries.filter((e) => e.total_reviews > 0);
  const reviews = reviewed.reduce((sum, e) => sum + e.total_reviews, 0);
  const averageRating = reviews > 0 ? reviewed.reduce((sum, e) => sum + e.average_rating * e.total_reviews, 0) / reviews : null;
  const verified = entries.filter((e) => e.is_verified).length;

  return (
    <>
      <PortalTitle title="Reputation" description="Every professional with a reputation record, ranked by the measure you choose." />
      <StatGrid>
        <StatTile icon={Trophy} value={all.data ? all.data.total.toLocaleString("en-GB") : "…"} label="Professionals ranked" tone="orange" />
        <StatTile icon={Star} value={averageRating !== null ? averageRating.toFixed(1) : "—"} label="Average rating" note={reviews > 0 ? `Across ${reviews.toLocaleString("en-GB")} reviews` : "No reviews yet"} tone="blue" />
        <StatTile icon={ShieldCheck} value={verified} label="Verified professionals" note={entries.length ? `${percent(verified, entries.length)}% of ranked` : undefined} />
        <StatTile icon={BriefcaseBusiness} value={entries.reduce((sum, e) => sum + e.completed_jobs, 0).toLocaleString("en-GB")} label="Completed jobs" tone="violet" />
      </StatGrid>

      <div className="grid gap-4 xl:grid-cols-[minmax(0,1fr)_22rem]">
        <div className="min-w-0">
          <LeaderboardView queryKey="admin-leaderboard" fetcher={adminApi.leaderboard} onSelect={setSelected} highlightId={selected?.cleaner_id} />
        </div>
        <ProfessionalPanel entry={selected} onClose={() => setSelected(null)} />
      </div>
    </>
  );
}

function ProfessionalPanel({ entry, onClose }: { entry: LeaderboardEntry | null; onClose: () => void }) {
  const reputation = useQuery({ queryKey: ["reputation", entry?.cleaner_id], queryFn: () => reputationApi.get(entry!.cleaner_id), enabled: Boolean(entry) });

  if (!entry) {
    return (
      <aside className="dashboard-card hidden h-fit p-5 text-sm text-muted-foreground xl:block">
        <Trophy className="mb-2 h-5 w-5" aria-hidden="true" />
        Select a professional to see their full record.
      </aside>
    );
  }

  return (
    <aside className="dashboard-card h-fit p-5 xl:sticky xl:top-24" aria-label={`${entry.full_name} details`}>
      <div className="flex items-start justify-between gap-2">
        <div>
          <p className="flex items-center gap-1 font-display text-lg font-semibold">
            {entry.full_name}
            {entry.is_verified && <BadgeCheck className="h-4 w-4 text-brand-leaf" aria-label="Verified" />}
          </p>
          <p className="text-xs text-muted-foreground">
            {entry.company_name ? `${entry.company_name} · ` : ""}
            {entry.city || entry.location || "Location not set"} · #{entry.rank} on this list
          </p>
        </div>
        <Button variant="ghost" size="icon" onClick={onClose} aria-label="Close details">
          <X />
        </Button>
      </div>
      <p className="mt-3 text-sm">
        Verification: <strong className="capitalize">{entry.verification_status || "not requested"}</strong>
      </p>
      <div className="mt-4">
        {reputation.isLoading ? <StatePanel kind="loading" compact /> : reputation.data ? <ReputationSummary reputation={reputation.data} /> : <p className="text-sm text-muted-foreground">No record found.</p>}
      </div>
      <div className="mt-4 grid gap-2">
        <Button asChild variant="outline">
          <Link to="/professionals/$cleanerId" params={{ cleanerId: String(entry.cleaner_id) }}>
            View public profile
          </Link>
        </Button>
        <Button asChild variant="ghost">
          <Link to="/admin/users">Manage account</Link>
        </Button>
      </div>
    </aside>
  );
}

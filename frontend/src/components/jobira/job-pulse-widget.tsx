import { useEffect, useState } from "react";
import { Link, useRouterState } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { ArrowRight, ChevronDown, MapPin, Zap } from "lucide-react";
import { matchScoreApi, parseApiDate } from "@/lib/api";
import { fetchOpenJobs } from "@/lib/job-pulse";
import { cn } from "@/lib/utils";

const DAY = 24 * 60 * 60 * 1000;

// A small floating Job Pulse for professionals: a pill with how many open
// jobs match them (and how many of those are new today) that opens into
// their top three matches. Hidden when there are no matches.
export function JobPulseWidget() {
  const [open, setOpen] = useState(false);
  const path = useRouterState({ select: (state) => state.location.pathname });
  const matches = useQuery({ queryKey: ["match-score", "mine"], queryFn: () => matchScoreApi.getMyJobMatches(), retry: false, refetchInterval: 5 * 60_000 });
  // Shares the Job Pulse page's cache; used only to tell which matches are new.
  const market = useQuery({ queryKey: ["job-pulse", "market"], queryFn: fetchOpenJobs, staleTime: 60_000 });

  useEffect(() => {
    if (!open) return;
    const onKey = (event: KeyboardEvent) => event.key === "Escape" && setOpen(false);
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open]);

  const list = matches.data?.matches ?? [];
  // The matches page already shows all of this.
  if (list.length === 0 || path === "/cleaner/matches") return null;

  const postedAt = new Map((market.data?.jobs ?? []).map((job) => [job.id, parseApiDate(job.created_at)?.getTime() ?? 0]));
  // Measured from when the job list was fetched, which keeps render pure.
  const isNew = (jobId: number) => market.dataUpdatedAt - (postedAt.get(jobId) ?? 0) <= DAY;
  const newCount = list.filter((m) => isNew(m.job_id)).length;

  return (
    <>
    {/* Keeps the end of the page clear of the floating button. */}
    <div className="h-16" aria-hidden="true" />
    <div className="fixed bottom-4 right-4 z-40 flex flex-col items-end gap-2 sm:bottom-6 sm:right-6">
      {open && (
        <section id="job-pulse-widget" className="w-[min(22rem,calc(100vw-2rem))] rounded-xl border border-border bg-card p-4 shadow-xl" aria-label="Job Pulse">
          <div className="flex items-center justify-between">
            <p className="flex items-center gap-2 text-[0.7rem] font-extrabold uppercase tracking-[0.17em]">
              <Zap className="h-4 w-4 text-warning" aria-hidden="true" />
              Job Pulse
              <span className="inline-flex items-center gap-1 rounded-full bg-soft-green px-2 py-0.5 text-[10px] text-secondary-foreground">
                <span className="h-1.5 w-1.5 rounded-full bg-brand-leaf" aria-hidden="true" /> Live
              </span>
            </p>
            <button type="button" onClick={() => setOpen(false)} className="rounded p-1 text-muted-foreground hover:bg-muted hover:text-foreground" aria-label="Collapse Job Pulse">
              <ChevronDown className="h-4 w-4" />
            </button>
          </div>
          <p className="mt-2 font-display text-lg font-semibold">
            {list.length} {list.length === 1 ? "job matches" : "jobs match"} you
          </p>
          <p className="text-xs text-muted-foreground">{newCount > 0 ? `${newCount} new in the last 24 hours` : "Ranked by fit and distance"}</p>
          <ul className="mt-3 space-y-2">
            {list.slice(0, 3).map((match) => (
              <li key={match.job_id} className="flex items-center gap-3 rounded-lg border border-border p-2.5">
                <span className="flex h-10 w-12 shrink-0 items-center justify-center rounded-md bg-soft-green text-xs font-bold text-secondary-foreground">{Math.round(match.match_score)}%</span>
                <span className="min-w-0 flex-1">
                  <span className="flex items-center gap-1.5">
                    <span className="truncate text-sm font-semibold">{match.title}</span>
                    {isNew(match.job_id) && <span className="rounded bg-destructive/10 px-1 text-[10px] font-bold text-destructive">New</span>}
                  </span>
                  <span className="flex items-center gap-1 truncate text-xs text-muted-foreground">
                    <MapPin className="h-3 w-3 shrink-0" aria-hidden="true" />
                    {match.location} · £{match.budget}
                  </span>
                </span>
              </li>
            ))}
          </ul>
          <div className="mt-3 grid grid-cols-2 gap-2">
            <Link to="/cleaner/matches" onClick={() => setOpen(false)} className="inline-flex items-center justify-center gap-1 rounded-md bg-primary px-3 py-2 text-xs font-semibold text-primary-foreground hover:bg-primary/90">
              View matches <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />
            </Link>
            <Link to="/job-pulse" onClick={() => setOpen(false)} className="inline-flex items-center justify-center rounded-md border border-border px-3 py-2 text-xs font-semibold hover:bg-muted">
              Market trends
            </Link>
          </div>
        </section>
      )}
      <button
        type="button"
        onClick={() => setOpen(!open)}
        aria-expanded={open}
        aria-controls="job-pulse-widget"
        className={cn("relative flex items-center gap-3 rounded-full bg-brand-ink py-2 pl-2 pr-4 text-left text-white shadow-lg transition-transform hover:-translate-y-0.5 dark:bg-card dark:text-foreground dark:ring-1 dark:ring-border")}
      >
        <span className="flex h-9 w-9 items-center justify-center rounded-full bg-brand-blue">
          <Zap className="h-4 w-4 text-white" aria-hidden="true" />
        </span>
        <span>
          <span className="block text-sm font-semibold leading-tight">Job Pulse</span>
          <span className="block text-xs opacity-75">{newCount > 0 ? `${newCount} new ${newCount === 1 ? "job" : "jobs"}` : `${list.length} ${list.length === 1 ? "match" : "matches"}`}</span>
        </span>
        {newCount > 0 && (
          <span className="absolute -right-1 -top-1 flex h-5 min-w-5 items-center justify-center rounded-full bg-destructive px-1 text-[10px] font-bold text-white" aria-hidden="true">
            {newCount}
          </span>
        )}
      </button>
    </div>
    </>
  );
}

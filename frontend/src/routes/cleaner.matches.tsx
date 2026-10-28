import { useId, useState } from "react";
import { createFileRoute, Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CheckCircle2, ChevronDown, Loader2, MapPin, Send, Sparkles } from "lucide-react";
import { PortalTitle } from "@/components/jobira/portal-shell";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { applicationsApi, matchScoreApi, type MatchedJob } from "@/lib/api";
import { classifyApiError, errorMessage } from "@/lib/api-errors";
import { cn } from "@/lib/utils";

export const Route = createFileRoute("/cleaner/matches")({
  head: () => ({
    meta: [
      { title: "Matched Jobs | Jobira" },
      { name: "description", content: "Jobs ranked for you by service fit and distance." },
    ],
  }),
  component: CleanerMatchesPage,
});

function CleanerMatchesPage() {
  const matchesQuery = useQuery({
    queryKey: ["match-score", "mine"],
    queryFn: () => matchScoreApi.getMyJobMatches(),
  });

  const myApplicationsQuery = useQuery({
    queryKey: ["applications", "mine"],
    queryFn: async () => (await applicationsApi.listMine()) ?? [],
  });

  const appliedJobIds = new Set((myApplicationsQuery.data ?? []).map((a) => a.job_id));
  const matches = matchesQuery.data?.matches ?? [];

  return (
    <>
      <PortalTitle
        title="Matched jobs"
        description="Open jobs ranked for you by how well they fit your services and location."
        action={
          <Button asChild variant="outline">
            <Link to="/jobs">Browse all jobs</Link>
          </Button>
        }
      />

      {matchesQuery.isLoading ? (
        <StatePanel kind="loading" title="Finding jobs for you…" />
      ) : matchesQuery.isError ? (
        <ErrorState error={matchesQuery.error} onRetry={() => void matchesQuery.refetch()} />
      ) : matches.length === 0 ? (
        <StatePanel
          kind="empty"
          title="No matched jobs right now"
          message="Add your services and postcode area to your profile so we can match you with nearby jobs."
          action={
            <Button asChild size="sm" variant="outline">
              <Link to="/cleaner/profile">Update profile</Link>
            </Button>
          }
        />
      ) : (
        <ol className="space-y-3">
          {matches.map((job) => (
            <MatchedJobCard key={job.job_id} job={job} applied={appliedJobIds.has(job.job_id)} />
          ))}
        </ol>
      )}
    </>
  );
}

function MatchedJobCard({ job, applied }: { job: MatchedJob; applied: boolean }) {
  const queryClient = useQueryClient();
  const [expanded, setExpanded] = useState(false);
  const [applying, setApplying] = useState(false);
  const [coverMessage, setCoverMessage] = useState("");
  const [proposedRate, setProposedRate] = useState(job.budget);
  const [formError, setFormError] = useState<string | null>(null);
  const detailsId = useId();

  const applyMutation = useMutation({
    mutationFn: () =>
      applicationsApi.apply(job.job_id, {
        cover_message: coverMessage.trim(),
        proposed_rate: Math.max(0, Math.round(proposedRate)),
      }),
    onSuccess: () => {
      setApplying(false);
      void queryClient.invalidateQueries({ queryKey: ["applications"] });
    },
    onError: (err) =>
      setFormError(
        classifyApiError(err) === "limit"
          ? "You've used today's free applications. Upgrade your plan to keep applying."
          : errorMessage(err, "Could not submit your application."),
      ),
  });

  const handleApply = (e: React.FormEvent) => {
    e.preventDefault();
    if (!coverMessage.trim()) {
      setFormError("Write a short message introducing yourself.");
      return;
    }
    setFormError(null);
    applyMutation.mutate();
  };

  return (
    <li className="dashboard-card p-5">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-xs font-bold text-muted-foreground">#{job.rank}</span>
            <h2 className="font-display font-semibold">{job.title}</h2>
            <span className="rounded-sm bg-primary/10 px-2 py-0.5 text-xs font-semibold text-primary">
              {job.match_score}% · {job.match_label}
            </span>
          </div>
          <p className="mt-1 text-xs text-muted-foreground">
            <MapPin className="mr-1 inline h-3 w-3" aria-hidden="true" />
            {job.location} ·{" "}
            {job.distance_miles != null ? `${job.distance_miles.toFixed(1)} mi away` : "Distance unknown"} · {job.job_type} · Budget £
            {job.budget}
          </p>
          <p className="mt-2 line-clamp-2 text-xs leading-5 text-muted-foreground">{job.description}</p>
        </div>

        <div className="shrink-0">
          {applied || applyMutation.isSuccess ? (
            <span className="inline-flex items-center gap-1 rounded-md bg-soft-green px-3 py-2 text-xs font-semibold text-brand-leaf">
              <CheckCircle2 className="h-4 w-4" aria-hidden="true" />
              Applied
            </span>
          ) : (
            <Button size="sm" onClick={() => setApplying((v) => !v)} aria-expanded={applying}>
              <Send className="h-4 w-4" />
              Apply
            </Button>
          )}
        </div>
      </div>

      <button
        type="button"
        className="mt-3 inline-flex items-center gap-1 text-xs font-semibold text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        aria-expanded={expanded}
        aria-controls={detailsId}
        onClick={() => setExpanded((v) => !v)}
      >
        <ChevronDown className={cn("h-3.5 w-3.5 transition-transform", expanded && "rotate-180")} aria-hidden="true" />
        Why you're seeing this
      </button>

      {expanded && (
        <div id={detailsId} className="mt-3 grid gap-4 border-t border-border pt-3 sm:grid-cols-[180px_1fr]">
          <dl className="grid grid-cols-2 gap-x-3 gap-y-1 self-start text-xs">
            <dt className="text-muted-foreground">Service fit</dt>
            <dd className="text-right font-semibold">{job.breakdown.service_fit}</dd>
            <dt className="text-muted-foreground">Location</dt>
            <dd className="text-right font-semibold">{job.breakdown.location}</dd>
          </dl>
          {(job.why_youre_seeing_this ?? []).length > 0 ? (
            <ul className="space-y-1 text-xs">
              {(job.why_youre_seeing_this ?? []).map((reason) => (
                <li key={reason.code} className="flex gap-2">
                  <Sparkles className="mt-0.5 h-3 w-3 shrink-0 text-primary" aria-hidden="true" />
                  <span>
                    <strong>{reason.label}:</strong> <span className="text-muted-foreground">{reason.message}</span>
                  </span>
                </li>
              ))}
            </ul>
          ) : (
            <p className="text-xs text-muted-foreground">No extra detail for this match.</p>
          )}
        </div>
      )}

      {applying && !applied && (
        <form onSubmit={handleApply} className="mt-4 space-y-3 border-t border-border pt-4">
          {formError && (
            <p role="alert" className="rounded-md border border-destructive/30 bg-destructive/10 p-3 text-xs font-medium text-destructive">
              {formError}
            </p>
          )}
          <div>
            <label htmlFor={`cover-${job.job_id}`} className="text-xs font-semibold text-muted-foreground">
              Message to the client
            </label>
            <Textarea
              id={`cover-${job.job_id}`}
              className="mt-1.5 min-h-[90px] text-xs"
              value={coverMessage}
              onChange={(e) => setCoverMessage(e.target.value)}
              placeholder="Introduce yourself and say why you're a good fit…"
            />
          </div>
          <div className="flex flex-wrap items-end gap-3">
            <div>
              <label htmlFor={`rate-${job.job_id}`} className="text-xs font-semibold text-muted-foreground">
                Your proposed rate (£)
              </label>
              <Input
                id={`rate-${job.job_id}`}
                type="number"
                min={0}
                step={1}
                className="mt-1.5 w-32 text-xs"
                value={proposedRate}
                onChange={(e) => setProposedRate(Number(e.target.value))}
              />
            </div>
            <Button type="submit" size="sm" disabled={applyMutation.isPending}>
              {applyMutation.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
              Send application
            </Button>
            <Button type="button" size="sm" variant="ghost" onClick={() => setApplying(false)}>
              Cancel
            </Button>
          </div>
        </form>
      )}
    </li>
  );
}

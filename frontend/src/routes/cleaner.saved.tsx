import { createFileRoute, Link } from "@tanstack/react-router";
import { useMutation, useQueries, useQueryClient } from "@tanstack/react-query";
import { Loader2, MapPin, Trash2 } from "lucide-react";
import { PortalTitle } from "@/components/jobira/portal-shell";
import { JobPulseBadge } from "@/components/jobira/engagement";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { Button } from "@/components/ui/button";
import { jobsApi, savedJobsApi, type SavedJobItem } from "@/lib/api";
import { errorMessage, isApiErrorStatus } from "@/lib/api-errors";
import { formatDateTime } from "@/lib/bookings";
import { useSavedJobs } from "@/lib/engagement";
import { jobCategory } from "@/lib/job-pulse";

export const Route = createFileRoute("/cleaner/saved")({
  head: () => ({ meta: [{ title: "Saved jobs | Jobira" }, { name: "description", content: "Jobs you've saved to come back to." }] }),
  component: SavedJobsPage,
});

function SavedJobsPage() {
  const saved = useSavedJobs();
  const list = saved.data ?? [];

  return (
    <>
      <PortalTitle
        title="Saved jobs"
        description="Jobs you've bookmarked. Apply before they fill up."
        action={
          <Button asChild variant="outline">
            <Link to="/jobs">Find jobs</Link>
          </Button>
        }
      />
      {saved.isLoading ? (
        <StatePanel kind="loading" title="Loading saved jobs…" />
      ) : saved.isError ? (
        <ErrorState error={saved.error} onRetry={() => void saved.refetch()} />
      ) : list.length === 0 ? (
        <StatePanel
          kind="empty"
          title="No saved jobs"
          message="Use Save on any job to keep it here."
          action={
            <Button asChild size="sm">
              <Link to="/cleaner/matches">See matched jobs</Link>
            </Button>
          }
        />
      ) : (
        <SavedJobsList items={list} />
      )}
    </>
  );
}

function SavedJobsList({ items }: { items: SavedJobItem[] }) {
  const queryClient = useQueryClient();
  // Saved jobs only carry the job ID, so each job is looked up.
  const jobs = useQueries({
    queries: items.map((item) => ({
      queryKey: ["jobs", item.job_id],
      queryFn: () => jobsApi.getById(item.job_id),
      retry: false,
    })),
  });

  const remove = useMutation({
    mutationFn: (jobId: number) => savedJobsApi.delete(jobId),
    onSettled: () => void queryClient.invalidateQueries({ queryKey: ["saved-jobs"] }),
  });

  return (
    <>
      {remove.isError && <p role="alert" className="mb-3 text-sm text-destructive">{errorMessage(remove.error, "Could not remove the job.")}</p>}
      <ul className="dashboard-card divide-y divide-border">
        {items.map((item, index) => {
          const query = jobs[index];
          const job = query?.data;
          const removing = remove.isPending && remove.variables === item.job_id;

          return (
            <li key={item.id} className="flex flex-wrap items-start justify-between gap-3 p-4">
              <div className="min-w-0">
                {query?.isLoading ? (
                  <p className="text-sm text-muted-foreground">Loading job #{item.job_id}…</p>
                ) : job ? (
                  <>
                    <p className="font-display font-semibold">{job.title}</p>
                    <p className="mt-0.5 text-xs text-muted-foreground">
                      <MapPin className="mr-1 inline h-3 w-3" aria-hidden="true" />
                      {job.location} · {jobCategory(job.job_type)} · Budget £{job.budget}
                      {job.status !== "open" && <span className="ml-1 font-semibold text-warning">· No longer open</span>}
                    </p>
                    {job.status === "open" && (
                      <div className="mt-1.5">
                        <JobPulseBadge jobId={job.id} />
                      </div>
                    )}
                  </>
                ) : (
                  <p className="text-sm text-muted-foreground">
                    Job #{item.job_id} {isApiErrorStatus(query?.error, 404) ? "has been removed." : "couldn't be loaded."}
                  </p>
                )}
                <p className="mt-1 text-[11px] text-muted-foreground">Saved {formatDateTime(item.created_at)}</p>
              </div>
              <div className="flex flex-wrap gap-2">
                {job?.status === "open" && (
                  <Button size="sm" asChild>
                    <Link to="/jobs">Apply</Link>
                  </Button>
                )}
                <Button
                  size="sm"
                  variant="ghost"
                  className="text-destructive hover:text-destructive"
                  disabled={remove.isPending}
                  onClick={() => remove.mutate(item.job_id)}
                  aria-label={`Remove ${job?.title ?? `job #${item.job_id}`} from saved jobs`}
                >
                  {removing ? <Loader2 className="h-4 w-4 animate-spin" /> : <Trash2 className="h-4 w-4" />}
                  Remove
                </Button>
              </div>
            </li>
          );
        })}
      </ul>
    </>
  );
}

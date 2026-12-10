import { useDeferredValue, useId, useState } from "react";
import { createFileRoute } from "@tanstack/react-router";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { PortalTitle } from "@/components/jobira/portal-shell";
import { Notice, selectClassName, type NoticeValue } from "@/components/jobira/dialog";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { DataTable, Pager, SearchField, StatusPill } from "@/components/jobira/trust";
import { formatDate } from "@/lib/trust";
import { CalendarDays, CheckCircle2, FileText, MapPin, PauseCircle, UserRound, X, XCircle } from "lucide-react";
import { StatGrid, StatTile } from "@/components/jobira/insights";
import { JobPulseCard } from "@/components/jobira/engagement";
import { jobCategory } from "@/lib/job-pulse";
import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { adminApi, jobsApi, type Job } from "@/lib/api";
import { errorMessage } from "@/lib/api-errors";

export const Route = createFileRoute("/admin/jobs")({
  head: () => ({ meta: [{ title: "Jobs | Jobira Admin" }, { name: "description", content: "Manage every job listing across Jobira." }] }),
  component: AdminJobsPage,
});

const PAGE_SIZE = 25;

// jobs.isAllowedStatusTransition
const nextStatuses: Record<string, ("open" | "paused" | "closed")[]> = {
  open: ["paused", "closed"],
  paused: ["open", "closed"],
};

const statusAction: Record<string, string> = { open: "Reopen", paused: "Pause", closed: "Close" };

function AdminJobsPage() {
  const queryClient = useQueryClient();
  const statusId = useId();
  const listingId = useId();
  const [search, setSearch] = useState("");
  const [status, setStatus] = useState("");
  const [listingType, setListingType] = useState("");
  const [offset, setOffset] = useState(0);
  const [notice, setNotice] = useState<NoticeValue | null>(null);
  const [selectedId, setSelectedId] = useState<number | null>(null);
  const deferredSearch = useDeferredValue(search.trim());

  const filters = { search: deferredSearch, status, listing_type: listingType, limit: PAGE_SIZE, offset };
  const jobs = useQuery({ queryKey: ["admin", "jobs", filters], queryFn: () => adminApi.listJobs(filters), placeholderData: keepPreviousData });

  const changeStatus = useMutation({
    mutationFn: ({ job, next }: { job: Job; next: "open" | "paused" | "closed" }) => jobsApi.changeStatus(job.id, next),
    onSuccess: (job) => {
      void queryClient.invalidateQueries({ queryKey: ["admin", "jobs"] });
      setNotice({ tone: "success", text: `“${job.title}” is now ${job.status}.` });
    },
    onError: (error) => setNotice({ tone: "error", text: errorMessage(error, "Could not change the job status.") }),
  });

  return (
    <>
      <PortalTitle title="Jobs" description="Every job on Jobira. Pause or close a listing that breaks the rules; the client keeps it in their history." />

      <JobCounts onPick={(value) => {
        setStatus(value);
        setOffset(0);
      }} />

      <section className="dashboard-card grid gap-3 p-3 md:grid-cols-[1.5fr_1fr_1fr]">
        <SearchField
          label="Search jobs"
          value={search}
          onChange={(value) => {
            setSearch(value);
            setOffset(0);
          }}
          placeholder="Title, description or location"
        />
        <label htmlFor={statusId} className="sr-only">
          Status
        </label>
        <select
          id={statusId}
          className={selectClassName}
          value={status}
          onChange={(e) => {
            setStatus(e.target.value);
            setOffset(0);
          }}
        >
          <option value="">All statuses</option>
          <option value="open">Open</option>
          <option value="paused">Paused</option>
          <option value="closed">Closed</option>
        </select>
        <label htmlFor={listingId} className="sr-only">
          Listing type
        </label>
        <select
          id={listingId}
          className={selectClassName}
          value={listingType}
          onChange={(e) => {
            setListingType(e.target.value);
            setOffset(0);
          }}
        >
          <option value="">All listing types</option>
          <option value="job">Jobs</option>
          <option value="shift">Shifts</option>
        </select>
      </section>

      {notice && <Notice notice={notice} onDismiss={() => setNotice(null)} />}

      <div className="mt-4 grid gap-4 xl:grid-cols-[minmax(0,1fr)_20rem]">
      <section className="dashboard-card min-w-0">
        {jobs.isLoading ? (
          <div className="p-4">
            <StatePanel kind="loading" title="Loading jobs…" />
          </div>
        ) : jobs.isError ? (
          <div className="p-4">
            <ErrorState error={jobs.error} onRetry={() => void jobs.refetch()} />
          </div>
        ) : (jobs.data?.jobs ?? []).length === 0 ? (
          <div className="p-4">
            <StatePanel kind="empty" title="No jobs match" message="Try a different search or clear the filters." />
          </div>
        ) : (
          <>
            <DataTable
              caption="Jobs"
              head={
                <tr>
                  <th scope="col" className="px-4 py-3">Job</th>
                  <th scope="col">Client</th>
                  <th scope="col">Type</th>
                  <th scope="col">Budget</th>
                  <th scope="col">Status</th>
                  <th scope="col">Posted</th>
                  <th scope="col" className="pr-4 text-right">Actions</th>
                </tr>
              }
            >
              {(jobs.data?.jobs ?? []).map((job) => (
                <tr key={job.id} className={cn("cursor-pointer border-t border-border align-top hover:bg-muted/40", selectedId === job.id && "bg-soft-green/40")} onClick={() => setSelectedId(job.id)}>
                  <td className="max-w-xs px-4 py-3">
                    <button type="button" onClick={() => setSelectedId(job.id)} className="text-left font-semibold hover:underline">
                      {job.title}
                    </button>
                    <p className="text-muted-foreground">
                      #{job.id} · {job.location}
                    </p>
                  </td>
                  <td className="py-3">
                    #{job.client_id}
                    {job.company_id ? ` · company #${job.company_id}` : ""}
                  </td>
                  <td className="py-3">
                    <span className="rounded-full bg-secondary px-2 py-0.5 text-xs font-semibold">{jobCategory(job.job_type)}</span>
                    <span className="block text-muted-foreground">{job.listing_type}</span>
                  </td>
                  <td className="py-3">£{job.budget}</td>
                  <td className="py-3">
                    <StatusPill status={job.status} />
                  </td>
                  <td className="py-3">{formatDate(job.created_at)}</td>
                  <td className="py-3 pr-4 text-right">
                    <div className="flex justify-end gap-1">
                      {(nextStatuses[job.status] ?? []).map((next) => (
                        <Button
                          key={next}
                          size="sm"
                          variant="outline"
                          className={next === "closed" ? "text-destructive" : undefined}
                          onClick={(e) => {
                            e.stopPropagation();
                            changeStatus.mutate({ job, next });
                          }}
                          disabled={changeStatus.isPending}
                        >
                          {statusAction[next]}
                        </Button>
                      ))}
                    </div>
                  </td>
                </tr>
              ))}
            </DataTable>
            <Pager total={jobs.data?.total ?? 0} limit={PAGE_SIZE} offset={offset} onChange={setOffset} />
          </>
        )}
      </section>
      <JobPanel
        job={(jobs.data?.jobs ?? []).find((j) => j.id === selectedId) ?? null}
        onClose={() => setSelectedId(null)}
        onChangeStatus={(job, next) => changeStatus.mutate({ job, next })}
        busy={changeStatus.isPending}
      />
      </div>
    </>
  );
}

const countTiles = [
  { status: "", label: "Total jobs", icon: FileText, tone: "blue" },
  { status: "open", label: "Open", icon: CheckCircle2, tone: "green" },
  { status: "paused", label: "Paused", icon: PauseCircle, tone: "orange" },
  { status: "closed", label: "Closed", icon: XCircle, tone: "violet" },
] as const;

// Each count is the total of a one-row filtered list. The admin filter only
// accepts open, paused and closed, so jobs awaiting payment have no tile yet.
function JobCounts({ onPick }: { onPick: (status: string) => void }) {
  const counts = useQuery({
    queryKey: ["admin", "jobs", "counts"],
    queryFn: async () => Object.fromEntries(await Promise.all(countTiles.map(async (t) => [t.status, (await adminApi.listJobs({ status: t.status, limit: 1 })).total] as const))),
  });
  return (
    <StatGrid columns={4}>
      {countTiles.map((tile) => (
        <button key={tile.label} type="button" onClick={() => onPick(tile.status)} className="text-left">
          <StatTile icon={tile.icon} value={counts.data ? (counts.data[tile.status] ?? 0).toLocaleString("en-GB") : "…"} label={tile.label} tone={tile.tone} />
        </button>
      ))}
    </StatGrid>
  );
}

function JobPanel({ job, onClose, onChangeStatus, busy }: { job: Job | null; onClose: () => void; onChangeStatus: (job: Job, next: "open" | "paused" | "closed") => void; busy: boolean }) {
  if (!job) {
    return (
      <aside className="dashboard-card hidden h-fit p-5 text-sm text-muted-foreground xl:block">
        <FileText className="mb-2 h-5 w-5" aria-hidden="true" />
        Select a job to see its details.
      </aside>
    );
  }
  return (
    <aside className="dashboard-card h-fit p-5 xl:sticky xl:top-24" aria-label={`${job.title} details`}>
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0">
          <p className="flex flex-wrap items-center gap-2">
            <StatusPill status={job.status} />
            <span className="text-xs text-muted-foreground">#{job.id}</span>
          </p>
          <h2 className="mt-1 font-display text-lg font-semibold">{job.title}</h2>
        </div>
        <Button variant="ghost" size="icon" onClick={onClose} aria-label="Close details">
          <X />
        </Button>
      </div>
      <ul className="mt-3 space-y-1.5 text-sm">
        <li className="flex items-center gap-2">
          <MapPin className="h-4 w-4 text-muted-foreground" aria-hidden="true" />
          {job.location}
        </li>
        <li className="flex items-center gap-2">
          <CalendarDays className="h-4 w-4 text-muted-foreground" aria-hidden="true" />
          Posted {formatDate(job.created_at)}
        </li>
        <li className="flex items-center gap-2">
          <UserRound className="h-4 w-4 text-muted-foreground" aria-hidden="true" />
          Client #{job.client_id}
          {job.company_id ? ` · company #${job.company_id}` : ""}
        </li>
      </ul>
      <p className="mt-3 flex flex-wrap gap-2 text-xs">
        <span className="rounded-full bg-secondary px-2 py-0.5 font-semibold">{jobCategory(job.job_type)}</span>
        <span className="rounded-full bg-secondary px-2 py-0.5 font-semibold">£{job.budget}</span>
        <span className="rounded-full bg-secondary px-2 py-0.5 font-semibold capitalize">{job.listing_type}</span>
      </p>
      {job.description && <p className="mt-3 whitespace-pre-line text-sm text-muted-foreground">{job.description}</p>}
      <div className="mt-4">
        <JobPulseCard jobId={job.id} />
      </div>
      {(nextStatuses[job.status] ?? []).length > 0 && (
        <div className="mt-4 grid gap-2">
          {(nextStatuses[job.status] ?? []).map((next) => (
            <Button key={next} variant="outline" className={next === "closed" ? "text-destructive" : undefined} onClick={() => onChangeStatus(job, next)} disabled={busy}>
              {statusAction[next]} job
            </Button>
          ))}
        </div>
      )}
    </aside>
  );
}

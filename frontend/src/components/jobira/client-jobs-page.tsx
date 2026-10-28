import { useEffect, useId, useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Award,
  CalendarDays,
  CheckCircle2,
  ChevronDown,
  Copy,
  Loader2,
  MapPin,
  Pause,
  Pencil,
  Play,
  Plus,
  Search,
  Trash2,
  Users,
  X,
  XCircle,
} from "lucide-react";
import { MetricGrid, PortalTitle } from "./portal-shell";
import { ErrorState, StatePanel } from "./state-panel";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import {
  applicationsApi,
  jobsApi,
  matchScoreApi,
  topOffersApi,
  type Application,
  type ApplicationStatus,
  type CleanerMatch,
  type Job,
  type RankedOffer,
} from "@/lib/api";
import { errorMessage } from "@/lib/api-errors";
import { cn } from "@/lib/utils";

const jobStatusLabels: Record<string, { label: string; tone: string }> = {
  open: { label: "Open", tone: "bg-soft-green text-brand-leaf" },
  paused: { label: "Paused", tone: "bg-warning/15 text-warning" },
  closed: { label: "Closed", tone: "bg-secondary text-muted-foreground" },
  pending_payment: { label: "Payment pending", tone: "bg-warning/15 text-warning" },
};

const tabs = [
  { value: "all", label: "All" },
  { value: "open", label: "Open" },
  { value: "paused", label: "Paused" },
  { value: "closed", label: "Closed" },
  { value: "pending_payment", label: "Payment pending" },
] as const;

type Tab = (typeof tabs)[number]["value"];

export function ClientJobsPage() {
  const queryClient = useQueryClient();
  const [tab, setTab] = useState<Tab>("all");
  const [search, setSearch] = useState("");
  const [applicantsJob, setApplicantsJob] = useState<Job | null>(null);
  const [editingJob, setEditingJob] = useState<Job | null>(null);
  const [notice, setNotice] = useState<{ tone: "success" | "error"; text: string } | null>(null);

  const jobsQuery = useQuery({
    queryKey: ["client", "jobs"],
    queryFn: async () => (await jobsApi.listMine()) ?? [],
  });

  const refreshJobs = () => void queryClient.invalidateQueries({ queryKey: ["client", "jobs"] });

  const statusMutation = useMutation({
    mutationFn: ({ id, status }: { id: number; status: "open" | "paused" | "closed" }) => jobsApi.changeStatus(id, status),
    onSuccess: (job) => {
      setNotice({ tone: "success", text: `"${job.title}" is now ${jobStatusLabels[job.status]?.label.toLowerCase() ?? job.status}.` });
      refreshJobs();
    },
    onError: (err) => setNotice({ tone: "error", text: errorMessage(err, "Could not change the job status.") }),
  });

  const duplicateMutation = useMutation({
    mutationFn: (id: number) => jobsApi.duplicate(id),
    onSuccess: (job) => {
      setNotice({
        tone: "success",
        text:
          job.status === "pending_payment"
            ? `Copy of "${job.title}" created. It will be published once payment is complete.`
            : `Copy of "${job.title}" posted.`,
      });
      refreshJobs();
    },
    onError: (err) => setNotice({ tone: "error", text: errorMessage(err, "Could not duplicate the job.") }),
  });

  const deleteMutation = useMutation({
    mutationFn: (job: Job) => jobsApi.delete(job.id),
    onSuccess: (_, job) => {
      setNotice({ tone: "success", text: `"${job.title}" deleted.` });
      refreshJobs();
    },
    onError: (err) => setNotice({ tone: "error", text: errorMessage(err, "Could not delete the job.") }),
  });

  const allJobs = jobsQuery.data ?? [];
  const term = search.trim().toLowerCase();
  const filtered = allJobs.filter(
    (job) =>
      (tab === "all" || job.status === tab) &&
      (term === "" || job.title.toLowerCase().includes(term) || job.location.toLowerCase().includes(term)),
  );
  const count = (status: string) => allJobs.filter((job) => job.status === status).length;

  const handleDelete = (job: Job) => {
    if (window.confirm(`Delete "${job.title}"? This can't be undone.`)) deleteMutation.mutate(job);
  };

  return (
    <>
      <PortalTitle
        title="My jobs"
        description="Manage your listings, review applicants and track their progress."
        action={
          <Button asChild>
            <Link to="/client/post-job">
              <Plus />
              Post a job
            </Link>
          </Button>
        }
      />

      {jobsQuery.isSuccess && (
        <MetricGrid
          items={[
            { label: "Total jobs", value: String(allJobs.length), note: "All time", icon: CheckCircle2, tone: "blue" },
            { label: "Open", value: String(count("open")), note: "Accepting applicants", icon: Users },
            { label: "Paused", value: String(count("paused")), note: "Hidden from search", icon: Pause, tone: "orange" },
            { label: "Closed", value: String(count("closed")), note: "No longer hiring", icon: CalendarDays, tone: "violet" },
          ]}
        />
      )}

      {notice && (
        <div
          role={notice.tone === "error" ? "alert" : "status"}
          className={cn(
            "mt-4 flex items-start justify-between gap-3 rounded-lg border p-4 text-sm font-medium",
            notice.tone === "error"
              ? "border-destructive/30 bg-destructive/10 text-destructive"
              : "border-primary/20 bg-primary/10 text-primary",
          )}
        >
          <span>{notice.text}</span>
          <button type="button" onClick={() => setNotice(null)} aria-label="Dismiss message">
            <X className="h-4 w-4" />
          </button>
        </div>
      )}

      <section className="dashboard-card mt-4">
        <header className="flex flex-wrap items-center justify-between gap-3 border-b border-border p-4">
          <div className="flex flex-wrap gap-2" role="tablist" aria-label="Filter jobs by status">
            {tabs.map((item) => (
              <Button
                key={item.value}
                size="sm"
                role="tab"
                aria-selected={tab === item.value}
                variant={tab === item.value ? "secondary" : "ghost"}
                onClick={() => setTab(item.value)}
              >
                {item.label}
              </Button>
            ))}
          </div>
          <label className="relative w-full sm:w-auto">
            <span className="sr-only">Search jobs</span>
            <Search className="absolute left-3 top-2.5 h-4 w-4 text-muted-foreground" aria-hidden="true" />
            <Input className="pl-9" placeholder="Search jobs…" value={search} onChange={(e) => setSearch(e.target.value)} />
          </label>
        </header>

        <div className="p-4">
          {jobsQuery.isLoading ? (
            <StatePanel kind="loading" title="Loading your jobs…" />
          ) : jobsQuery.isError ? (
            <ErrorState error={jobsQuery.error} onRetry={() => void jobsQuery.refetch()} />
          ) : allJobs.length === 0 ? (
            <StatePanel
              kind="empty"
              title="You haven't posted a job yet"
              message="Post a job and local cleaners will start applying."
              action={
                <Button asChild size="sm">
                  <Link to="/client/post-job">Post a job</Link>
                </Button>
              }
            />
          ) : filtered.length === 0 ? (
            <StatePanel kind="empty" compact title="No jobs match these filters" />
          ) : (
            <ul className="divide-y divide-border">
              {filtered.map((job) => (
                <JobRow
                  key={job.id}
                  job={job}
                  busy={statusMutation.isPending || duplicateMutation.isPending || deleteMutation.isPending}
                  onApplicants={() => setApplicantsJob(job)}
                  onEdit={() => setEditingJob(job)}
                  onStatus={(status) => statusMutation.mutate({ id: job.id, status })}
                  onDuplicate={() => duplicateMutation.mutate(job.id)}
                  onDelete={() => handleDelete(job)}
                />
              ))}
            </ul>
          )}
        </div>
      </section>

      {applicantsJob && <ApplicantsDialog job={applicantsJob} onClose={() => setApplicantsJob(null)} />}
      {editingJob && (
        <EditJobDialog
          job={editingJob}
          onClose={() => setEditingJob(null)}
          onSaved={(job) => {
            setEditingJob(null);
            setNotice({ tone: "success", text: `"${job.title}" updated.` });
            refreshJobs();
          }}
        />
      )}
    </>
  );
}

function JobRow({
  job,
  busy,
  onApplicants,
  onEdit,
  onStatus,
  onDuplicate,
  onDelete,
}: {
  job: Job;
  busy: boolean;
  onApplicants: () => void;
  onEdit: () => void;
  onStatus: (status: "open" | "paused" | "closed") => void;
  onDuplicate: () => void;
  onDelete: () => void;
}) {
  const status = jobStatusLabels[job.status] ?? { label: job.status, tone: "bg-secondary text-muted-foreground" };
  const canManageStatus = job.status === "open" || job.status === "paused";

  return (
    <li className="grid gap-4 py-4 md:grid-cols-[1fr_auto] md:items-center">
      <div className="min-w-0">
        <div className="flex flex-wrap items-center gap-2">
          <h2 className="font-display font-semibold">{job.title}</h2>
          <span className={cn("rounded-sm px-2 py-0.5 text-xs font-semibold", status.tone)}>{status.label}</span>
        </div>
        <p className="mt-1 text-xs text-muted-foreground">
          <MapPin className="mr-1 inline h-3 w-3" aria-hidden="true" />
          {job.location} · {job.job_type} · Budget £{job.budget}
        </p>
        {job.status === "pending_payment" && (
          <p className="mt-1 text-xs text-warning">Not published yet. It goes live once the posting fee is paid.</p>
        )}
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <Button size="sm" variant="outline" onClick={onApplicants} disabled={job.status === "pending_payment"}>
          <Users className="h-4 w-4" />
          Applicants
        </Button>
        <Button size="sm" variant="ghost" onClick={onEdit} aria-label={`Edit ${job.title}`}>
          <Pencil className="h-4 w-4" />
        </Button>
        {job.status === "open" && (
          <Button size="sm" variant="ghost" onClick={() => onStatus("paused")} disabled={busy}>
            <Pause className="h-4 w-4" />
            Pause
          </Button>
        )}
        {job.status === "paused" && (
          <Button size="sm" variant="ghost" onClick={() => onStatus("open")} disabled={busy}>
            <Play className="h-4 w-4" />
            Reopen
          </Button>
        )}
        {canManageStatus && (
          <Button size="sm" variant="ghost" onClick={() => onStatus("closed")} disabled={busy}>
            <XCircle className="h-4 w-4" />
            Close
          </Button>
        )}
        <Button size="sm" variant="ghost" onClick={onDuplicate} disabled={busy} aria-label={`Repost ${job.title} as a new job`}>
          <Copy className="h-4 w-4" />
          Repost
        </Button>
        <Button
          size="sm"
          variant="ghost"
          onClick={onDelete}
          disabled={busy}
          className="text-destructive hover:text-destructive"
          aria-label={`Delete ${job.title}`}
        >
          <Trash2 className="h-4 w-4" />
        </Button>
      </div>
    </li>
  );
}

function Dialog({ title, kicker, onClose, children, footer }: { title: string; kicker?: string; onClose: () => void; children: ReactNode; footer?: ReactNode }) {
  const titleId = useId();

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4 backdrop-blur-sm" onClick={onClose}>
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        className="flex max-h-[90vh] w-full max-w-2xl flex-col rounded-xl border border-border bg-card shadow-2xl"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-start justify-between gap-3 border-b border-border p-5 sm:p-6">
          <div className="min-w-0">
            {kicker && <p className="section-kicker">{kicker}</p>}
            <h3 id={titleId} className="mt-1 font-display text-xl font-bold">
              {title}
            </h3>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded p-1 text-muted-foreground hover:bg-muted hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            aria-label="Close dialog"
            autoFocus
          >
            <X className="h-5 w-5" />
          </button>
        </div>
        <div className="min-h-0 flex-1 overflow-y-auto p-5 sm:p-6">{children}</div>
        {footer && <div className="flex justify-end gap-2 border-t border-border p-4">{footer}</div>}
      </div>
    </div>
  );
}

function EditJobDialog({ job, onClose, onSaved }: { job: Job; onClose: () => void; onSaved: (job: Job) => void }) {
  const [title, setTitle] = useState(job.title);
  const [description, setDescription] = useState(job.description);
  const [location, setLocation] = useState(job.location);
  const [jobType, setJobType] = useState(job.job_type);
  const [budget, setBudget] = useState(job.budget);
  const [error, setError] = useState<string | null>(null);

  const saveMutation = useMutation({
    mutationFn: () =>
      jobsApi.update(job.id, {
        title: title.trim(),
        description: description.trim(),
        location: location.trim(),
        job_type: jobType.trim(),
        listing_type: job.listing_type,
        budget: Math.max(0, Math.round(budget)),
      }),
    onSuccess: onSaved,
    onError: (err) => setError(errorMessage(err, "Could not save the job.")),
  });

  const handleSave = () => {
    if (!title.trim() || !description.trim() || !location.trim() || !jobType.trim()) {
      setError("Title, description, location and job type are required.");
      return;
    }
    setError(null);
    saveMutation.mutate();
  };

  return (
    <Dialog
      kicker="Edit job"
      title={job.title}
      onClose={onClose}
      footer={
        <>
          <Button variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button onClick={handleSave} disabled={saveMutation.isPending}>
            {saveMutation.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
            Save changes
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        {error && (
          <p role="alert" className="rounded-md border border-destructive/30 bg-destructive/10 p-3 text-xs font-medium text-destructive">
            {error}
          </p>
        )}
        <FormField id="edit-title" label="Title">
          <Input id="edit-title" value={title} onChange={(e) => setTitle(e.target.value)} />
        </FormField>
        <FormField id="edit-description" label="Description">
          <Textarea id="edit-description" className="min-h-[100px]" value={description} onChange={(e) => setDescription(e.target.value)} />
        </FormField>
        <FormField
          id="edit-location"
          label="Location"
          hint="Include the UK postcode (for example “Flat 2, M1 1AE”) so nearby cleaners can be matched by distance."
        >
          <Input id="edit-location" value={location} onChange={(e) => setLocation(e.target.value)} />
        </FormField>
        <div className="grid gap-4 sm:grid-cols-2">
          <FormField id="edit-type" label="Job type">
            <Input id="edit-type" value={jobType} onChange={(e) => setJobType(e.target.value)} />
          </FormField>
          <FormField id="edit-budget" label="Budget (£, whole pounds)">
            <Input id="edit-budget" type="number" min={0} step={1} value={budget} onChange={(e) => setBudget(Number(e.target.value))} />
          </FormField>
        </div>
      </div>
    </Dialog>
  );
}

function FormField({ id, label, hint, children }: { id: string; label: string; hint?: string; children: ReactNode }) {
  return (
    <div>
      <label htmlFor={id} className="text-xs font-semibold text-muted-foreground">
        {label}
      </label>
      <div className="mt-1.5">{children}</div>
      {hint && <p className="mt-1 text-[11px] text-muted-foreground">{hint}</p>}
    </div>
  );
}

const applicationStatusTone: Record<string, string> = {
  pending: "bg-secondary text-muted-foreground",
  shortlisted: "bg-accent/10 text-accent",
  invited: "bg-accent/10 text-accent",
  accepted: "bg-soft-green text-brand-leaf",
  rejected: "bg-destructive/10 text-destructive",
  withdrawn: "bg-secondary text-muted-foreground",
  completed: "bg-soft-green text-brand-leaf",
};

const openStatuses = new Set(["pending", "shortlisted", "invited"]);

function ApplicantsDialog({ job, onClose }: { job: Job; onClose: () => void }) {
  const queryClient = useQueryClient();
  const [actionError, setActionError] = useState<string | null>(null);

  const applicationsQuery = useQuery({
    queryKey: ["applications", "job", job.id],
    queryFn: async () => (await applicationsApi.listForJob(job.id)) ?? [],
  });

  const matchesQuery = useQuery({
    queryKey: ["match-score", "job", job.id],
    queryFn: () => matchScoreApi.getJobMatches(job.id),
  });

  const offersQuery = useQuery({
    queryKey: ["top-offers", "job", job.id],
    queryFn: () => topOffersApi.getForJob(job.id),
  });

  const statusMutation = useMutation({
    mutationFn: ({ id, status }: { id: number; status: ApplicationStatus }) => applicationsApi.updateStatus(id, status),
    onMutate: () => setActionError(null),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["applications", "job", job.id] });
      void queryClient.invalidateQueries({ queryKey: ["match-score", "job", job.id] });
      void queryClient.invalidateQueries({ queryKey: ["top-offers", "job", job.id] });
      void queryClient.invalidateQueries({ queryKey: ["application-timeline"] });
    },
    onError: (err) => setActionError(errorMessage(err, "Could not update the application.")),
  });

  const matchesByApplication = new Map((matchesQuery.data?.matches ?? []).map((m) => [m.application_id, m]));
  const offersByApplication = new Map((offersQuery.data?.offers ?? []).map((o) => [o.application_id, o]));

  // Order by match rank where the match service ranked the applicant; unranked ones go last.
  const applications = [...(applicationsQuery.data ?? [])].sort(
    (a, b) => (matchesByApplication.get(a.id)?.rank ?? Infinity) - (matchesByApplication.get(b.id)?.rank ?? Infinity),
  );

  return (
    <Dialog
      kicker="Review applicants"
      title={job.title}
      onClose={onClose}
      footer={
        <Button variant="outline" onClick={onClose}>
          Close
        </Button>
      }
    >
      <p className="text-xs text-muted-foreground">
        Budget £{job.budget} · {job.location}
        {matchesQuery.isSuccess && <> · Ranked by match score</>}
      </p>

      {actionError && (
        <p role="alert" className="mt-3 rounded-md border border-destructive/30 bg-destructive/10 p-3 text-xs font-medium text-destructive">
          {actionError}
        </p>
      )}

      {matchesQuery.isError && (
        <p className="mt-3 text-xs text-muted-foreground">Match scores are unavailable right now. Applicants are shown in the order they applied.</p>
      )}

      <div className="mt-4 space-y-3">
        {applicationsQuery.isLoading ? (
          <StatePanel kind="loading" compact title="Loading applicants…" />
        ) : applicationsQuery.isError ? (
          <ErrorState compact error={applicationsQuery.error} onRetry={() => void applicationsQuery.refetch()} />
        ) : applications.length === 0 ? (
          <StatePanel kind="empty" compact title="No applications yet" message="We'll notify you when a cleaner applies." />
        ) : (
          applications.map((application) => (
            <ApplicantCard
              key={application.id}
              application={application}
              match={matchesByApplication.get(application.id)}
              offer={offersByApplication.get(application.id)}
              busy={statusMutation.isPending}
              onStatus={(status) => statusMutation.mutate({ id: application.id, status })}
            />
          ))
        )}
      </div>
    </Dialog>
  );
}

function DistanceLabel({ match }: { match?: CleanerMatch }) {
  if (match?.distance_miles == null) {
    return <span className="text-muted-foreground">Distance unknown</span>;
  }

  const miles = `${match.distance_miles.toFixed(1)} mi away`;

  if (match.within_travel_radius === false) {
    return <span className="text-warning">{miles} · outside their travel radius</span>;
  }

  if (match.within_travel_radius === true) {
    return <span className="text-brand-leaf">{miles} · within their travel radius</span>;
  }

  return <span>{miles}</span>;
}

const breakdownLabels: { key: keyof CleanerMatch["breakdown"]; label: string }[] = [
  { key: "service_fit", label: "Service fit" },
  { key: "availabilty", label: "Availability" },
  { key: "reliabilty", label: "Reliability" },
  { key: "location", label: "Location" },
  { key: "verification", label: "Verification" },
  { key: "response", label: "Response" },
];

function ApplicantCard({
  application,
  match,
  offer,
  busy,
  onStatus,
}: {
  application: Application;
  match?: CleanerMatch;
  offer?: RankedOffer;
  busy: boolean;
  onStatus: (status: ApplicationStatus) => void;
}) {
  const [expanded, setExpanded] = useState(false);
  const detailsId = useId();
  const name = match?.cleaner_name || offer?.cleaner_name || `Cleaner #${application.cleaner_id}`;
  const isTopOffer = Boolean(match?.is_top_offer || offer?.is_top_offer);
  const isOpen = openStatuses.has(application.status);

  return (
    <article className="rounded-lg border border-border bg-secondary/30 p-4">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            {match && <span className="text-xs font-bold text-muted-foreground">#{match.rank}</span>}
            <strong className="text-sm font-semibold">{name}</strong>
            <span className={cn("rounded px-2 py-0.5 text-[0.68rem] font-medium capitalize", applicationStatusTone[application.status] ?? applicationStatusTone.pending)}>
              {application.status}
            </span>
            {isTopOffer && (
              <span className="inline-flex items-center gap-1 rounded bg-primary/10 px-2 py-0.5 text-[0.68rem] font-semibold text-primary">
                <Award className="h-3 w-3" aria-hidden="true" />
                Top offer
              </span>
            )}
          </div>

          <p className="mt-1 text-xs">
            {match ? (
              <>
                <strong>{match.match_score}%</strong> {match.match_label} ·{" "}
              </>
            ) : null}
            <DistanceLabel match={match} />
          </p>

          {application.cover_message && <p className="mt-2 text-xs leading-5 text-muted-foreground">“{application.cover_message}”</p>}
          <p className="mt-2 text-xs font-bold">Proposed rate: £{application.proposed_rate}</p>
        </div>

        {isOpen && (
          <div className="flex shrink-0 flex-wrap gap-2">
            {application.status === "pending" && (
              <Button size="sm" variant="outline" disabled={busy} onClick={() => onStatus("shortlisted")}>
                Shortlist
              </Button>
            )}
            <Button size="sm" disabled={busy} onClick={() => onStatus("accepted")}>
              Accept
            </Button>
            <Button size="sm" variant="ghost" className="text-destructive hover:text-destructive" disabled={busy} onClick={() => onStatus("rejected")}>
              Reject
            </Button>
          </div>
        )}
      </div>

      <button
        type="button"
        className="mt-3 inline-flex items-center gap-1 text-xs font-semibold text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        aria-expanded={expanded}
        aria-controls={detailsId}
        onClick={() => setExpanded((v) => !v)}
      >
        <ChevronDown className={cn("h-3.5 w-3.5 transition-transform", expanded && "rotate-180")} aria-hidden="true" />
        {expanded ? "Hide details" : "Why this ranking & history"}
      </button>

      {expanded && (
        <div id={detailsId} className="mt-3 grid gap-4 border-t border-border pt-3 sm:grid-cols-2">
          <div>
            {match ? (
              <>
                <p className="text-[11px] font-bold uppercase tracking-wider text-muted-foreground">Score breakdown</p>
                <dl className="mt-2 grid grid-cols-2 gap-x-3 gap-y-1 text-xs">
                  {breakdownLabels.map(({ key, label }) => (
                    <div key={key} className="contents">
                      <dt className="text-muted-foreground">{label}</dt>
                      <dd className="text-right font-semibold">{match.breakdown[key]}</dd>
                    </div>
                  ))}
                </dl>
                {(match.why_youre_seeing_this ?? []).length > 0 && (
                  <>
                    <p className="mt-3 text-[11px] font-bold uppercase tracking-wider text-muted-foreground">Why they match</p>
                    <ul className="mt-1 space-y-1 text-xs">
                      {(match.why_youre_seeing_this ?? []).map((reason) => (
                        <li key={reason.code}>
                          <strong>{reason.label}:</strong> <span className="text-muted-foreground">{reason.message}</span>
                        </li>
                      ))}
                    </ul>
                  </>
                )}
              </>
            ) : (
              <p className="text-xs text-muted-foreground">No match score for this applicant.</p>
            )}
            {offer && (offer.reason ?? []).length > 0 && (
              <>
                <p className="mt-3 text-[11px] font-bold uppercase tracking-wider text-muted-foreground">Offer strengths</p>
                <ul className="mt-1 list-inside list-disc text-xs text-muted-foreground">
                  {(offer.reason ?? []).map((reason) => (
                    <li key={reason}>{reason}</li>
                  ))}
                </ul>
              </>
            )}
          </div>
          <ApplicationTimelineList applicationId={application.id} />
        </div>
      )}
    </article>
  );
}

export function ApplicationTimelineList({ applicationId }: { applicationId: number }) {
  const timelineQuery = useQuery({
    queryKey: ["application-timeline", applicationId],
    queryFn: () => applicationsApi.getTimeline(applicationId),
  });

  return (
    <div>
      <p className="text-[11px] font-bold uppercase tracking-wider text-muted-foreground">Timeline</p>
      {timelineQuery.isLoading ? (
        <Loader2 className="mt-2 h-4 w-4 animate-spin text-muted-foreground" aria-label="Loading timeline" />
      ) : timelineQuery.isError ? (
        <p className="mt-2 text-xs text-destructive">{errorMessage(timelineQuery.error, "Couldn't load the timeline.")}</p>
      ) : !(timelineQuery.data?.events ?? []).length ? (
        <p className="mt-2 text-xs text-muted-foreground">No events recorded yet.</p>
      ) : (
        <ol className="mt-2 space-y-2 border-l border-border pl-3">
          {(timelineQuery.data?.events ?? []).map((event) => (
            <li key={event.id} className="text-xs">
              <span className="font-semibold capitalize">{event.status.replaceAll("_", " ")}</span>
              <span className="text-muted-foreground"> · {new Date(event.created_at).toLocaleString("en-GB", { dateStyle: "medium", timeStyle: "short" })}</span>
              {event.note && <p className="text-muted-foreground">{event.note}</p>}
            </li>
          ))}
        </ol>
      )}
    </div>
  );
}

import { useId, useState } from "react";
import { createFileRoute, Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Award, BriefcaseBusiness, ChevronDown, Mail, MapPin, MessageSquare, Send, Undo2 } from "lucide-react";
import { ApplicationTimelineList } from "@/components/jobira/application-timeline";
import { ApplyForm } from "@/components/jobira/apply-form";
import { Dialog } from "@/components/jobira/dialog";
import { JobMessagesDialog } from "@/components/jobira/engagement";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { Button } from "@/components/ui/button";
import {
  applicationsApi,
  jobInvitationsApi,
  jobsApi,
  profilesApi,
  topOffersApi,
  type Application,
  type JobHistoryItem,
  type JobInvitation,
} from "@/lib/api";
import { errorMessage } from "@/lib/api-errors";
import { jobCategory } from "@/lib/job-pulse";
import { cn } from "@/lib/utils";

export const Route = createFileRoute("/cleaner/applications")({
  head: () => ({
    meta: [
      { title: "Proposals & Invitations | Jobira" },
      { name: "description", content: "Track your submitted cleaning proposals and direct client invitations." },
    ],
  }),
  component: CleanerApplicationsPage,
});

const statusBadges: Record<string, { label: string; tone: string }> = {
  pending: { label: "Under review", tone: "bg-warning/15 text-warning" },
  shortlisted: { label: "Shortlisted", tone: "bg-accent/10 text-accent" },
  invited: { label: "Invited", tone: "bg-accent/10 text-accent" },
  accepted: { label: "Accepted", tone: "bg-soft-green text-brand-leaf" },
  rejected: { label: "Declined", tone: "bg-destructive/10 text-destructive" },
  withdrawn: { label: "Withdrawn", tone: "bg-secondary text-muted-foreground" },
  completed: { label: "Completed", tone: "bg-soft-green text-brand-leaf" },
};

const withdrawableStatuses = new Set(["pending", "shortlisted", "invited"]);

function formatDate(value: string) {
  return new Date(value).toLocaleDateString("en-GB", { day: "numeric", month: "short", year: "numeric" });
}

function CleanerApplicationsPage() {
  const [tab, setTab] = useState<"proposals" | "invitations">("proposals");

  const applicationsQuery = useQuery({
    queryKey: ["applications", "mine"],
    queryFn: async () => (await applicationsApi.listMine()) ?? [],
  });

  // Applications don't include job details; the profile history does, keyed by application_id.
  const historyQuery = useQuery({
    queryKey: ["cleaner-profile-history", "all"],
    queryFn: () => profilesApi.getHistory("all"),
  });

  const invitationsQuery = useQuery({
    queryKey: ["job-invitations", "received"],
    queryFn: async () => (await jobInvitationsApi.listReceived()) ?? [],
  });

  const historyByApplication = new Map((historyQuery.data ?? []).map((item) => [item.application_id, item]));
  const applications = applicationsQuery.data ?? [];
  const invitations = invitationsQuery.data ?? [];

  return (
    <div className="space-y-6 p-4 sm:p-6 lg:p-8">
      <div className="flex flex-col gap-4 rounded-xl border border-border bg-card p-6 shadow-sm md:flex-row md:items-center md:justify-between">
        <div>
          <h1 className="font-display text-2xl font-bold tracking-tight text-foreground sm:text-3xl">Proposals & Invitations</h1>
          <p className="mt-1 text-sm text-muted-foreground">Track the jobs you've applied for and invitations from clients.</p>
        </div>
        <Button asChild>
          <Link to="/cleaner/matches">
            <BriefcaseBusiness className="h-4 w-4" />
            Find matched jobs
          </Link>
        </Button>
      </div>

      <div className="flex border-b border-border" role="tablist" aria-label="Proposals and invitations">
        {(
          [
            { value: "proposals", label: "Submitted proposals", icon: Send, count: applicationsQuery.isSuccess ? applications.length : undefined },
            { value: "invitations", label: "Direct invitations", icon: Mail, count: invitationsQuery.isSuccess ? invitations.length : undefined },
          ] as const
        ).map((item) => (
          <button
            key={item.value}
            type="button"
            role="tab"
            aria-selected={tab === item.value}
            onClick={() => setTab(item.value)}
            className={cn(
              "flex items-center gap-2 border-b-2 px-4 py-3 text-sm font-semibold transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring sm:px-6",
              tab === item.value ? "border-primary text-primary" : "border-transparent text-muted-foreground hover:text-foreground",
            )}
          >
            <item.icon className="h-4 w-4" aria-hidden="true" />
            {item.label}
            {item.count !== undefined && <> ({item.count})</>}
          </button>
        ))}
      </div>

      {tab === "proposals" && (
        <div className="space-y-4">
          {applicationsQuery.isLoading ? (
            <StatePanel kind="loading" title="Loading your proposals…" />
          ) : applicationsQuery.isError ? (
            <ErrorState error={applicationsQuery.error} onRetry={() => void applicationsQuery.refetch()} />
          ) : applications.length === 0 ? (
            <StatePanel
              kind="empty"
              title="No proposals submitted yet"
              message="Find jobs that match your services and location, then send the client a proposal."
              action={
                <Button size="sm" asChild>
                  <Link to="/cleaner/matches">See matched jobs</Link>
                </Button>
              }
            />
          ) : (
            applications.map((application) => (
              <ApplicationCard key={application.id} application={application} history={historyByApplication.get(application.id)} />
            ))
          )}
        </div>
      )}

      {tab === "invitations" && (
        <div className="space-y-4">
          {invitationsQuery.isLoading ? (
            <StatePanel kind="loading" title="Loading invitations…" />
          ) : invitationsQuery.isError ? (
            <ErrorState error={invitationsQuery.error} onRetry={() => void invitationsQuery.refetch()} />
          ) : invitations.length === 0 ? (
            <StatePanel
              kind="empty"
              title="No invitations yet"
              message="Complete your profile and turn on Available Now so local clients can invite you directly."
              action={
                <Button size="sm" variant="outline" asChild>
                  <Link to="/cleaner/profile">Update profile</Link>
                </Button>
              }
            />
          ) : (
            invitations.map((invite) => (
              <InvitationCard key={invite.id} invite={invite} applied={applications.some((a) => a.job_id === invite.job_id)} />
            ))
          )}
        </div>
      )}
    </div>
  );
}

function ApplicationCard({ application, history }: { application: Application; history?: JobHistoryItem }) {
  const queryClient = useQueryClient();
  const [expanded, setExpanded] = useState(false);
  const [messaging, setMessaging] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const detailsId = useId();
  const badge = statusBadges[application.status] ?? { label: application.status, tone: "bg-secondary text-muted-foreground" };
  const canWithdraw = withdrawableStatuses.has(application.status);

  const rankingQuery = useQuery({
    queryKey: ["top-offers", "mine", application.id],
    queryFn: () => topOffersApi.getMineForApplication(application.id),
    enabled: expanded && canWithdraw,
  });

  const withdrawMutation = useMutation({
    mutationFn: () => applicationsApi.withdraw(application.id),
    onMutate: () => setError(null),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["applications"] });
      void queryClient.invalidateQueries({ queryKey: ["cleaner-profile-history"] });
      void queryClient.invalidateQueries({ queryKey: ["application-timeline", application.id] });
    },
    onError: (err) => setError(errorMessage(err, "Could not withdraw this proposal.")),
  });

  const handleWithdraw = () => {
    if (window.confirm("Withdraw this proposal? The client will no longer see it.")) withdrawMutation.mutate();
  };

  return (
    <article className="rounded-xl border border-border bg-card p-5 shadow-sm">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="font-display text-base font-bold">{history?.job_title || `Job #${application.job_id}`}</h2>
            <span className={cn("rounded-full px-2.5 py-0.5 text-xs font-semibold", badge.tone)}>{badge.label}</span>
          </div>
          <p className="mt-1 flex flex-wrap items-center gap-x-2 text-xs text-muted-foreground">
            <span>Submitted {formatDate(application.created_at)}</span>
            {history?.location && (
              <span>
                · <MapPin className="inline h-3 w-3" aria-hidden="true" /> {history.location}
              </span>
            )}
            {application.viewed_at && <span>· Viewed by client</span>}
          </p>
        </div>
        <div className="sm:text-right">
          <span className="text-xs text-muted-foreground">Your proposed rate</span>
          <p className="font-display text-xl font-bold">£{application.proposed_rate}</p>
        </div>
      </div>

      {application.cover_message && (
        <div className="mt-4 rounded-lg bg-secondary/50 p-3.5 text-xs leading-relaxed text-muted-foreground">
          <p className="font-semibold text-foreground">Your message</p>
          <p className="mt-1">{application.cover_message}</p>
        </div>
      )}

      {error && (
        <p role="alert" className="mt-3 rounded-md border border-destructive/30 bg-destructive/10 p-3 text-xs font-medium text-destructive">
          {error}
        </p>
      )}

      <div className="mt-4 flex flex-wrap items-center justify-between gap-2 border-t border-border pt-4">
        <button
          type="button"
          className="inline-flex items-center gap-1 text-xs font-semibold text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          aria-expanded={expanded}
          aria-controls={detailsId}
          onClick={() => setExpanded((v) => !v)}
        >
          <ChevronDown className={cn("h-3.5 w-3.5 transition-transform", expanded && "rotate-180")} aria-hidden="true" />
          {expanded ? "Hide details" : "Ranking & timeline"}
        </button>
        <div className="flex flex-wrap gap-2">
          {application.status !== "withdrawn" && (
            <Button variant="outline" size="sm" onClick={() => setMessaging(true)}>
              <MessageSquare className="h-4 w-4" />
              Message client
            </Button>
          )}
          {application.status === "accepted" && (
            <Button variant="outline" size="sm" asChild>
              <Link to="/cleaner/bookings">View bookings</Link>
            </Button>
          )}
          {canWithdraw && (
            <Button variant="ghost" size="sm" onClick={handleWithdraw} disabled={withdrawMutation.isPending}>
              <Undo2 className="h-4 w-4" />
              Withdraw
            </Button>
          )}
        </div>
      </div>

      {expanded && (
        <div id={detailsId} className="mt-3 grid gap-4 border-t border-border pt-3 sm:grid-cols-2">
          <div>
            <p className="text-[11px] font-bold uppercase tracking-wider text-muted-foreground">Your offer's ranking</p>
            {!canWithdraw ? (
              <p className="mt-2 text-xs text-muted-foreground">Ranking applies while the proposal is open.</p>
            ) : rankingQuery.isLoading ? (
              <p className="mt-2 text-xs text-muted-foreground">Loading…</p>
            ) : rankingQuery.isError ? (
              <p className="mt-2 text-xs text-destructive">{errorMessage(rankingQuery.error, "Couldn't load your ranking.")}</p>
            ) : rankingQuery.data ? (
              <div className="mt-2 text-xs">
                <p>
                  Rank <strong>#{rankingQuery.data.rank}</strong> · score {rankingQuery.data.score}
                  {rankingQuery.data.is_top_offer && (
                    <span className="ml-2 inline-flex items-center gap-1 rounded bg-primary/10 px-2 py-0.5 font-semibold text-primary">
                      <Award className="h-3 w-3" aria-hidden="true" />
                      Top offer
                    </span>
                  )}
                </p>
                {(rankingQuery.data.reason ?? []).length > 0 && (
                  <ul className="mt-2 list-inside list-disc text-muted-foreground">
                    {(rankingQuery.data.reason ?? []).map((reason) => (
                      <li key={reason}>{reason}</li>
                    ))}
                  </ul>
                )}
              </div>
            ) : null}
          </div>
          <ApplicationTimelineList applicationId={application.id} />
        </div>
      )}

      {messaging && (
        <MessageClientDialog jobId={application.job_id} jobTitle={history?.job_title || `Job #${application.job_id}`} onClose={() => setMessaging(false)} />
      )}
    </article>
  );
}

// Job messages need the client's user ID, which comes from the job.
function MessageClientDialog({ jobId, jobTitle, onClose }: { jobId: number; jobTitle: string; onClose: () => void }) {
  const jobQuery = useQuery({ queryKey: ["jobs", jobId], queryFn: () => jobsApi.getById(jobId) });

  if (jobQuery.data) {
    return <JobMessagesDialog jobId={jobId} jobTitle={jobTitle} counterpartId={jobQuery.data.client_id} counterpartName="The client" onClose={onClose} />;
  }

  return (
    <Dialog kicker="Job messages" title={jobTitle} onClose={onClose} size="md">
      {jobQuery.isError ? (
        <ErrorState error={jobQuery.error} onRetry={() => void jobQuery.refetch()} compact />
      ) : (
        <StatePanel kind="loading" title="Loading…" compact />
      )}
    </Dialog>
  );
}

function InvitationCard({ invite, applied }: { invite: JobInvitation; applied: boolean }) {
  const [applying, setApplying] = useState(false);
  const [justApplied, setJustApplied] = useState(false);

  const jobQuery = useQuery({
    queryKey: ["jobs", invite.job_id],
    queryFn: () => jobsApi.getById(invite.job_id),
  });

  const job = jobQuery.data;
  const isOpen = job?.status === "open";

  return (
    <article className="rounded-xl border border-primary/20 bg-card p-5 shadow-sm">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
        <div className="min-w-0">
          <div className="flex items-center gap-2">
            <span className="rounded-full bg-primary/10 px-2 py-0.5 text-[11px] font-semibold text-primary">Direct invitation</span>
            <span className="text-xs text-muted-foreground">Received {formatDate(invite.created_at)}</span>
          </div>
          <h2 className="mt-2 font-display text-base font-bold">{job?.title ?? `Job #${invite.job_id}`}</h2>
          {job && (
            <p className="mt-0.5 text-xs text-muted-foreground">
              {job.location} · {jobCategory(job.job_type)}
              {!isOpen && <> · No longer accepting applications</>}
            </p>
          )}
          {jobQuery.isError && <p className="mt-0.5 text-xs text-muted-foreground">Job details unavailable.</p>}
        </div>
        {job && (
          <div className="sm:text-right">
            <span className="text-xs text-muted-foreground">Budget</span>
            <p className="font-display text-xl font-bold">£{job.budget}</p>
          </div>
        )}
      </div>

      {invite.message && (
        <div className="mt-4 rounded-lg border border-primary/10 bg-primary/5 p-3.5 text-xs leading-relaxed">
          <p className="font-semibold text-primary">Message from the client</p>
          <p className="mt-1 text-muted-foreground">{invite.message}</p>
        </div>
      )}

      <div className="mt-4 flex items-center justify-end gap-3 border-t border-border pt-4">
        {applied || justApplied ? (
          <span className="text-xs font-semibold text-brand-leaf">You've applied to this job</span>
        ) : (
          isOpen && (
            <Button size="sm" onClick={() => setApplying((v) => !v)} aria-expanded={applying}>
              <Send className="h-4 w-4" />
              Apply
            </Button>
          )
        )}
      </div>

      {applying && job && !applied && !justApplied && (
        <ApplyForm
          jobId={invite.job_id}
          defaultRate={job.budget}
          onApplied={() => {
            setApplying(false);
            setJustApplied(true);
          }}
          onCancel={() => setApplying(false)}
        />
      )}
    </article>
  );
}

import { useId, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Loader2 } from "lucide-react";
import { Dialog, FormError, FormField, selectClassName } from "@/components/jobira/dialog";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";
import { jobInvitationsApi, jobsApi } from "@/lib/api";
import { errorMessage, isApiErrorStatus } from "@/lib/api-errors";

/** Invite a cleaner to apply for one of the client's open jobs. */
export function InviteDialog({
  cleanerId,
  cleanerName,
  onClose,
  onSent,
}: {
  cleanerId: number;
  cleanerName: string;
  onClose: () => void;
  onSent: (jobTitle: string) => void;
}) {
  const queryClient = useQueryClient();
  const jobId = useId();
  const messageId = useId();
  const [selectedJob, setSelectedJob] = useState("");
  const [message, setMessage] = useState("");

  const jobs = useQuery({ queryKey: ["client", "jobs"], queryFn: jobsApi.listMine });
  const openJobs = (jobs.data ?? []).filter((job) => job.status === "open");

  const invite = useMutation({
    mutationFn: () => jobInvitationsApi.create(Number(selectedJob), { cleaner_id: cleanerId, message: message.trim() }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["job-invitations"] });
      onSent(openJobs.find((job) => job.id === Number(selectedJob))?.title ?? "your job");
    },
  });

  return (
    <Dialog
      kicker="Job invitation"
      title={`Invite ${cleanerName}`}
      onClose={onClose}
      size="md"
      footer={
        <>
          <Button variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button onClick={() => invite.mutate()} disabled={!selectedJob || invite.isPending}>
            {invite.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
            Send invitation
          </Button>
        </>
      }
    >
      {jobs.isLoading ? (
        <StatePanel kind="loading" title="Loading your jobs…" compact />
      ) : jobs.isError ? (
        <ErrorState error={jobs.error} onRetry={() => void jobs.refetch()} compact />
      ) : openJobs.length === 0 ? (
        <StatePanel
          kind="empty"
          title="You have no open jobs"
          message="Post a job first, then invite cleaners to apply."
          action={
            <Button asChild size="sm">
              <Link to="/client/post-job">Post a job</Link>
            </Button>
          }
          compact
        />
      ) : (
        <div className="space-y-4">
          <FormField id={jobId} label="Job">
            <select id={jobId} className={selectClassName} value={selectedJob} onChange={(e) => setSelectedJob(e.target.value)}>
              <option value="">Choose a job</option>
              {openJobs.map((job) => (
                <option key={job.id} value={job.id}>
                  {job.title} · {job.location}
                </option>
              ))}
            </select>
          </FormField>
          <FormField id={messageId} label="Message" hint="Optional.">
            <Textarea id={messageId} rows={3} value={message} onChange={(e) => setMessage(e.target.value)} maxLength={1000} />
          </FormField>
          {invite.isError && (
            <FormError>
              {isApiErrorStatus(invite.error, 409)
                ? `${cleanerName} has already been invited to this job.`
                : errorMessage(invite.error, "Could not send the invitation.")}
            </FormError>
          )}
        </div>
      )}
    </Dialog>
  );
}

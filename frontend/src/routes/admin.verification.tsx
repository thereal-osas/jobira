import { useId, useState } from "react";
import { createFileRoute } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ExternalLink, Loader2 } from "lucide-react";
import { PortalTitle } from "@/components/jobira/portal-shell";
import { Dialog, FormError, FormField, Notice, type NoticeValue } from "@/components/jobira/dialog";
import { FilterTabs } from "@/components/jobira/bookings";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { StatusPill } from "@/components/jobira/trust";
import { formatDate, verificationTypeLabels } from "@/lib/trust";
import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";
import { adminApi, type VerificationRequest, type VerificationType } from "@/lib/api";
import { errorMessage, isApiErrorStatus } from "@/lib/api-errors";

export const Route = createFileRoute("/admin/verification")({
  head: () => ({ meta: [{ title: "Verification | Jobira Admin" }, { name: "description", content: "Review professional verification submissions." }] }),
  component: VerificationQueue,
});

type Tab = "pending" | "all";
type Decision = "approved" | "rejected";

function isSafeLink(url: string) {
  return /^https:\/\//i.test(url);
}

function VerificationQueue() {
  const [tab, setTab] = useState<Tab>("pending");
  const [reviewing, setReviewing] = useState<{ request: VerificationRequest; decision: Decision } | null>(null);
  const [notice, setNotice] = useState<NoticeValue | null>(null);

  const requests = useQuery({
    queryKey: ["admin", "verifications", tab],
    queryFn: () => adminApi.listVerifications(tab === "pending" ? "pending" : undefined),
  });

  const list = requests.data ?? [];

  return (
    <>
      <PortalTitle title="Verification" description="Check each document, then approve or reject it. The cleaner sees your decision and note." />
      <FilterTabs
        label="Verification requests"
        value={tab}
        onChange={setTab}
        tabs={[
          { value: "pending", label: "Waiting for review" },
          { value: "all", label: "All requests" },
        ]}
      />
      {notice && <Notice notice={notice} onDismiss={() => setNotice(null)} />}

      <div className="mt-4">
        {requests.isLoading ? (
          <StatePanel kind="loading" title="Loading requests…" />
        ) : requests.isError ? (
          <ErrorState error={requests.error} onRetry={() => void requests.refetch()} />
        ) : list.length === 0 ? (
          <StatePanel kind="empty" title={tab === "pending" ? "Nothing waiting for review" : "No verification requests yet"} />
        ) : (
          <ul className="grid gap-3 lg:grid-cols-2">
            {list.map((request) => (
              <li key={request.id} className="dashboard-card flex flex-col gap-3 p-5">
                <div className="flex items-start justify-between gap-3">
                  <div>
                    <p className="font-display font-semibold">{verificationTypeLabels[request.verification_type as VerificationType] ?? request.verification_type}</p>
                    <p className="text-xs text-muted-foreground">
                      Request #{request.id} · user #{request.user_id} · sent {formatDate(request.created_at, true)}
                    </p>
                  </div>
                  <StatusPill status={request.status} />
                </div>

                {isSafeLink(request.document_url) ? (
                  <a
                    href={request.document_url}
                    target="_blank"
                    rel="noopener noreferrer nofollow"
                    className="inline-flex items-center gap-1 truncate text-sm font-semibold text-primary underline-offset-2 hover:underline"
                  >
                    Open document <ExternalLink className="h-3.5 w-3.5" aria-hidden="true" />
                  </a>
                ) : !request.document_url ? (
                  <p className="text-xs text-warning">Uploaded to private storage. It can't be opened from here yet, so view it in the storage bucket before deciding.</p>
                ) : (
                  <p className="break-all text-xs text-warning">Not an https link, so it isn't opened from here: {request.document_url}</p>
                )}

                {request.admin_notes && <p className="rounded-md bg-secondary/60 p-2 text-xs">Note: {request.admin_notes}</p>}
                {request.reviewed_at && (
                  <p className="text-xs text-muted-foreground">
                    Reviewed {formatDate(request.reviewed_at, true)}
                    {request.reviewed_by && ` by admin #${request.reviewed_by}`}
                  </p>
                )}

                {request.status === "pending" && (
                  <div className="mt-auto flex gap-2">
                    <Button size="sm" onClick={() => setReviewing({ request, decision: "approved" })}>
                      Approve
                    </Button>
                    <Button size="sm" variant="outline" className="text-destructive" onClick={() => setReviewing({ request, decision: "rejected" })}>
                      Reject
                    </Button>
                  </div>
                )}
              </li>
            ))}
          </ul>
        )}
      </div>

      {reviewing && (
        <ReviewDialog
          request={reviewing.request}
          decision={reviewing.decision}
          onClose={() => setReviewing(null)}
          onDone={(text) => {
            setNotice({ tone: "success", text });
            setReviewing(null);
          }}
        />
      )}
    </>
  );
}

function ReviewDialog({ request, decision, onClose, onDone }: { request: VerificationRequest; decision: Decision; onClose: () => void; onDone: (text: string) => void }) {
  const queryClient = useQueryClient();
  const notesId = useId();
  const badgeId = useId();
  const [notes, setNotes] = useState("");
  const [updateBadge, setUpdateBadge] = useState(decision === "approved");
  const [badgeError, setBadgeError] = useState<string | null>(null);

  const review = useMutation({
    mutationFn: async () => {
      await adminApi.reviewVerification(request.id, decision, notes.trim());

      if (!updateBadge) return "";

      try {
        await adminApi.setProfileVerification(request.user_id, decision === "approved" ? "verified" : "rejected");
        return decision === "approved" ? " Their profile now shows as verified." : " Their profile is marked not verified.";
      } catch (error) {
        setBadgeError(
          isApiErrorStatus(error, 404)
            ? "The request was reviewed, but this user has no cleaner profile yet, so there's no badge to update."
            : `The request was reviewed, but the profile badge wasn't updated: ${errorMessage(error)}`,
        );
        throw error;
      }
    },
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: ["admin", "verifications"] });
      void queryClient.invalidateQueries({ queryKey: ["admin", "analytics"] });
    },
    onSuccess: (badgeText) => onDone(`Request #${request.id} ${decision}.${badgeText}`),
  });

  const label = decision === "approved" ? "Approve" : "Reject";

  return (
    <Dialog
      kicker={`${label} verification`}
      title={`${label} ${verificationTypeLabels[request.verification_type as VerificationType] ?? request.verification_type} for user #${request.user_id}`}
      onClose={onClose}
      size="md"
      footer={
        <>
          <Button variant="outline" onClick={onClose}>
            {badgeError ? "Close" : "Cancel"}
          </Button>
          {!badgeError && (
            <Button
              variant={decision === "rejected" ? "destructive" : "default"}
              onClick={() => review.mutate()}
              disabled={review.isPending || (decision === "rejected" && !notes.trim())}
            >
              {review.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
              {label}
            </Button>
          )}
        </>
      }
    >
      <div className="space-y-4">
        <FormField
          id={notesId}
          label={decision === "rejected" ? "Reason (shown to the cleaner)" : "Note (optional, shown to the cleaner)"}
          hint={decision === "rejected" ? "Say what's wrong so they can fix it and send it again." : undefined}
        >
          <Textarea id={notesId} rows={3} value={notes} onChange={(e) => setNotes(e.target.value)} maxLength={1000} />
        </FormField>
        <label htmlFor={badgeId} className="flex items-start gap-2 text-sm">
          <input id={badgeId} type="checkbox" className="mt-1" checked={updateBadge} onChange={(e) => setUpdateBadge(e.target.checked)} />
          <span>
            {decision === "approved" ? "Also show the Verified badge on their profile" : "Also mark their profile as not verified"}
            <span className="block text-xs text-muted-foreground">Which checks earn the badge hasn't been decided yet, so this is your call for each request.</span>
          </span>
        </label>
        {badgeError ? <FormError>{badgeError}</FormError> : review.isError && <FormError>{errorMessage(review.error, "Could not save the review.")}</FormError>}
      </div>
    </Dialog>
  );
}

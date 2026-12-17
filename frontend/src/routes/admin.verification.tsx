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
      <PortalTitle title="Verification" description="Check each document, then approve or reject it. Approving an ID check verifies the professional. Right to work, DBS and insurance are optional and add points." />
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

                <OpenDocument requestId={request.id} />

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
  const [notes, setNotes] = useState("");
  const isId = request.verification_type === "id_check";

  const review = useMutation({
    mutationFn: () => adminApi.reviewVerification(request.id, decision, notes.trim()),
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: ["admin", "verifications"] });
      void queryClient.invalidateQueries({ queryKey: ["admin", "analytics"] });
    },
    onSuccess: () => onDone(`Request #${request.id} ${decision}.${decision === "approved" && isId ? " They're now verified." : ""}`),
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
            Cancel
          </Button>
          <Button
            variant={decision === "rejected" ? "destructive" : "default"}
            onClick={() => review.mutate()}
            disabled={review.isPending || (decision === "rejected" && !notes.trim())}
          >
            {review.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
            {label}
          </Button>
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
        {decision === "approved" && (
          <p className="text-sm text-muted-foreground">
            {isId ? "This turns on the Verified badge clients see on their profile." : "This adds points to their profile. Only an approved ID check gives the Verified badge."}
          </p>
        )}
        {review.isError && <FormError>{errorMessage(review.error, "Could not save the review.")}</FormError>}
      </div>
    </Dialog>
  );
}

// Gets a short-lived private link, then opens the document in a new tab.
function OpenDocument({ requestId }: { requestId: number }) {
  const open = useMutation({
    mutationFn: (tab: Window | null) => adminApi.openVerificationDocument(requestId).catch((error: unknown) => {
      tab?.close();
      throw error;
    }),
    onSuccess: (link, tab: Window | null) => {
      if (tab) tab.location.replace(link.url);
      else window.location.assign(link.url);
    },
  });

  return (
    <div>
      <Button
        size="sm"
        variant="outline"
        disabled={open.isPending}
        onClick={() => {
          // Open the tab during the click, or browsers block it as a pop-up.
          const tab = window.open("", "_blank");
          if (tab) tab.opener = null;
          open.mutate(tab);
        }}
      >
        {open.isPending ? <Loader2 className="h-4 w-4 animate-spin" /> : <ExternalLink className="h-4 w-4" />}
        Open document
      </Button>
      <p className="mt-1 text-[11px] text-muted-foreground">Each time a document is opened, it's recorded against your account.</p>
      {open.isError && (
        <p role="alert" className="mt-1 text-xs text-destructive">
          {isApiErrorStatus(open.error, 503)
            ? "Document storage isn't set up on this server yet."
            : isApiErrorStatus(open.error, 404)
              ? "This document is no longer available."
              : errorMessage(open.error, "Could not open the document.")}
        </p>
      )}
    </div>
  );
}

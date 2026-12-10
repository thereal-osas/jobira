import { useId, useState } from "react";
import { createFileRoute } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { BadgeCheck, Loader2, ShieldCheck } from "lucide-react";
import { PortalTitle } from "@/components/jobira/portal-shell";
import { FormError, FormField, Notice, selectClassName, type NoticeValue } from "@/components/jobira/dialog";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { StatusPill } from "@/components/jobira/trust";
import { formatDate, verificationTypeLabels } from "@/lib/trust";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { profilesApi, verificationsApi, VERIFICATION_TYPES, type VerificationRequest, type VerificationType } from "@/lib/api";
import { errorMessage, isApiErrorStatus } from "@/lib/api-errors";

export const Route = createFileRoute("/cleaner/verification")({
  head: () => ({ meta: [{ title: "Verification | Jobira" }, { name: "description", content: "Get verified on Jobira so clients can book you with confidence." }] }),
  component: VerificationPage,
});

const profileBadge: Record<string, string> = {
  verified: "Verified. Clients see a Verified badge on your profile.",
  rejected: "Not verified. Check the notes on your requests below, then submit again.",
  pending: "Not verified yet.",
};

function VerificationPage() {
  const [notice, setNotice] = useState<NoticeValue | null>(null);
  const requests = useQuery({ queryKey: ["verifications", "mine"], queryFn: verificationsApi.listMine });
  const profile = useQuery({ queryKey: ["profile", "mine"], queryFn: profilesApi.getMine, retry: false });

  const status = profile.data?.is_verified ? "verified" : (profile.data?.verification_status ?? "pending");

  return (
    <>
      <PortalTitle title="Verification" description="Send a document for the Jobira team to check. Verified cleaners rank higher and win more work." />

      <section className="dashboard-card flex items-start gap-3 p-5">
        <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-soft-green text-brand-leaf">
          {status === "verified" ? <BadgeCheck className="h-5 w-5" aria-hidden="true" /> : <ShieldCheck className="h-5 w-5" aria-hidden="true" />}
        </span>
        <div>
          <p className="font-display font-semibold">
            Profile status: <StatusPill status={status} />
          </p>
          <p className="mt-1 text-xs text-muted-foreground">
            {isApiErrorStatus(profile.error, 404) ? "Create your profile first, so clients can see your badge once you're verified." : (profileBadge[status] ?? profileBadge.pending)}
          </p>
        </div>
      </section>

      {notice && <Notice notice={notice} onDismiss={() => setNotice(null)} />}

      <div className="mt-4 grid gap-4 lg:grid-cols-[minmax(0,360px)_1fr]">
        <SubmitVerification
          pendingTypes={(requests.data ?? []).filter((r) => r.status === "pending").map((r) => r.verification_type)}
          onSubmitted={(type) => setNotice({ tone: "success", text: `${verificationTypeLabels[type]} sent. We'll update you here once it's reviewed.` })}
        />

        <section className="dashboard-card" aria-labelledby="verification-history">
          <h2 id="verification-history" className="border-b border-border p-4 font-display font-semibold">
            Your requests
          </h2>
          {requests.isLoading ? (
            <div className="p-4">
              <StatePanel kind="loading" title="Loading your requests…" compact />
            </div>
          ) : requests.isError ? (
            <div className="p-4">
              <ErrorState error={requests.error} onRetry={() => void requests.refetch()} compact />
            </div>
          ) : (requests.data ?? []).length === 0 ? (
            <div className="p-4">
              <StatePanel kind="empty" title="No requests yet" message="Your submitted documents and their review status will appear here." compact />
            </div>
          ) : (
            <ul className="divide-y divide-border">
              {(requests.data ?? []).map((request) => (
                <VerificationRow key={request.id} request={request} />
              ))}
            </ul>
          )}
        </section>
      </div>
    </>
  );
}

function VerificationRow({ request }: { request: VerificationRequest }) {
  return (
    <li className="flex flex-wrap items-start justify-between gap-3 p-4 text-sm">
      <div className="min-w-0">
        <p className="font-semibold">{verificationTypeLabels[request.verification_type as VerificationType] ?? request.verification_type}</p>
        <p className="text-xs text-muted-foreground">
          Sent {formatDate(request.created_at)}
          {request.reviewed_at && ` · Reviewed ${formatDate(request.reviewed_at)}`}
        </p>
        <a href={request.document_url} target="_blank" rel="noopener noreferrer" className="mt-1 block truncate text-xs text-primary underline-offset-2 hover:underline">
          View document
        </a>
        {request.admin_notes && <p className="mt-2 rounded-md bg-secondary/60 p-2 text-xs">Note from Jobira: {request.admin_notes}</p>}
      </div>
      <StatusPill status={request.status} />
    </li>
  );
}

function SubmitVerification({ pendingTypes, onSubmitted }: { pendingTypes: string[]; onSubmitted: (type: VerificationType) => void }) {
  const queryClient = useQueryClient();
  const typeId = useId();
  const urlId = useId();
  const [type, setType] = useState<VerificationType>("id_check");
  const [url, setUrl] = useState("");

  const validUrl = /^https:\/\/\S+$/i.test(url.trim());
  const alreadyPending = pendingTypes.includes(type);

  const submit = useMutation({
    mutationFn: () => verificationsApi.create({ verification_type: type, document_url: url.trim() }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["verifications"] });
      setUrl("");
      onSubmitted(type);
    },
  });

  return (
    <form
      className="dashboard-card h-fit space-y-4 p-5"
      onSubmit={(e) => {
        e.preventDefault();
        if (validUrl && !alreadyPending) submit.mutate();
      }}
    >
      <h2 className="font-display font-semibold">Submit a document</h2>
      <FormField id={typeId} label="Type">
        <select id={typeId} className={selectClassName} value={type} onChange={(e) => setType(e.target.value as VerificationType)}>
          {VERIFICATION_TYPES.map((value) => (
            <option key={value} value={value}>
              {verificationTypeLabels[value]}
            </option>
          ))}
        </select>
      </FormField>
      <FormField
        id={urlId}
        label="Link to your document"
        hint="Upload a scan or photo to a private cloud folder (e.g. Google Drive or OneDrive), share it with view access and paste the https:// link. Direct uploads are coming soon."
      >
        <Input id={urlId} type="url" inputMode="url" placeholder="https://" value={url} onChange={(e) => setUrl(e.target.value)} required />
      </FormField>
      {url && !validUrl && <p className="text-xs text-destructive">Enter a full link starting with https://</p>}
      {alreadyPending && <p className="text-xs text-warning">You already have a {verificationTypeLabels[type]} waiting for review.</p>}
      {submit.isError && <FormError>{errorMessage(submit.error, "Could not send your document.")}</FormError>}
      <Button type="submit" className="w-full" disabled={!validUrl || alreadyPending || submit.isPending}>
        {submit.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
        Send for review
      </Button>
      <p className="text-[11px] leading-4 text-muted-foreground">Only the Jobira team can see your documents. Don't share links that anyone can edit.</p>
    </form>
  );
}

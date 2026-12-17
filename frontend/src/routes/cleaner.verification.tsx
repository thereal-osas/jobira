import { useId, useState } from "react";
import { createFileRoute } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { BadgeCheck, CheckCircle2, Loader2, ShieldCheck } from "lucide-react";
import { PortalTitle } from "@/components/jobira/portal-shell";
import { FormError, FormField, Notice, selectClassName, type NoticeValue } from "@/components/jobira/dialog";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { StatusPill } from "@/components/jobira/trust";
import { formatDate, verificationTypeLabels } from "@/lib/trust";
import { Button } from "@/components/ui/button";
import { profilesApi, verificationsApi, VERIFICATION_FILE_TYPES, VERIFICATION_MAX_BYTES, VERIFICATION_TYPES, type VerificationRequest, type VerificationType } from "@/lib/api";
import { errorMessage, isApiErrorStatus } from "@/lib/api-errors";
import { cn } from "@/lib/utils";

export const Route = createFileRoute("/cleaner/verification")({
  head: () => ({ meta: [{ title: "Verification | Jobira" }, { name: "description", content: "Get verified on Jobira so clients can book you with confidence." }] }),
  component: VerificationPage,
});

const profileBadge: Record<string, string> = {
  verified: "You're verified. Clients see a Verified badge on your profile.",
  rejected: "Not verified. Check the notes on your requests below, then send your ID again.",
  pending: "Not verified yet. Send your ID to get the Verified badge.",
};

const documentHelp: Record<VerificationType, string> = {
  id_check: "Passport, driving licence or residence permit.",
  right_to_work: "Some clients and recruiters only accept people who have this.",
  dbs_check: "Reassures clients who need help in homes with children or vulnerable adults.",
  insurance: "Your public liability insurance certificate.",
};

function VerificationPage() {
  const [notice, setNotice] = useState<NoticeValue | null>(null);
  const requests = useQuery({ queryKey: ["verifications", "mine"], queryFn: verificationsApi.listMine });
  const profile = useQuery({ queryKey: ["profile", "mine"], queryFn: profilesApi.getMine, retry: false });

  const status = profile.data?.is_verified ? "verified" : (profile.data?.verification_status ?? "pending");

  return (
    <>
      <PortalTitle title="Verification" description="Your ID is all you need to get verified. Anything else you add is optional, but it earns you points and builds trust with clients." />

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

      {requests.isSuccess && <DocumentChecklist requests={requests.data} />}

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

// The best standing of each document: approved beats waiting beats rejected.
function DocumentChecklist({ requests }: { requests: VerificationRequest[] }) {
  const statusOf = (type: VerificationType) => {
    const statuses = requests.filter((r) => r.verification_type === type).map((r) => r.status);
    return (["approved", "pending", "rejected"] as const).find((status) => statuses.includes(status)) ?? null;
  };

  return (
    <section className="dashboard-card mt-4 p-5" aria-labelledby="document-checklist">
      <h2 id="document-checklist" className="font-display font-semibold">
        What you can send
      </h2>
      <p className="mt-1 text-xs text-muted-foreground">Each approved document adds points to your Jobira level.</p>
      <ul className="mt-4 grid gap-3 sm:grid-cols-2">
        {VERIFICATION_TYPES.map((type) => {
          const status = statusOf(type);
          const required = type === "id_check";
          return (
            <li key={type} className="flex items-start gap-3 rounded-lg border border-border p-3 text-sm">
              <CheckCircle2 className={cn("mt-0.5 h-4 w-4 shrink-0", status === "approved" ? "text-brand-leaf" : "text-muted-foreground/40")} aria-hidden="true" />
              <div className="min-w-0 flex-1">
                <p className="flex flex-wrap items-center gap-2 font-semibold">
                  {verificationTypeLabels[type]}
                  <span className={cn("rounded-full px-2 py-0.5 text-[11px] font-semibold", required ? "bg-accent/10 text-accent" : "bg-secondary text-muted-foreground")}>
                    {required ? "Required" : "Optional"}
                  </span>
                </p>
                <p className="mt-0.5 text-xs text-muted-foreground">{documentHelp[type]}</p>
              </div>
              {status ? <StatusPill status={status} /> : <span className="text-xs text-muted-foreground">Not sent</span>}
            </li>
          );
        })}
      </ul>
    </section>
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
        {request.document_url && (
          <a href={request.document_url} target="_blank" rel="noopener noreferrer" className="mt-1 block truncate text-xs text-primary underline-offset-2 hover:underline">
            View document
          </a>
        )}
        {request.admin_notes && <p className="mt-2 rounded-md bg-secondary/60 p-2 text-xs">Note from Jobira: {request.admin_notes}</p>}
      </div>
      <StatusPill status={request.status} />
    </li>
  );
}

function SubmitVerification({ pendingTypes, onSubmitted }: { pendingTypes: string[]; onSubmitted: (type: VerificationType) => void }) {
  const queryClient = useQueryClient();
  const typeId = useId();
  const fileId = useId();
  const [type, setType] = useState<VerificationType>("id_check");
  const [file, setFile] = useState<File | null>(null);
  // Changing the key clears the file input after a successful upload.
  const [inputKey, setInputKey] = useState(0);

  const fileProblem = !file
    ? null
    : !VERIFICATION_FILE_TYPES.includes(file.type)
      ? "Choose a PDF, JPG or PNG file."
      : file.size > VERIFICATION_MAX_BYTES
        ? "Choose a file under 10 MB."
        : file.size === 0
          ? "That file is empty."
          : null;
  const alreadyPending = pendingTypes.includes(type);

  const submit = useMutation({
    mutationFn: (document: File) => verificationsApi.submit(type, document),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["verifications"] });
      setFile(null);
      setInputKey((key) => key + 1);
      onSubmitted(type);
    },
  });

  return (
    <form
      className="dashboard-card h-fit space-y-4 p-5"
      onSubmit={(e) => {
        e.preventDefault();
        if (file && !fileProblem && !alreadyPending) submit.mutate(file);
      }}
    >
      <h2 className="font-display font-semibold">Submit a document</h2>
      <FormField id={typeId} label="Type">
        <select id={typeId} className={selectClassName} value={type} onChange={(e) => setType(e.target.value as VerificationType)}>
          {VERIFICATION_TYPES.map((value) => (
            <option key={value} value={value}>
              {verificationTypeLabels[value]} ({value === "id_check" ? "required" : "optional"})
            </option>
          ))}
        </select>
      </FormField>
      <FormField
        id={fileId}
        label="Your document"
        hint="A clear scan or photo. PDF, JPG or PNG, up to 10 MB."
      >
        <input
          key={inputKey}
          id={fileId}
          type="file"
          accept={VERIFICATION_FILE_TYPES.join(",")}
          onChange={(e) => {
            submit.reset();
            setFile(e.target.files?.[0] ?? null);
          }}
          className="block w-full text-sm file:mr-3 file:rounded-md file:border-0 file:bg-secondary file:px-3 file:py-2 file:text-sm file:font-semibold"
          required
        />
      </FormField>
      {fileProblem && <p className="text-xs text-destructive">{fileProblem}</p>}
      {alreadyPending && <p className="text-xs text-warning">You already have a {verificationTypeLabels[type]} waiting for review.</p>}
      {submit.isError && (
        <FormError>
          {isApiErrorStatus(submit.error, 404) || isApiErrorStatus(submit.error, 405) || isApiErrorStatus(submit.error, 503)
            ? "Document uploads aren't available right now. Please try again later."
            : errorMessage(submit.error, "Could not send your document.")}
        </FormError>
      )}
      <Button type="submit" className="w-full" disabled={!file || !!fileProblem || alreadyPending || submit.isPending}>
        {submit.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
        Send for review
      </Button>
      <p className="text-[11px] leading-4 text-muted-foreground">Your document is stored privately. Only the few Jobira admins who check documents can open it.</p>
    </form>
  );
}

import { useId, useState, type ReactNode } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ChevronLeft, ChevronRight, Loader2, Search } from "lucide-react";
import { Dialog, FormError, FormField, selectClassName } from "@/components/jobira/dialog";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import {
  cleanerReportsApi,
  reportsApi,
  REPORT_TYPES,
  type CreateReportRequest,
  type ReportType,
} from "@/lib/api";
import { errorMessage, isApiErrorStatus } from "@/lib/api-errors";
import { reportTypeLabels } from "@/lib/trust";
import { cn } from "@/lib/utils";



const statusTones: Record<string, string> = {
  pending: "bg-warning/15 text-warning",
  open: "bg-warning/15 text-warning",
  reviewing: "bg-accent/10 text-accent",
  approved: "bg-soft-green text-brand-leaf",
  verified: "bg-soft-green text-brand-leaf",
  resolved: "bg-soft-green text-brand-leaf",
  active: "bg-soft-green text-brand-leaf",
  rejected: "bg-destructive/10 text-destructive",
  suspended: "bg-destructive/10 text-destructive",
  dismissed: "bg-secondary text-muted-foreground",
  closed: "bg-secondary text-muted-foreground",
  paused: "bg-secondary text-muted-foreground",
};

export function StatusPill({ status, label }: { status: string; label?: string }) {
  return (
    <span className={cn("inline-flex rounded-full px-2 py-0.5 text-[11px] font-semibold capitalize", statusTones[status] ?? "bg-secondary text-muted-foreground")}>
      {label ?? status.replace(/_/g, " ")}
    </span>
  );
}


export function SearchField({ value, onChange, placeholder, label }: { value: string; onChange: (value: string) => void; placeholder: string; label: string }) {
  return (
    <label className="relative block">
      <span className="sr-only">{label}</span>
      <Search className="pointer-events-none absolute left-3 top-2.5 h-4 w-4 text-muted-foreground" aria-hidden="true" />
      <Input value={value} onChange={(e) => onChange(e.target.value)} className="pl-9" placeholder={placeholder} type="search" />
    </label>
  );
}

export function Pager({ total, limit, offset, onChange }: { total: number; limit: number; offset: number; onChange: (offset: number) => void }) {
  if (total <= limit) return null;

  const page = Math.floor(offset / limit) + 1;
  const pages = Math.ceil(total / limit);

  return (
    <nav aria-label="Pagination" className="flex items-center justify-between border-t border-border p-3 text-xs text-muted-foreground">
      <span>
        {offset + 1}–{Math.min(offset + limit, total)} of {total}
      </span>
      <div className="flex items-center gap-1">
        <Button variant="ghost" size="sm" onClick={() => onChange(Math.max(0, offset - limit))} disabled={page <= 1} aria-label="Previous page">
          <ChevronLeft className="h-4 w-4" />
        </Button>
        <span aria-current="page">
          Page {page} of {pages}
        </span>
        <Button variant="ghost" size="sm" onClick={() => onChange(offset + limit)} disabled={page >= pages} aria-label="Next page">
          <ChevronRight className="h-4 w-4" />
        </Button>
      </div>
    </nav>
  );
}

export function DataTable({ caption, head, children, minWidth = 720 }: { caption: string; head: ReactNode; children: ReactNode; minWidth?: number }) {
  return (
    <div className="overflow-x-auto">
      <table className="w-full text-left text-xs" style={{ minWidth }}>
        <caption className="sr-only">{caption}</caption>
        <thead className="bg-muted text-muted-foreground">{head}</thead>
        <tbody>{children}</tbody>
      </table>
    </div>
  );
}

/**
 * A general report to the Jobira team (POST /reports). Any signed-in user
 * can send one; it goes to the admin Reports queue.
 */
export function ReportDialog({
  onClose,
  onSent,
  defaults,
  subject,
}: {
  onClose: () => void;
  onSent: () => void;
  defaults?: Partial<CreateReportRequest>;
  subject?: string;
}) {
  const queryClient = useQueryClient();
  const typeId = useId();
  const reasonId = useId();
  const detailsId = useId();
  const [reportType, setReportType] = useState<ReportType>(defaults?.report_type ?? "user");
  const [reason, setReason] = useState("");
  const [details, setDetails] = useState("");

  const send = useMutation({
    mutationFn: () =>
      reportsApi.create({
        reported_user_id: defaults?.reported_user_id ?? null,
        job_id: defaults?.job_id ?? null,
        booking_id: defaults?.booking_id ?? null,
        report_type: reportType,
        reason: reason.trim(),
        details: details.trim(),
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["reports", "mine"] });
      onSent();
    },
  });

  return (
    <Dialog
      kicker="Report a problem"
      title={subject ? `Report ${subject}` : "Tell us what happened"}
      onClose={onClose}
      size="md"
      footer={
        <>
          <Button variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button onClick={() => send.mutate()} disabled={!reason.trim() || send.isPending}>
            {send.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
            Send report
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <p className="text-xs leading-5 text-muted-foreground">
          Reports go to the Jobira team, not to the other person. In an emergency, call 999.
        </p>
        <FormField id={typeId} label="What is this about?">
          <select id={typeId} className={selectClassName} value={reportType} onChange={(e) => setReportType(e.target.value as ReportType)}>
            {REPORT_TYPES.map((type) => (
              <option key={type} value={type}>
                {reportTypeLabels[type]}
              </option>
            ))}
          </select>
        </FormField>
        <FormField id={reasonId} label="Reason" hint="A short summary, e.g. “Asked to be paid off the platform”.">
          <Input id={reasonId} value={reason} onChange={(e) => setReason(e.target.value)} maxLength={200} required />
        </FormField>
        <FormField id={detailsId} label="Details" hint="Optional. Dates, what was said and anything else that helps.">
          <Textarea id={detailsId} rows={4} value={details} onChange={(e) => setDetails(e.target.value)} maxLength={2000} />
        </FormField>
        {send.isError && <FormError>{errorMessage(send.error, "Could not send your report.")}</FormError>}
      </div>
    </Dialog>
  );
}

/** A client reporting a cleaner (POST /cleaner-reports/{id}), for the moderation queue. */
export function ReportCleanerDialog({ cleanerId, cleanerName, onClose, onSent }: { cleanerId: number; cleanerName: string; onClose: () => void; onSent: () => void }) {
  const reasonId = useId();
  const detailsId = useId();
  const [reason, setReason] = useState("");
  const [details, setDetails] = useState("");

  const send = useMutation({
    mutationFn: () => cleanerReportsApi.create(cleanerId, { reason: reason.trim(), details: details.trim() }),
    onSuccess: onSent,
  });

  return (
    <Dialog
      kicker="Report a cleaner"
      title={`Report ${cleanerName}`}
      onClose={onClose}
      size="md"
      footer={
        <>
          <Button variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="destructive" onClick={() => send.mutate()} disabled={!reason.trim() || send.isPending}>
            {send.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
            Send report
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <p className="text-xs leading-5 text-muted-foreground">Our team reviews every report. {cleanerName} won't see who reported them.</p>
        <FormField id={reasonId} label="Reason">
          <Input id={reasonId} value={reason} onChange={(e) => setReason(e.target.value)} maxLength={200} placeholder="e.g. Didn't turn up, unsafe behaviour" />
        </FormField>
        <FormField id={detailsId} label="Details" hint="Optional.">
          <Textarea id={detailsId} rows={4} value={details} onChange={(e) => setDetails(e.target.value)} maxLength={2000} />
        </FormField>
        {send.isError && (
          <FormError>{isApiErrorStatus(send.error, 403) ? "Only clients can report cleaners." : errorMessage(send.error, "Could not send your report.")}</FormError>
        )}
      </div>
    </Dialog>
  );
}

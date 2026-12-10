import { useId, useState } from "react";
import { createFileRoute } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Loader2 } from "lucide-react";
import { PortalTitle } from "@/components/jobira/portal-shell";
import { Dialog, FormError, FormField, Notice, selectClassName, type NoticeValue } from "@/components/jobira/dialog";
import { FilterTabs } from "@/components/jobira/bookings";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { DataTable, StatusPill } from "@/components/jobira/trust";
import { formatDate, reportTypeLabels } from "@/lib/trust";
import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";
import { adminApi, type ReportType } from "@/lib/api";
import { errorMessage } from "@/lib/api-errors";

export const Route = createFileRoute("/admin/reports")({
  head: () => ({ meta: [{ title: "Reports & moderation | Jobira Admin" }, { name: "description", content: "Review reports from Jobira users and moderate cleaners." }] }),
  component: ReportsPage,
});

type Tab = "reports" | "cleaner-reports" | "blocked";

// The two report systems accept different statuses:
// reports.isAllowedReportStatus and adminmoderation.isAllowedReportStatus.
const reportStatuses = ["open", "reviewing", "resolved", "dismissed"] as const;
const moderationStatuses = ["open", "resolved", "dismissed"] as const;

type ReviewTarget = {
  kind: "report" | "cleaner-report";
  id: number;
  title: string;
  status: string;
  notes: string;
};

function ReportsPage() {
  const [tab, setTab] = useState<Tab>("reports");
  const [openOnly, setOpenOnly] = useState(true);
  const [reviewing, setReviewing] = useState<ReviewTarget | null>(null);
  const [notice, setNotice] = useState<NoticeValue | null>(null);

  return (
    <>
      <PortalTitle title="Reports & moderation" description="Problems people have reported, and cleaners that clients have blocked." />
      <div className="flex flex-wrap items-center justify-between gap-3">
        <FilterTabs
          label="Report queues"
          value={tab}
          onChange={setTab}
          tabs={[
            { value: "reports", label: "Reports" },
            { value: "cleaner-reports", label: "Cleaner reports" },
            { value: "blocked", label: "Blocked cleaners" },
          ]}
        />
        {tab !== "blocked" && (
          <label className="flex items-center gap-2 text-sm">
            <input type="checkbox" checked={openOnly} onChange={(e) => setOpenOnly(e.target.checked)} />
            Open only
          </label>
        )}
      </div>
      {notice && <Notice notice={notice} onDismiss={() => setNotice(null)} />}

      <section className="dashboard-card mt-4">
        {tab === "reports" && <GeneralReports openOnly={openOnly} onReview={setReviewing} />}
        {tab === "cleaner-reports" && <CleanerReports openOnly={openOnly} onReview={setReviewing} />}
        {tab === "blocked" && <BlockedCleaners />}
      </section>

      {reviewing && (
        <ReviewDialog
          target={reviewing}
          onClose={() => setReviewing(null)}
          onDone={(status) => {
            setNotice({ tone: "success", text: `${reviewing.title} marked ${status}.` });
            setReviewing(null);
          }}
        />
      )}
    </>
  );
}

function Loading() {
  return (
    <div className="p-4">
      <StatePanel kind="loading" title="Loading…" />
    </div>
  );
}

function GeneralReports({ openOnly, onReview }: { openOnly: boolean; onReview: (target: ReviewTarget) => void }) {
  const reports = useQuery({ queryKey: ["admin", "reports", openOnly], queryFn: () => adminApi.listReports(openOnly ? "open" : undefined) });
  const list = reports.data ?? [];

  if (reports.isLoading) return <Loading />;
  if (reports.isError)
    return (
      <div className="p-4">
        <ErrorState error={reports.error} onRetry={() => void reports.refetch()} />
      </div>
    );
  if (list.length === 0)
    return (
      <div className="p-4">
        <StatePanel kind="empty" title={openOnly ? "No open reports" : "No reports yet"} />
      </div>
    );

  return (
    <DataTable
      caption="Reports"
      head={
        <tr>
          <th scope="col" className="px-4 py-3">Report</th>
          <th scope="col">About</th>
          <th scope="col">Status</th>
          <th scope="col">Sent</th>
          <th scope="col" className="pr-4 text-right">Actions</th>
        </tr>
      }
    >
      {list.map((report) => (
        <tr key={report.id} className="border-t border-border align-top">
          <td className="max-w-sm px-4 py-3">
            <p className="font-semibold">{report.reason}</p>
            <p className="text-muted-foreground">{reportTypeLabels[report.report_type as ReportType] ?? report.report_type}</p>
            {report.details && <p className="mt-1 whitespace-pre-wrap text-muted-foreground">{report.details}</p>}
            {report.admin_notes && <p className="mt-1 rounded bg-secondary/60 p-1.5">Note: {report.admin_notes}</p>}
          </td>
          <td className="py-3">
            From user #{report.reporter_id}
            {report.reported_user_id && <span className="block">Reported user #{report.reported_user_id}</span>}
            {report.job_id && <span className="block">Job #{report.job_id}</span>}
            {report.booking_id && <span className="block">Booking #{report.booking_id}</span>}
          </td>
          <td className="py-3">
            <StatusPill status={report.status} />
          </td>
          <td className="py-3">{formatDate(report.created_at, true)}</td>
          <td className="py-3 pr-4 text-right">
            <Button
              size="sm"
              variant="outline"
              onClick={() => onReview({ kind: "report", id: report.id, title: `Report #${report.id}`, status: report.status, notes: report.admin_notes })}
            >
              Review
            </Button>
          </td>
        </tr>
      ))}
    </DataTable>
  );
}

function CleanerReports({ openOnly, onReview }: { openOnly: boolean; onReview: (target: ReviewTarget) => void }) {
  const reports = useQuery({ queryKey: ["admin", "cleaner-reports", openOnly], queryFn: () => adminApi.listCleanerReports(openOnly ? "open" : undefined) });
  const list = reports.data ?? [];

  if (reports.isLoading) return <Loading />;
  if (reports.isError)
    return (
      <div className="p-4">
        <ErrorState error={reports.error} onRetry={() => void reports.refetch()} />
      </div>
    );
  if (list.length === 0)
    return (
      <div className="p-4">
        <StatePanel kind="empty" title={openOnly ? "No open cleaner reports" : "No cleaner reports yet"} message="Clients report cleaners from a cleaner's profile." />
      </div>
    );

  return (
    <DataTable
      caption="Cleaner reports"
      head={
        <tr>
          <th scope="col" className="px-4 py-3">Report</th>
          <th scope="col">Cleaner</th>
          <th scope="col">Status</th>
          <th scope="col">Sent</th>
          <th scope="col" className="pr-4 text-right">Actions</th>
        </tr>
      }
    >
      {list.map((report) => (
        <tr key={report.id} className="border-t border-border align-top">
          <td className="max-w-sm px-4 py-3">
            <p className="font-semibold">{report.reason}</p>
            <p className="text-muted-foreground">From client #{report.client_id}</p>
            {report.details && <p className="mt-1 whitespace-pre-wrap text-muted-foreground">{report.details}</p>}
            {report.admin_notes && <p className="mt-1 rounded bg-secondary/60 p-1.5">Note: {report.admin_notes}</p>}
          </td>
          <td className="py-3">Cleaner #{report.cleaner_id}</td>
          <td className="py-3">
            <StatusPill status={report.status} />
            {report.resolved_at && <span className="mt-1 block text-muted-foreground">{formatDate(report.resolved_at)}</span>}
          </td>
          <td className="py-3">{formatDate(report.created_at, true)}</td>
          <td className="py-3 pr-4 text-right">
            <Button
              size="sm"
              variant="outline"
              onClick={() => onReview({ kind: "cleaner-report", id: report.id, title: `Cleaner report #${report.id}`, status: report.status, notes: report.admin_notes })}
            >
              Review
            </Button>
          </td>
        </tr>
      ))}
    </DataTable>
  );
}

function BlockedCleaners() {
  const blocks = useQuery({ queryKey: ["admin", "blocked-cleaners"], queryFn: adminApi.listBlockedCleaners });
  const list = blocks.data ?? [];

  if (blocks.isLoading) return <Loading />;
  if (blocks.isError)
    return (
      <div className="p-4">
        <ErrorState error={blocks.error} onRetry={() => void blocks.refetch()} />
      </div>
    );
  if (list.length === 0)
    return (
      <div className="p-4">
        <StatePanel kind="empty" title="No cleaners have been blocked" />
      </div>
    );

  // A cleaner blocked by several clients is worth a closer look.
  const counts = list.reduce<Record<number, number>>((acc, block) => ({ ...acc, [block.cleaner_id]: (acc[block.cleaner_id] ?? 0) + 1 }), {});

  return (
    <DataTable
      caption="Blocked cleaners"
      minWidth={560}
      head={
        <tr>
          <th scope="col" className="px-4 py-3">Cleaner</th>
          <th scope="col">Blocked by</th>
          <th scope="col">Reason</th>
          <th scope="col">Date</th>
        </tr>
      }
    >
      {list.map((block) => (
        <tr key={block.id} className="border-t border-border align-top">
          <td className="px-4 py-3">
            Cleaner #{block.cleaner_id}
            {counts[block.cleaner_id] > 1 && <span className="ml-2 rounded-full bg-warning/15 px-2 py-0.5 text-[11px] font-semibold text-warning">Blocked {counts[block.cleaner_id]}×</span>}
          </td>
          <td className="py-3">Client #{block.client_id}</td>
          <td className="max-w-sm py-3">{block.reason || <span className="text-muted-foreground">No reason given</span>}</td>
          <td className="py-3">{formatDate(block.created_at)}</td>
        </tr>
      ))}
    </DataTable>
  );
}

function ReviewDialog({ target, onClose, onDone }: { target: ReviewTarget; onClose: () => void; onDone: (status: string) => void }) {
  const queryClient = useQueryClient();
  const statusId = useId();
  const notesId = useId();
  const statuses: readonly string[] = target.kind === "report" ? reportStatuses : moderationStatuses;
  const [status, setStatus] = useState(statuses.includes(target.status) && target.status !== "open" ? target.status : statuses[1]);
  const [notes, setNotes] = useState(target.notes);

  const save = useMutation({
    mutationFn: async () => {
      if (target.kind === "report") {
        await adminApi.reviewReport(target.id, status as (typeof reportStatuses)[number], notes.trim());
      } else {
        await adminApi.updateCleanerReport(target.id, status as (typeof moderationStatuses)[number], notes.trim());
      }
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["admin", target.kind === "report" ? "reports" : "cleaner-reports"] });
      void queryClient.invalidateQueries({ queryKey: ["admin", "analytics"] });
      onDone(status);
    },
  });

  return (
    <Dialog
      kicker="Review"
      title={target.title}
      onClose={onClose}
      size="md"
      footer={
        <>
          <Button variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button onClick={() => save.mutate()} disabled={save.isPending}>
            {save.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
            Save
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <FormField id={statusId} label="Status">
          <select id={statusId} className={selectClassName} value={status} onChange={(e) => setStatus(e.target.value)}>
            {statuses.map((value) => (
              <option key={value} value={value} className="capitalize">
                {value}
              </option>
            ))}
          </select>
        </FormField>
        <FormField id={notesId} label="Notes" hint={target.kind === "report" ? "The person who sent the report can see this." : "Visible to admins only."}>
          <Textarea id={notesId} rows={4} value={notes} onChange={(e) => setNotes(e.target.value)} maxLength={2000} />
        </FormField>
        <p className="text-xs text-muted-foreground">To act on an account, suspend it from the Users page.</p>
        {save.isError && <FormError>{errorMessage(save.error, "Could not save the review.")}</FormError>}
      </div>
    </Dialog>
  );
}

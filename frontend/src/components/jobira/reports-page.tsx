import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Flag } from "lucide-react";
import { PortalTitle } from "@/components/jobira/portal-shell";
import { Notice, type NoticeValue } from "@/components/jobira/dialog";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { ReportDialog, StatusPill } from "@/components/jobira/trust";
import { formatDate, reportTypeLabels } from "@/lib/trust";
import { Button } from "@/components/ui/button";
import { cleanerReportsApi, reportsApi, type ReportType, type UserRole } from "@/lib/api";
import { useCleanerNames } from "@/lib/cleaner-names";

export function MyReportsPage({ role }: { role: UserRole }) {
  const [reporting, setReporting] = useState(false);
  const [notice, setNotice] = useState<NoticeValue | null>(null);

  return (
    <>
      <PortalTitle
        title="Reports"
        description="Tell the Jobira team about a problem with a person, job, booking or message, and follow what happens next."
        action={
          <Button onClick={() => setReporting(true)}>
            <Flag className="h-4 w-4" />
            Report a problem
          </Button>
        }
      />
      {notice && <Notice notice={notice} onDismiss={() => setNotice(null)} />}

      <div className="mt-4 space-y-4">
        <GeneralReports />
        {role === "client" && <CleanerReports />}
      </div>

      {reporting && (
        <ReportDialog
          onClose={() => setReporting(false)}
          onSent={() => {
            setReporting(false);
            setNotice({ tone: "success", text: "Thanks. Your report has been sent to the Jobira team." });
          }}
        />
      )}
    </>
  );
}

function GeneralReports() {
  const reports = useQuery({ queryKey: ["reports", "mine"], queryFn: reportsApi.listMine });

  return (
    <section className="dashboard-card" aria-labelledby="my-reports">
      <h2 id="my-reports" className="border-b border-border p-4 font-display font-semibold">
        Reports you've sent
      </h2>
      {reports.isLoading ? (
        <div className="p-4">
          <StatePanel kind="loading" title="Loading your reports…" compact />
        </div>
      ) : reports.isError ? (
        <div className="p-4">
          <ErrorState error={reports.error} onRetry={() => void reports.refetch()} compact />
        </div>
      ) : (reports.data ?? []).length === 0 ? (
        <div className="p-4">
          <StatePanel kind="empty" title="No reports" message="If something goes wrong, use “Report a problem” and our team will look into it." compact />
        </div>
      ) : (
        <ul className="divide-y divide-border">
          {(reports.data ?? []).map((report) => (
            <li key={report.id} className="flex flex-wrap items-start justify-between gap-3 p-4 text-sm">
              <div className="min-w-0">
                <p className="font-semibold">{report.reason}</p>
                <p className="text-xs text-muted-foreground">
                  {reportTypeLabels[report.report_type as ReportType] ?? report.report_type} · Sent {formatDate(report.created_at)}
                  {report.booking_id && ` · Booking #${report.booking_id}`}
                  {report.job_id && ` · Job #${report.job_id}`}
                </p>
                {report.details && <p className="mt-1 text-xs text-muted-foreground">{report.details}</p>}
                {report.admin_notes && <p className="mt-2 rounded-md bg-secondary/60 p-2 text-xs">Reply from Jobira: {report.admin_notes}</p>}
              </div>
              <StatusPill status={report.status} />
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

function CleanerReports() {
  const reports = useQuery({ queryKey: ["cleaner-reports", "mine"], queryFn: cleanerReportsApi.listMine });
  const list = reports.data ?? [];
  const nameOf = useCleanerNames(list.map((report) => report.cleaner_id));

  if (reports.isLoading || (!reports.isError && list.length === 0)) return null;

  return (
    <section className="dashboard-card" aria-labelledby="cleaner-reports">
      <h2 id="cleaner-reports" className="border-b border-border p-4 font-display font-semibold">
        Cleaners you've reported
      </h2>
      {reports.isError ? (
        <div className="p-4">
          <ErrorState error={reports.error} onRetry={() => void reports.refetch()} compact />
        </div>
      ) : (
        <ul className="divide-y divide-border">
          {list.map((report) => (
            <li key={report.id} className="flex flex-wrap items-start justify-between gap-3 p-4 text-sm">
              <div className="min-w-0">
                <p className="font-semibold">{report.reason}</p>
                <p className="text-xs text-muted-foreground">
                  {nameOf(report.cleaner_id)} · Sent {formatDate(report.created_at)}
                </p>
                {report.details && <p className="mt-1 text-xs text-muted-foreground">{report.details}</p>}
              </div>
              <StatusPill status={report.status} />
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

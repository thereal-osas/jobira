import { useState } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  BarChart3,
  CalendarCheck,
  Check,
  CheckCircle2,
  Clock3,
  CreditCard,
  Download,
  ExternalLink,
  Eye,
  FileCheck2,
  Flag,
  Loader2,
  MapPin,
  MessageCircle,
  MoreHorizontal,
  PoundSterling,
  Search,
  Send,
  Settings,
  ShieldCheck,
  Star,
  TrendingUp,
  UserRound,
  Users,
  X,
} from "lucide-react";
import { MetricGrid, MiniChart, PortalTitle } from "./portal-shell";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  adminApi,
  jobsApi,
  chatApi,
  type VerificationRequest,
  type ReportItem,
  type ConversationSummary,
  type Message,
} from "@/lib/api";

type JobRow = [string, string, string, string, string, string, string, string];
const fallbackJobs: JobRow[] = [
  ["#231", "End of tenancy clean", "John Smith", "London", "End of tenancy", "£120", "Open", "8"],
  ["#230", "Regular home clean", "Emma Patel", "Stratford", "Domestic", "£60", "Open", "3"],
  ["#229", "Airbnb turnover", "Michael Roberts", "Canary Wharf", "Airbnb", "£80", "Open", "11"],
  ["#228", "Office cleaning", "Sophie Lee", "Hackney", "Commercial", "£150", "In progress", "5"],
  ["#227", "Deep clean", "David Turner", "Ilford", "One-off", "£100", "Open", "4"],
  ["#226", "Weekly domestic clean", "Aisha Khan", "Barking", "Domestic", "£55", "Completed", "6"],
];

export function AdminJobsPage() {
  const [selected, setSelected] = useState(0);
  const [query, setQuery] = useState("");
  const [statuses, setStatuses] = useState<Record<string, string>>({});

  const { data: liveJobs = [] } = useQuery({
    queryKey: ["admin", "all-jobs"],
    queryFn: () => jobsApi.list(),
  });

  const jobs: JobRow[] =
    liveJobs.length > 0
      ? liveJobs.map((j) => [
          `#${j.id}`,
          j.title,
          `Client #${j.client_id}`,
          j.location,
          j.job_type.replace("_", " "),
          `£${j.budget}`,
          j.status ? j.status.charAt(0).toUpperCase() + j.status.slice(1) : "Open",
          "3",
        ])
      : fallbackJobs;

  const visible = jobs.filter((job) =>
    `${job[1]} ${job[2]} ${job[3]}`.toLowerCase().includes(query.toLowerCase())
  );
  const job = jobs[selected] ?? jobs[0];
  if (!job) return null;

  return (
    <>
      <PortalTitle
        title="Jobs"
        description="Review, edit, approve or remove every listing on the platform."
      />
      <MetricGrid
        items={[
          { label: "Total jobs", value: String(jobs.length > 10 ? jobs.length : 1287), note: "↑ 14%", icon: FileCheck2, tone: "blue" },
          { label: "Open jobs", value: "742", note: "↑ 22%", icon: CheckCircle2 },
          { label: "In progress", value: "318", note: "↑ 6%", icon: Clock3, tone: "violet" },
          { label: "Completed", value: "201", note: "↑ 12%", icon: ShieldCheck, tone: "blue" },
          { label: "Reported", value: "26", note: "↓ 4%", icon: AlertTriangle, tone: "orange" },
        ]}
      />
      <section className="dashboard-card mt-4 p-3">
        <div className="grid gap-3 lg:grid-cols-[1.6fr_repeat(4,1fr)_auto]">
          <label className="relative">
            <Search className="absolute left-3 top-2.5 h-4 w-4 text-muted-foreground" />
            <Input
              value={query}
              onChange={(event) => setQuery(event.target.value)}
              className="pl-9"
              placeholder="Title, client or location..."
            />
          </label>
          {["All types", "All listings", "All statuses", "All locations"].map((label) => (
            <select key={label} className="h-9 rounded-md border border-input bg-background px-3 text-xs">
              <option>{label}</option>
            </select>
          ))}
          <Button variant="outline" size="sm" onClick={() => setQuery("")}>
            Reset
          </Button>
        </div>
      </section>
      <div className="mt-4 grid gap-4 xl:grid-cols-[1fr_320px]">
        <section className="dashboard-card overflow-hidden">
          <div className="flex items-center justify-between border-b border-border p-4">
            <h2 className="font-display font-semibold">Jobs ({visible.length})</h2>
            <Button variant="outline" size="sm">
              <Download />
              Export
            </Button>
          </div>
          <div className="overflow-x-auto">
            <table className="w-full min-w-[830px] text-left text-xs">
              <thead className="bg-muted text-muted-foreground">
                <tr>
                  <th className="px-4 py-3">#</th>
                  <th>Title</th>
                  <th>Client</th>
                  <th>Location</th>
                  <th>Type</th>
                  <th>Budget</th>
                  <th>Status</th>
                  <th>Applications</th>
                  <th className="pr-4 text-right">Actions</th>
                </tr>
              </thead>
              <tbody>
                {visible.map((row) => {
                  const index = jobs.indexOf(row);
                  return (
                    <tr
                      key={row[0]}
                      onClick={() => setSelected(index)}
                      className={
                        index === selected
                          ? "border-t border-border bg-secondary/60 cursor-pointer"
                          : "border-t border-border hover:bg-muted/50 cursor-pointer"
                      }
                    >
                      <td className="px-4 py-3 font-semibold">{row[0]}</td>
                      <td className="font-semibold">{row[1]}</td>
                      <td>{row[2]}</td>
                      <td>{row[3]}</td>
                      <td>{row[4]}</td>
                      <td>{row[5]}</td>
                      <td>
                        <span className="rounded-sm bg-soft-green px-2 py-1 text-brand-leaf font-semibold">
                          {statuses[row[0]] ?? row[6]}
                        </span>
                      </td>
                      <td>{row[7]}</td>
                      <td className="pr-4 text-right">
                        <Button size="icon" variant="ghost" aria-label={`Actions for ${row[1]}`}>
                          <MoreHorizontal />
                        </Button>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </section>
        <aside className="dashboard-card h-fit p-5 xl:sticky xl:top-24">
          <div className="flex items-center justify-between">
            <span className="rounded-sm bg-soft-green px-2 py-1 text-xs text-brand-leaf font-semibold">
              {statuses[job[0]] ?? job[6]}
            </span>
            <strong className="text-xs text-muted-foreground">{job[0]}</strong>
          </div>
          <h2 className="mt-4 font-display text-xl font-semibold">{job[1]}</h2>
          <p className="mt-2 flex items-center gap-2 text-xs text-muted-foreground">
            <MapPin className="h-4 w-4" />
            {job[3]}
          </p>
          <dl className="my-5 grid grid-cols-2 gap-3 border-y border-border py-4 text-xs">
            <dt className="text-muted-foreground">Type</dt>
            <dd>{job[4]}</dd>
            <dt className="text-muted-foreground">Budget</dt>
            <dd>{job[5]}</dd>
            <dt className="text-muted-foreground">Applications</dt>
            <dd>{job[7]}</dd>
            <dt className="text-muted-foreground">Client</dt>
            <dd>{job[2]}</dd>
          </dl>
          <p className="text-xs leading-5 text-muted-foreground">
            Full service clean with supplies included. Verified professional listing.
          </p>
          <Button className="mt-5 w-full">
            <Eye />
            View job details
          </Button>
          <Button
            className="mt-2 w-full"
            variant="outline"
            onClick={() => setStatuses((current) => ({ ...current, [job[0]]: "In review" }))}
          >
            Mark in review
          </Button>
          <Button
            className="mt-2 w-full"
            variant="destructive"
            onClick={() => setStatuses((current) => ({ ...current, [job[0]]: "Removed" }))}
          >
            Remove listing
          </Button>
        </aside>
      </div>
    </>
  );
}

type ProfessionalRow = [string, string, string, string, string, string, string, string];
const professionals: ProfessionalRow[] = [
  ["SM", "Sarah M.", "Individual", "East London", "4.9", "248", "98%", "Active"],
  ["CP", "CleanPro Ltd", "Company", "London", "4.8", "312", "96%", "Active"],
  ["DK", "Daniel K.", "Individual", "Stratford", "4.8", "189", "97%", "Active"],
  ["ST", "Sparkle Team", "Company", "Barking", "4.7", "276", "95%", "Active"],
  ["MT", "Maria T.", "Individual", "Canary Wharf", "4.7", "164", "94%", "Active"],
  ["JR", "James R.", "Individual", "Hackney", "4.6", "142", "92%", "Active"],
];

export function AdminReputationPage() {
  const [selected, setSelected] = useState(0);
  const profile = professionals[selected] ?? professionals[0];
  if (!profile) return null;
  return (
    <>
      <PortalTitle
        title="Reputation"
        description="Review performance, ratings, verification status and moderation data."
      />
      <MetricGrid
        items={[
          { label: "Professionals", value: "892", note: "↑ 14%", icon: Users, tone: "orange" },
          { label: "Average rating", value: "4.6", note: "+0.2", icon: Star, tone: "orange" },
          { label: "Verified", value: "721", note: "81%", icon: CheckCircle2 },
          { label: "Completed jobs", value: "12,384", note: "↑ 28%", icon: CalendarCheck, tone: "blue" },
        ]}
      />
      <div className="mt-4 grid gap-4 xl:grid-cols-[1fr_330px]">
        <section className="dashboard-card overflow-hidden">
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border p-4">
            <div className="flex gap-4 text-xs font-semibold">
              <span className="text-accent">All professionals</span>
              <span className="text-muted-foreground">Individuals</span>
              <span className="text-muted-foreground">Companies</span>
            </div>
            <Button variant="outline" size="sm">
              <Download />
              Export
            </Button>
          </div>
          <div className="grid gap-3 p-3 md:grid-cols-[1.5fr_repeat(3,1fr)]">
            <Input placeholder="Search by name or location..." />
            {["All locations", "All types", "Reputation score"].map((label) => (
              <select key={label} className="h-9 rounded-md border border-input bg-background px-3 text-xs">
                <option>{label}</option>
              </select>
            ))}
          </div>
          <div className="overflow-x-auto">
            <table className="w-full min-w-[720px] text-left text-xs">
              <thead className="bg-muted text-muted-foreground">
                <tr>
                  <th className="px-4 py-3">#</th>
                  <th>Name</th>
                  <th>Type</th>
                  <th>Location</th>
                  <th>Rating</th>
                  <th>Jobs</th>
                  <th>Completion</th>
                  <th>Status</th>
                </tr>
              </thead>
              <tbody>
                {professionals.map((row, index) => (
                  <tr
                    key={row[1]}
                    onClick={() => setSelected(index)}
                    className={
                      selected === index
                        ? "border-t border-border bg-secondary/60 cursor-pointer"
                        : "border-t border-border hover:bg-muted/50 cursor-pointer"
                    }
                  >
                    <td className="px-4 py-3">{index + 1}</td>
                    <td>
                      <div className="flex items-center gap-2">
                        <span className="flex h-8 w-8 items-center justify-center rounded-full bg-muted font-bold">
                          {row[0]}
                        </span>
                        <strong>{row[1]}</strong>
                      </div>
                    </td>
                    <td>{row[2]}</td>
                    <td>{row[3]}</td>
                    <td className="text-warning font-semibold">★ {row[4]}</td>
                    <td>{row[5]}</td>
                    <td className="text-brand-leaf font-semibold">{row[6]}</td>
                    <td>
                      <span className="rounded-sm bg-soft-green px-2 py-1 text-brand-leaf font-semibold">
                        {row[7]}
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
        <aside className="dashboard-card h-fit p-5 xl:sticky xl:top-24">
          <div className="flex items-center gap-3">
            <span className="flex h-14 w-14 items-center justify-center rounded-full bg-secondary font-bold">
              {profile[0]}
            </span>
            <div>
              <h2 className="font-display font-semibold">{profile[1]}</h2>
              <p className="text-xs text-muted-foreground">
                {profile[2]} · {profile[3]}
              </p>
            </div>
          </div>
          <section className="mt-5 rounded-md border border-border p-4">
            <p className="text-xs font-semibold">Reputation score</p>
            <div className="mt-2 flex items-end justify-between">
              <strong className="font-display text-3xl">
                {profile[4]} <small className="text-sm text-muted-foreground">/ 5.0</small>
              </strong>
              <span className="text-xs font-bold text-brand-leaf">+0.4</span>
            </div>
          </section>
          <div className="mt-3 grid grid-cols-2 gap-2 text-xs">
            {[
              ["Completed", profile[5]],
              ["Repeat clients", "72"],
              ["Completion", profile[6]],
              ["Response", "1.2h"],
            ].map(([label, value]) => (
              <div key={label} className="rounded-md border border-border p-3">
                <strong>{value}</strong>
                <p className="mt-1 text-muted-foreground">{label}</p>
              </div>
            ))}
          </div>
          <section className="mt-3 rounded-md border border-border p-4">
            <div className="flex justify-between">
              <strong className="text-xs">Verification</strong>
              <span className="text-xs text-brand-leaf font-semibold">3 of 3 verified</span>
            </div>
            {["Identity", "Right to work", "DBS check"].map((item) => (
              <p key={item} className="mt-3 flex items-center justify-between text-xs">
                <span>{item}</span>
                <span className="flex items-center gap-1 text-brand-leaf font-semibold">
                  <Check className="h-3 w-3" />
                  Verified
                </span>
              </p>
            ))}
          </section>
          <Button className="mt-4 w-full" variant="outline">
            View full profile
          </Button>
          <Button className="mt-2 w-full" variant="destructive">
            Suspend user
          </Button>
        </aside>
      </div>
    </>
  );
}

type AdminListPageProps = { kind: "bookings" | "payments" | "verification" };
type ConfigRow = string[];
type ListConfig = {
  title: string;
  description: string;
  metrics: [string, string][];
  headers: string[];
  rows: ConfigRow[];
};

const fallbackAdminListConfig: Record<AdminListPageProps["kind"], ListConfig> = {
  bookings: {
    title: "Bookings",
    description: "Track scheduled, completed and cancelled bookings.",
    metrics: [
      ["Total bookings", "624"],
      ["Upcoming", "86"],
      ["Completed", "498"],
      ["Cancelled", "40"],
    ],
    headers: ["Booking", "Client", "Professional", "Date", "Value", "Status"],
    rows: [
      ["#BK-2048", "Sarah M.", "Daniel K.", "12 Aug, 10:00", "£60", "Confirmed"],
      ["#BK-2047", "Emma Patel", "CleanPro Ltd", "12 Aug, 13:30", "£95", "Pending"],
      ["#BK-2046", "John Smith", "Maria T.", "11 Aug, 09:00", "£120", "Completed"],
      ["#BK-2045", "Aisha Khan", "James R.", "10 Aug, 16:00", "£75", "Cancelled"],
    ],
  },
  payments: {
    title: "Payments",
    description: "Monitor transactions, platform fees, refunds and payouts.",
    metrics: [
      ["Gross volume", "£84.2k"],
      ["Platform fees", "£8.4k"],
      ["Pending payouts", "£12.6k"],
      ["Refunded", "£1.2k"],
    ],
    headers: ["Transaction", "Customer", "Professional", "Date", "Amount", "Status"],
    rows: [
      ["#TX-92841", "Sarah M.", "Daniel K.", "12 Aug 2026", "£60", "Paid"],
      ["#TX-92840", "Emma Patel", "CleanPro Ltd", "12 Aug 2026", "£95", "Processing"],
      ["#TX-92839", "John Smith", "Maria T.", "11 Aug 2026", "£120", "Paid"],
      ["#TX-92838", "Aisha Khan", "James R.", "10 Aug 2026", "£75", "Refunded"],
    ],
  },
  verification: {
    title: "Verification",
    description: "Review identity, eligibility and background-check submissions.",
    metrics: [
      ["Pending review", "28"],
      ["Verified", "721"],
      ["Needs action", "14"],
      ["Rejected", "9"],
    ],
    headers: ["Applicant", "Document Type", "Submitted", "Document Link", "Risk", "Status"],
    rows: [
      ["Sarah M. (#1)", "Passport ID", "12 Aug 2026", "View Doc", "Low", "Pending"],
      ["CleanPro Ltd (#2)", "Insurance Cert", "12 Aug 2026", "View Doc", "Low", "Approved"],
      ["Maria T. (#3)", "Right to Work", "11 Aug 2026", "View Doc", "Medium", "Pending"],
      ["James R. (#4)", "DBS Certificate", "10 Aug 2026", "View Doc", "Low", "Pending"],
    ],
  },
};

export function AdminListPage({ kind }: AdminListPageProps) {
  const queryClient = useQueryClient();
  const [selected, setSelected] = useState(0);
  const [actionMessage, setActionMessage] = useState<string | null>(null);

  // Live verifications query if kind === "verification"
  const { data: liveVerifications = [] } = useQuery<VerificationRequest[]>({
    queryKey: ["admin", "verifications"],
    queryFn: () => adminApi.listVerifications(),
    enabled: kind === "verification",
  });

  // Verification Review mutation
  const reviewVerificationMutation = useMutation({
    mutationFn: async ({ id, status }: { id: number; status: string }) => {
      return adminApi.reviewVerification(id, status, `Reviewed as ${status} by admin`);
    },
    onSuccess: (updated) => {
      setActionMessage(`Verification #${updated.id} status changed to ${updated.status}.`);
      void queryClient.invalidateQueries({ queryKey: ["admin", "verifications"] });
      void queryClient.invalidateQueries({ queryKey: ["admin", "dashboard-analytics"] });
    },
    onError: (err: any) => {
      setActionMessage(err?.message || "Failed to update verification status.");
    },
  });

  const baseConfig = fallbackAdminListConfig[kind];
  let currentRows: ConfigRow[] = baseConfig.rows;

  if (kind === "verification" && liveVerifications.length > 0) {
    currentRows = liveVerifications.map((v) => [
      `User #${v.user_id}`,
      v.verification_type.replaceAll("_", " "),
      new Date(v.created_at).toLocaleDateString("en-GB"),
      v.document_url || "Submitted",
      "Low",
      v.status.charAt(0).toUpperCase() + v.status.slice(1),
    ]);
  }

  const icons = [CalendarCheck, CheckCircle2, Clock3, AlertTriangle];
  const selectedRow = currentRows[selected] ?? currentRows[0];
  const selectedVerification = liveVerifications[selected];

  const handleApprove = () => {
    if (kind === "verification" && selectedVerification) {
      reviewVerificationMutation.mutate({ id: selectedVerification.id, status: "approved" });
    } else {
      setActionMessage("Status updated to Approved.");
    }
  };

  const handleReject = () => {
    if (kind === "verification" && selectedVerification) {
      reviewVerificationMutation.mutate({ id: selectedVerification.id, status: "rejected" });
    } else {
      setActionMessage("Status updated to Rejected.");
    }
  };

  if (!selectedRow) return null;

  return (
    <>
      <PortalTitle
        title={baseConfig.title}
        description={baseConfig.description}
        action={
          <Button variant="outline">
            <Download />
            Export
          </Button>
        }
      />
      <MetricGrid
        items={baseConfig.metrics.map(([label, value], index) => ({
          label,
          value,
          note: index === 3 ? "↓ 4%" : "↑ 12%",
          icon: icons[index] ?? CheckCircle2,
          tone: index === 3 ? "orange" : index === 0 ? "blue" : "green",
        }))}
      />

      {actionMessage && (
        <div className="mt-4 flex items-center justify-between rounded-lg border border-primary/30 bg-primary/10 p-3 text-xs text-primary">
          <span>{actionMessage}</span>
          <button onClick={() => setActionMessage(null)} className="font-bold underline">
            Dismiss
          </button>
        </div>
      )}

      <section className="dashboard-card mt-4 p-3">
        <div className="grid gap-3 md:grid-cols-[1.7fr_repeat(3,1fr)_auto]">
          <Input placeholder={`Search ${baseConfig.title.toLowerCase()}...`} />
          {["All statuses", "All dates", "All locations"].map((label) => (
            <select key={label} className="h-9 rounded-md border border-input bg-background px-3 text-xs">
              <option>{label}</option>
            </select>
          ))}
          <Button variant="outline" size="sm">
            Reset
          </Button>
        </div>
      </section>

      <div className="mt-4 grid gap-4 xl:grid-cols-[1fr_300px]">
        <section className="dashboard-card overflow-hidden">
          <div className="overflow-x-auto">
            <table className="w-full min-w-[700px] text-left text-xs">
              <thead className="bg-muted text-muted-foreground">
                <tr>
                  {baseConfig.headers.map((header, index) => (
                    <th key={header} className={index === 0 ? "px-4 py-3" : "py-3"}>
                      {header}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {currentRows.map((item, index) => (
                  <tr
                    key={item[0] + index}
                    onClick={() => setSelected(index)}
                    className={
                      selected === index
                        ? "border-t border-border bg-secondary/60 cursor-pointer"
                        : "border-t border-border hover:bg-muted/50 cursor-pointer"
                    }
                  >
                    {item.map((cell, cellIndex) => (
                      <td
                        key={`${item[0]}-${cellIndex}`}
                        className={cellIndex === 0 ? "px-4 py-4 font-semibold" : "py-4"}
                      >
                        {cellIndex === item.length - 1 ? (
                          <span
                            className={`rounded-sm px-2 py-1 font-semibold ${
                              cell.toLowerCase() === "approved" || cell.toLowerCase() === "confirmed" || cell.toLowerCase() === "paid"
                                ? "bg-soft-green text-brand-leaf"
                                : cell.toLowerCase() === "pending" || cell.toLowerCase() === "processing"
                                ? "bg-warning/20 text-warning"
                                : "bg-destructive/15 text-destructive"
                            }`}
                          >
                            {cell}
                          </span>
                        ) : (
                          cell
                        )}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>

        <aside className="dashboard-card h-fit p-5">
          <p className="section-kicker">Selected record</p>
          <h2 className="mt-3 font-display text-lg font-semibold">{selectedRow[0]}</h2>
          <dl className="mt-5 space-y-3 text-xs">
            {baseConfig.headers.slice(1).map((header, index) => (
              <div key={header} className="flex justify-between border-b border-border pb-3">
                <dt className="text-muted-foreground">{header}</dt>
                <dd className="font-semibold">{selectedRow[index + 1]}</dd>
              </div>
            ))}
          </dl>

          {selectedVerification?.document_url && (
            <div className="mt-4 rounded-md border border-border p-3">
              <p className="text-[11px] font-semibold text-muted-foreground">Document File</p>
              <a
                href={selectedVerification.document_url}
                target="_blank"
                rel="noreferrer"
                className="mt-1 flex items-center gap-1.5 text-xs text-primary underline"
              >
                <ExternalLink className="h-3.5 w-3.5" />
                Open Document Attachment
              </a>
            </div>
          )}

          <div className="mt-5 space-y-2">
            <Button
              className="w-full gap-1.5"
              disabled={reviewVerificationMutation.isPending}
              onClick={handleApprove}
            >
              {reviewVerificationMutation.isPending ? (
                <Loader2 className="h-4 w-4 animate-spin" />
              ) : (
                <Check className="h-4 w-4" />
              )}
              Approve
            </Button>
            <Button
              className="w-full gap-1.5"
              variant="outline"
              disabled={reviewVerificationMutation.isPending}
              onClick={handleReject}
            >
              <X className="h-4 w-4 text-destructive" />
              Reject / Request Action
            </Button>
          </div>
        </aside>
      </div>
    </>
  );
}

export function AdminReportsPage() {
  const queryClient = useQueryClient();
  const [selectedReportId, setSelectedReportId] = useState<number | null>(null);
  const [statusMsg, setStatusMsg] = useState<string | null>(null);

  const { data: reports = [] } = useQuery<ReportItem[]>({
    queryKey: ["admin", "reports"],
    queryFn: () => adminApi.listReports(),
  });

  const reviewReportMutation = useMutation({
    mutationFn: async ({ id, status }: { id: number; status: string }) => {
      return adminApi.reviewReport(id, status, `Moderated as ${status} by admin.`);
    },
    onSuccess: (updated) => {
      setStatusMsg(`Report #${updated.id} marked as ${updated.status}.`);
      void queryClient.invalidateQueries({ queryKey: ["admin", "reports"] });
      void queryClient.invalidateQueries({ queryKey: ["admin", "dashboard-analytics"] });
    },
    onError: (err: any) => {
      setStatusMsg(err?.message || "Failed to update report.");
    },
  });

  const fallbackReports: ReportItem[] = [
    {
      id: 101,
      reporter_id: 12,
      reported_user_id: 34,
      job_id: null,
      booking_id: null,
      report_type: "cleaner_conduct",
      reason: "No show for scheduled booking",
      details: "Cleaner did not arrive at the agreed start time and did not reply to messages.",
      status: "open",
      admin_notes: "",
      reviewed_by: null,
      reviewed_at: null,
      created_at: new Date(Date.now() - 3600000 * 5).toISOString(),
      updated_at: new Date(Date.now() - 3600000 * 5).toISOString(),
    },
    {
      id: 102,
      reporter_id: 15,
      reported_user_id: null,
      job_id: 88,
      booking_id: null,
      report_type: "job_listing",
      reason: "Misleading budget and job scope",
      details: "Client requested commercial deep clean but listed as 1-bedroom domestic clean.",
      status: "open",
      admin_notes: "",
      reviewed_by: null,
      reviewed_at: null,
      created_at: new Date(Date.now() - 3600000 * 24).toISOString(),
      updated_at: new Date(Date.now() - 3600000 * 24).toISOString(),
    },
  ];

  const activeList = reports.length > 0 ? reports : fallbackReports;
  const activeReport = activeList.find((r) => r.id === selectedReportId) ?? activeList[0];

  return (
    <>
      <PortalTitle
        title="Reports & Moderation"
        description="Understand marketplace safety, resolve reported disputes and monitor compliance."
        action={
          <Button variant="outline">
            <Download />
            Export report
          </Button>
        }
      />
      <MetricGrid
        items={[
          { label: "Gross value", value: "£84.2k", note: "↑ 18%", icon: PoundSterling, tone: "blue" },
          { label: "Completion rate", value: "94.8%", note: "+2.1%", icon: TrendingUp },
          { label: "Active clients", value: "356", note: "↑ 8%", icon: Users, tone: "violet" },
          { label: "Open reports", value: String(activeList.filter((r) => r.status === "open").length), note: "Requires review", icon: Flag, tone: "orange" },
        ]}
      />

      {statusMsg && (
        <div className="mt-4 flex items-center justify-between rounded-lg border border-primary/30 bg-primary/10 p-3 text-xs text-primary">
          <span>{statusMsg}</span>
          <button onClick={() => setStatusMsg(null)} className="font-bold underline">
            Dismiss
          </button>
        </div>
      )}

      <div className="mt-4 grid gap-4 xl:grid-cols-[1fr_320px]">
        {/* Reports Table */}
        <section className="dashboard-card overflow-hidden">
          <div className="border-b border-border p-4">
            <h2 className="font-display font-semibold">Moderation Reports ({activeList.length})</h2>
          </div>
          <div className="overflow-x-auto">
            <table className="w-full min-w-[650px] text-left text-xs">
              <thead className="bg-muted text-muted-foreground">
                <tr>
                  <th className="px-4 py-3">#</th>
                  <th>Type</th>
                  <th>Reason</th>
                  <th>Reporter</th>
                  <th>Date</th>
                  <th>Status</th>
                </tr>
              </thead>
              <tbody>
                {activeList.map((r) => (
                  <tr
                    key={r.id}
                    onClick={() => setSelectedReportId(r.id)}
                    className={
                      activeReport?.id === r.id
                        ? "border-t border-border bg-secondary/60 cursor-pointer"
                        : "border-t border-border hover:bg-muted/50 cursor-pointer"
                    }
                  >
                    <td className="px-4 py-3 font-semibold">#{r.id}</td>
                    <td className="capitalize">{r.report_type.replace("_", " ")}</td>
                    <td className="font-medium text-foreground">{r.reason}</td>
                    <td>User #{r.reporter_id}</td>
                    <td>{new Date(r.created_at).toLocaleDateString("en-GB")}</td>
                    <td>
                      <span
                        className={`rounded-sm px-2 py-1 font-semibold ${
                          r.status === "resolved"
                            ? "bg-soft-green text-brand-leaf"
                            : r.status === "open"
                            ? "bg-destructive/15 text-destructive"
                            : "bg-muted text-muted-foreground"
                        }`}
                      >
                        {r.status}
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>

        {/* Selected Report Detail Card */}
        {activeReport && (
          <aside className="dashboard-card h-fit p-5">
            <div className="flex items-center justify-between">
              <span className="rounded-sm bg-destructive/15 px-2 py-0.5 text-xs font-semibold text-destructive">
                Report #{activeReport.id}
              </span>
              <span className="text-xs text-muted-foreground">
                {new Date(activeReport.created_at).toLocaleDateString("en-GB")}
              </span>
            </div>

            <h3 className="mt-3 font-display text-base font-bold text-foreground">
              {activeReport.reason}
            </h3>
            <p className="mt-1 text-xs text-muted-foreground">
              Type: <span className="font-semibold text-foreground capitalize">{activeReport.report_type.replace("_", " ")}</span>
            </p>

            <div className="my-4 rounded-lg bg-muted p-3 text-xs leading-relaxed text-muted-foreground">
              <p className="font-semibold text-foreground mb-1">Details reported:</p>
              {activeReport.details}
            </div>

            <dl className="space-y-2 border-y border-border py-3 text-xs">
              <div className="flex justify-between">
                <dt className="text-muted-foreground">Reporter:</dt>
                <dd className="font-semibold">User #{activeReport.reporter_id}</dd>
              </div>
              {activeReport.reported_user_id && (
                <div className="flex justify-between">
                  <dt className="text-muted-foreground">Reported User:</dt>
                  <dd className="font-semibold">User #{activeReport.reported_user_id}</dd>
                </div>
              )}
              {activeReport.job_id && (
                <div className="flex justify-between">
                  <dt className="text-muted-foreground">Job Listing:</dt>
                  <dd className="font-semibold">Job #{activeReport.job_id}</dd>
                </div>
              )}
            </dl>

            <div className="mt-4 space-y-2">
              <Button
                className="w-full gap-1.5"
                disabled={reviewReportMutation.isPending}
                onClick={() =>
                  reviewReportMutation.mutate({ id: activeReport.id, status: "resolved" })
                }
              >
                <CheckCircle2 className="h-4 w-4" />
                Resolve Report
              </Button>
              <Button
                className="w-full gap-1.5"
                variant="outline"
                disabled={reviewReportMutation.isPending}
                onClick={() =>
                  reviewReportMutation.mutate({ id: activeReport.id, status: "dismissed" })
                }
              >
                <X className="h-4 w-4" />
                Dismiss Report
              </Button>
            </div>
          </aside>
        )}
      </div>

      <section className="mt-4 grid gap-4 xl:grid-cols-[1.4fr_0.8fr]">
        <article className="dashboard-card p-5">
          <div className="flex justify-between">
            <div>
              <h2 className="font-display font-semibold">Marketplace performance</h2>
              <p className="text-xs text-muted-foreground">Completed bookings and revenue trend</p>
            </div>
            <span className="text-xs">Last 12 months</span>
          </div>
          <MiniChart bars />
        </article>
        <article className="dashboard-card p-5">
          <h2 className="font-display font-semibold">Operational health</h2>
          {[
            ["Successful matches", "91%"],
            ["Repeat booking rate", "38%"],
            ["Disputes resolved", "96%"],
            ["Average response", "1.8h"],
          ].map(([label, value]) => (
            <div key={label} className="mt-4 flex items-center justify-between border-b border-border pb-3 text-sm">
              <span className="text-muted-foreground">{label}</span>
              <strong>{value}</strong>
            </div>
          ))}
        </article>
      </section>
    </>
  );
}

export function AdminMessagesPage() {
  const queryClient = useQueryClient();
  const [selectedConvId, setSelectedConvId] = useState<number | null>(null);
  const [reply, setReply] = useState("");

  const fallbackThreads: ConversationSummary[] = [
    {
      id: 1,
      booking_id: 2048,
      client_id: 1,
      cleaner_id: 2,
      status: "active",
      other_user_id: 2,
      other_user_name: "Sarah M.",
      last_message: "Question about booking access and timing",
      unread_count: 1,
      created_at: new Date().toISOString(),
    },
    {
      id: 2,
      booking_id: 2047,
      client_id: 3,
      cleaner_id: 4,
      status: "active",
      other_user_id: 4,
      other_user_name: "CleanPro Ltd",
      last_message: "Verification document update for office cleaner",
      unread_count: 0,
      created_at: new Date().toISOString(),
    },
  ];

  const { data: conversations = [] } = useQuery<ConversationSummary[]>({
    queryKey: ["admin", "conversations"],
    queryFn: () => chatApi.listConversations(),
    refetchInterval: 5000,
  });

  const displayConversations = conversations.length > 0 ? conversations : fallbackThreads;
  const activeConversationId = selectedConvId ?? displayConversations[0]?.id ?? null;
  const currentConv = displayConversations.find((c) => c.id === activeConversationId) ?? displayConversations[0];

  const { data: messages = [] } = useQuery<Message[]>({
    queryKey: ["admin", "messages", activeConversationId],
    queryFn: () =>
      activeConversationId ? chatApi.listMessages(activeConversationId) : Promise.resolve([]),
    enabled: !!activeConversationId,
    refetchInterval: 3000,
  });

  const sendMutation = useMutation({
    mutationFn: async ({ convId, text }: { convId: number; text: string }) => {
      return chatApi.sendMessage(convId, text);
    },
    onSuccess: (newMsg) => {
      setReply("");
      queryClient.setQueryData<Message[]>(
        ["admin", "messages", activeConversationId],
        (old = []) => [...old, newMsg]
      );
      void queryClient.invalidateQueries({ queryKey: ["admin", "conversations"] });
    },
  });

  const handleSend = (e?: React.FormEvent) => {
    if (e) e.preventDefault();
    if (!reply.trim() || !activeConversationId || sendMutation.isPending) return;
    sendMutation.mutate({ convId: activeConversationId, text: reply.trim() });
  };

  if (!currentConv) return null;

  return (
    <>
      <PortalTitle
        title="Messages & Support"
        description="Review support conversations, oversee marketplace enquiries and resolve issues."
      />
      <div className="grid gap-4 lg:grid-cols-[320px_1fr]">
        {/* Conversation List */}
        <section className="dashboard-card overflow-hidden">
          <div className="border-b border-border p-3">
            <Input placeholder="Search conversations..." />
          </div>
          <div className="divide-y divide-border/60">
            {displayConversations.map((item) => {
              const isSelected = item.id === activeConversationId;
              return (
                <button
                  key={item.id}
                  onClick={() => setSelectedConvId(item.id)}
                  className={`flex w-full items-start gap-3 p-4 text-left transition-colors hover:bg-secondary/70 ${
                    isSelected ? "bg-secondary border-l-4 border-primary" : ""
                  }`}
                >
                  <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-muted text-xs font-bold">
                    {item.other_user_name ? item.other_user_name.slice(0, 2).toUpperCase() : "U"}
                  </span>
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center justify-between">
                      <strong className="block truncate text-xs">{item.other_user_name}</strong>
                      <span className="text-[10px] text-muted-foreground">Booking #{item.booking_id}</span>
                    </div>
                    <small className="block truncate text-muted-foreground mt-0.5">
                      {item.last_message || "No messages yet"}
                    </small>
                  </div>
                </button>
              );
            })}
          </div>
        </section>

        {/* Message Thread */}
        <section className="dashboard-card flex min-h-[560px] flex-col">
          <header className="flex items-center gap-3 border-b border-border p-4">
            <span className="flex h-10 w-10 items-center justify-center rounded-full bg-secondary font-bold">
              {currentConv.other_user_name ? currentConv.other_user_name.slice(0, 2).toUpperCase() : "U"}
            </span>
            <div>
              <h2 className="font-display font-semibold">{currentConv.other_user_name}</h2>
              <p className="text-xs text-muted-foreground">
                Linked to Booking #{currentConv.booking_id}
              </p>
            </div>
          </header>

          <div className="flex-1 space-y-4 p-5 overflow-y-auto">
            {messages.length === 0 ? (
              <div className="flex flex-col items-center justify-center h-full text-center text-xs text-muted-foreground p-8">
                <MessageCircle className="h-8 w-8 mb-2 text-muted-foreground/60" />
                <p>No messages in this conversation thread.</p>
                <p className="mt-1">Messages between client and professional will appear here.</p>
              </div>
            ) : (
              messages.map((m) => (
                <div key={m.id} className="max-w-lg rounded-xl bg-muted p-4 text-sm leading-relaxed">
                  <div className="flex justify-between items-center text-[10px] text-muted-foreground mb-1">
                    <span>Sender #{m.sender_id}</span>
                    <span>{new Date(m.created_at).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" })}</span>
                  </div>
                  <p>{m.content}</p>
                </div>
              ))
            )}
          </div>

          <form onSubmit={handleSend} className="flex gap-2 border-t border-border p-4">
            <Input
              value={reply}
              onChange={(event) => setReply(event.target.value)}
              placeholder="Send support message or moderation response..."
              disabled={sendMutation.isPending}
            />
            <Button type="submit" disabled={!reply.trim() || sendMutation.isPending} className="gap-1.5">
              {sendMutation.isPending ? (
                <Loader2 className="h-4 w-4 animate-spin" />
              ) : (
                <Send className="h-4 w-4" />
              )}
              Send
            </Button>
          </form>
        </section>
      </div>
    </>
  );
}

export function AdminSettingsPage() {
  const [saved, setSaved] = useState(false);
  return (
    <>
      <PortalTitle
        title="Settings"
        description="Control marketplace defaults, moderation and notifications."
      />
      <div className="grid gap-4 xl:grid-cols-[220px_1fr]">
        <nav className="dashboard-card h-fit p-2">
          {["General", "Marketplace", "Notifications", "Moderation", "Security"].map((item, index) => (
            <Button
              key={item}
              variant={index === 0 ? "secondary" : "ghost"}
              className="w-full justify-start"
            >
              <Settings className="mr-2 h-4 w-4" />
              {item}
            </Button>
          ))}
        </nav>
        <section className="dashboard-card p-6">
          <h2 className="font-display text-lg font-semibold">General settings</h2>
          <p className="mt-1 text-xs text-muted-foreground">
            Core information shown across the Jobira platform.
          </p>
          <div className="mt-6 grid gap-5 md:grid-cols-2">
            <label className="text-xs font-semibold">
              Platform name
              <Input className="mt-2" defaultValue="Jobira" />
            </label>
            <label className="text-xs font-semibold">
              Support email
              <Input className="mt-2" defaultValue="support@jobira.example" />
            </label>
            <label className="text-xs font-semibold">
              Default currency
              <select className="mt-2 h-9 w-full rounded-md border border-input bg-background px-3 font-normal">
                <option>GBP (£)</option>
              </select>
            </label>
            <label className="text-xs font-semibold">
              Default timezone
              <select className="mt-2 h-9 w-full rounded-md border border-input bg-background px-3 font-normal">
                <option>Europe/London</option>
              </select>
            </label>
          </div>
          <div className="mt-6 space-y-3 border-t border-border pt-5">
            {[
              "Require review for reported listings",
              "Notify admins about verification risks",
              "Send weekly marketplace summary",
            ].map((item) => (
              <label
                key={item}
                className="flex items-center justify-between rounded-md border border-border p-4 text-sm"
              >
                <span>{item}</span>
                <input type="checkbox" defaultChecked className="h-4 w-4 accent-primary" />
              </label>
            ))}
          </div>
          <div className="mt-6 flex items-center gap-3">
            <Button onClick={() => setSaved(true)}>Save changes</Button>
            {saved && <span className="text-xs text-brand-leaf font-semibold">Settings saved</span>}
          </div>
        </section>
      </div>
    </>
  );
}
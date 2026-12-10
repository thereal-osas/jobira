import { useMemo } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { Armchair, BadgeCheck, BriefcaseBusiness, CalendarDays, ChevronRight, ClipboardList, MapPin, PlusCircle, Search, Star, Users } from "lucide-react";
import { applicationsApi, companiesApi, jobsApi, parseApiDate, reputationApi, type CompanyDashboard } from "@/lib/api";
import { StatePanel } from "./state-panel";
import { JobPulseBadge } from "./engagement";
import { BarChart, ChartLegend } from "./charts";
import { InsightCard, StatGrid, StatTile, ViewAll } from "./insights";
import { chartColours, countByMonth, lastMonths } from "@/lib/insights";
import { jobCategory } from "@/lib/job-pulse";

const MAX_JOBS = 20;

// The company's jobs, their applications and the team's track record, all
// read from existing endpoints (jobs posted "as" the company, applications per
// job, and each member's public reputation).
export function CompanyOverview({ companyId, dashboard }: { companyId: number; dashboard?: CompanyDashboard }) {
  const jobs = useQuery({ queryKey: ["jobs", "mine"], queryFn: jobsApi.listMine });
  const companyJobs = useMemo(
    () =>
      (jobs.data ?? [])
        .filter((job) => job.company_id === companyId)
        .sort((a, b) => (parseApiDate(b.created_at)?.getTime() ?? 0) - (parseApiDate(a.created_at)?.getTime() ?? 0)),
    [jobs.data, companyId],
  );
  const applications = useQuery({
    queryKey: ["companies", companyId, "applications", companyJobs.slice(0, MAX_JOBS).map((j) => j.id)],
    queryFn: async () => {
      const recent = companyJobs.slice(0, MAX_JOBS);
      const lists = await Promise.all(recent.map((job) => applicationsApi.listForJob(job.id).catch(() => [])));
      return new Map(recent.map((job, index) => [job.id, lists[index] ?? []]));
    },
    enabled: companyJobs.length > 0,
    staleTime: 5 * 60_000,
  });

  const months = useMemo(() => lastMonths(6), []);
  const allApps = [...(applications.data?.values() ?? [])].flat();
  const jobsByMonth = countByMonth(companyJobs.map((j) => j.created_at), months);
  const appsByMonth = countByMonth(allApps.map((a) => a.created_at), months);
  const seats = dashboard?.seat_usage;

  return (
    <>
      <StatGrid>
        <StatTile icon={BriefcaseBusiness} value={companyJobs.length} label="Jobs posted" note="As this company" tone="blue" to="/client/jobs" />
        <StatTile icon={Users} value={applications.isLoading ? "…" : allApps.length} label="Applications received" note={companyJobs.length > MAX_JOBS ? `On your ${MAX_JOBS} latest jobs` : "On company jobs"} />
        <StatTile icon={Users} value={dashboard?.total_members ?? "—"} label="Team members" note={dashboard ? `${dashboard.active_cleaners} active cleaners` : undefined} tone="violet" />
        <StatTile icon={Armchair} value={seats ? `${seats.seats_used}/${seats.seat_limit}` : "—"} label="Seats used" note={seats ? `${seats.seats_remaining} left` : undefined} tone="orange" />
      </StatGrid>

      <div className="grid gap-5 lg:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)]">
        <InsightCard title="Recent company jobs" action={<ViewAll to="/client/jobs">All jobs</ViewAll>}>
          {jobs.isLoading ? (
            <StatePanel kind="loading" compact />
          ) : companyJobs.length === 0 ? (
            <p className="text-sm text-muted-foreground">
              No jobs posted as this company yet. Choose the company under "Post as" when you{" "}
              <Link to="/client/post-job" className="font-semibold text-primary hover:underline">
                post a job
              </Link>
              .
            </p>
          ) : (
            <ul className="divide-y divide-border">
              {companyJobs.slice(0, 5).map((job) => {
                const count = applications.data?.get(job.id)?.length;
                return (
                  <li key={job.id} className="flex flex-col gap-2 py-3 sm:flex-row sm:items-center">
                    <div className="min-w-0 flex-1">
                      <p className="truncate font-semibold">{job.title}</p>
                      <p className="flex flex-wrap items-center gap-x-3 text-xs text-muted-foreground">
                        <span className="inline-flex items-center gap-1">
                          <MapPin className="h-3.5 w-3.5" aria-hidden="true" />
                          {job.location}
                        </span>
                        <span>{jobCategory(job.job_type)}</span>
                      </p>
                    </div>
                    <span className="text-sm">{count === undefined ? "" : `${count} ${count === 1 ? "applicant" : "applicants"}`}</span>
                    {job.status === "open" ? <JobPulseBadge jobId={job.id} /> : <span className="rounded-full bg-muted px-2 py-0.5 text-[11px] font-semibold capitalize">{job.status.replaceAll("_", " ")}</span>}
                  </li>
                );
              })}
            </ul>
          )}
        </InsightCard>
        <TeamPerformance companyId={companyId} />
      </div>

      <div className="mt-5 grid gap-5 lg:grid-cols-[minmax(0,1.6fr)_minmax(0,1fr)]">
      <InsightCard title="Job activity" description="Jobs posted as the company and the applications they got, by month.">
        {companyJobs.length === 0 ? (
          <p className="text-sm text-muted-foreground">Your company's job activity will show here once you post as the company.</p>
        ) : (
        <>
          <ChartLegend
            className="mb-2"
            series={[
              { name: "Jobs posted", colour: chartColours[1] },
              { name: "Applications", colour: chartColours[0] },
            ]}
          />
          <BarChart
            labels={months.map((m) => m.label)}
            series={[
              { name: "Jobs posted", colour: chartColours[1], points: jobsByMonth },
              { name: "Applications", colour: chartColours[0], points: appsByMonth },
            ]}
            ariaLabel={`Per month: ${months.map((m, i) => `${m.label} ${jobsByMonth[i]} jobs, ${appsByMonth[i]} applications`).join("; ")}`}
          />
        </>
        )}
      </InsightCard>
      <InsightCard title="Quick actions">
        <ul className="space-y-1">
          {[
            { to: "/client/post-job", icon: PlusCircle, label: "Post a job as the company" },
            { to: "/professionals", icon: Search, label: "Find professionals" },
            { to: "/client/jobs", icon: ClipboardList, label: "Review applicants" },
            { to: "/client/bookings", icon: CalendarDays, label: "Manage bookings" },
            { to: "/pricing", icon: Armchair, label: "Company plans and seats" },
          ].map((action) => (
            <li key={action.label}>
              <Link to={action.to} className="flex items-center gap-3 rounded-md px-2 py-2.5 text-sm font-semibold transition-colors hover:bg-muted">
                <action.icon className="h-4 w-4 text-brand-blue" aria-hidden="true" />
                <span className="flex-1">{action.label}</span>
                <ChevronRight className="h-4 w-4 text-muted-foreground" aria-hidden="true" />
              </Link>
            </li>
          ))}
        </ul>
      </InsightCard>
      </div>
    </>
  );
}

function TeamPerformance({ companyId }: { companyId: number }) {
  const members = useQuery({ queryKey: ["companies", companyId, "members"], queryFn: () => companiesApi.listMembers(companyId) });
  const cleaners = (members.data ?? []).filter((m) => m.role === "cleaner" && m.status === "active");
  const reputations = useQuery({
    queryKey: ["companies", companyId, "team-reputation", cleaners.map((c) => c.user_id)],
    queryFn: async () => {
      const results = await Promise.all(cleaners.map((c) => reputationApi.get(c.user_id).catch(() => null)));
      return new Map(cleaners.map((c, i) => [c.user_id, results[i]]));
    },
    enabled: cleaners.length > 0,
  });

  return (
    <InsightCard title="Team performance" description="Your active cleaners' track records on Jobira.">
      {members.isLoading ? (
        <StatePanel kind="loading" compact />
      ) : cleaners.length === 0 ? (
        <p className="text-sm text-muted-foreground">Add cleaners to your team below to see how they're doing.</p>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full min-w-[22rem] text-left text-sm">
            <thead className="text-xs text-muted-foreground">
              <tr>
                <th scope="col" className="pb-2">Team member</th>
                <th scope="col" className="pb-2">Jobs done</th>
                <th scope="col" className="pb-2">Rating</th>
                <th scope="col" className="pb-2">Response</th>
              </tr>
            </thead>
            <tbody>
              {cleaners.map((member) => {
                const rep = reputations.data?.get(member.user_id);
                return (
                  <tr key={member.user_id} className="border-t border-border">
                    <td className="py-2.5">
                      <span className="flex items-center gap-1 font-semibold">
                        {member.full_name}
                        {member.is_verified && <BadgeCheck className="h-3.5 w-3.5 text-brand-leaf" aria-label="Verified" />}
                      </span>
                      {member.badge && <span className="text-[11px] text-muted-foreground">{member.badge}</span>}
                    </td>
                    <td className="py-2.5">{rep ? rep.completed_jobs : "—"}</td>
                    <td className="py-2.5">
                      {rep && rep.total_reviews > 0 ? (
                        <span className="inline-flex items-center gap-1">
                          <Star className="h-3.5 w-3.5 fill-current text-warning" aria-hidden="true" />
                          {rep.average_rating.toFixed(1)}
                        </span>
                      ) : (
                        "—"
                      )}
                    </td>
                    <td className="py-2.5">{rep && rep.eligible_response_messages > 0 ? `${rep.response_rate}%` : "—"}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </InsightCard>
  );
}

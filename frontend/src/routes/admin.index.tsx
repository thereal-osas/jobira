import { useMemo } from "react";
import { createFileRoute, Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { BriefcaseBusiness, Building2, CalendarCheck, CalendarDays, Flag, ListChecks, ShieldCheck, UserRound, Users } from "lucide-react";
import type { LucideIcon } from "lucide-react";
import { PortalTitle } from "@/components/jobira/portal-shell";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { StatusPill } from "@/components/jobira/trust";
import { formatDate } from "@/lib/trust";
import { Button } from "@/components/ui/button";
import { adminApi, parseApiDate } from "@/lib/api";
import { BarChart, ChartLegend, LineChart } from "@/components/jobira/charts";
import { InsightCard, StatTile } from "@/components/jobira/insights";
import { chartColours } from "@/lib/insights";

export const Route = createFileRoute("/admin/")({
  head: () => ({ meta: [{ title: "Admin Dashboard | Jobira" }, { name: "description", content: "Monitor Jobira platform users, jobs and activity." }] }),
  component: AdminOverview,
});

function Stat({ label, value, icon, to, tone }: { label: string; value: number; icon: LucideIcon; to?: string; tone?: "warn" }) {
  return <StatTile icon={icon} value={value.toLocaleString("en-GB")} label={label} to={to} tone={tone === "warn" && value > 0 ? "orange" : "green"} />;
}

const DAYS = 30;
const PAGE = 100;
const MAX_PAGES = 5;

// Pages through a newest-first admin list until it reaches records older
// than the window (or the page cap), so the charts count real sign-ups/jobs.
async function fetchSince<T extends { created_at: string }>(fetchPage: (offset: number) => Promise<T[]>, since: Date): Promise<{ items: T[]; capped: boolean }> {
  const items: T[] = [];
  for (let page = 0; page < MAX_PAGES; page++) {
    const batch = await fetchPage(page * PAGE);
    items.push(...batch);
    const oldest = parseApiDate(batch[batch.length - 1]?.created_at);
    if (batch.length < PAGE || !oldest || oldest < since) return { items, capped: false };
  }
  return { items, capped: true };
}

function dailyCounts(dates: string[], labels: Date[]) {
  const counts = labels.map(() => 0);
  for (const value of dates) {
    const date = parseApiDate(value);
    if (!date) continue;
    date.setHours(0, 0, 0, 0);
    const index = labels.findIndex((day) => day.getTime() === date.getTime());
    if (index >= 0) counts[index]++;
  }
  return counts;
}

function ActivityCharts() {
  const labels = useMemo(() => {
    const today = new Date();
    today.setHours(0, 0, 0, 0);
    return Array.from({ length: DAYS }, (_, i) => new Date(today.getFullYear(), today.getMonth(), today.getDate() - (DAYS - 1 - i)));
  }, []);
  const since = labels[0];
  const recentJobs = useQuery({ queryKey: ["admin", "jobs", "last-30"], queryFn: () => fetchSince((offset) => adminApi.listJobs({ limit: PAGE, offset }).then((r) => r.jobs ?? []), since) });
  const recentUsers = useQuery({ queryKey: ["admin", "users", "last-30"], queryFn: () => fetchSince((offset) => adminApi.listUsers({ limit: PAGE, offset }).then((r) => r.users ?? []), since) });
  const dayLabels = labels.map((d) => d.toLocaleDateString("en-GB", { day: "numeric", month: "short" }));

  const jobsPerDay = dailyCounts((recentJobs.data?.items ?? []).map((j) => j.created_at), labels);
  const users = recentUsers.data?.items ?? [];
  const cleanersPerDay = dailyCounts(users.filter((u) => u.role === "cleaner").map((u) => u.created_at), labels);
  const clientsPerDay = dailyCounts(users.filter((u) => u.role === "client").map((u) => u.created_at), labels);
  const total = (values: number[]) => values.reduce((a, b) => a + b, 0);

  return (
    <div className="mt-4 grid gap-4 xl:grid-cols-2">
      <InsightCard title="Job activity" description={`New jobs posted in the last ${DAYS} days.`}>
        {recentJobs.isLoading ? (
          <StatePanel kind="loading" compact />
        ) : recentJobs.isError ? (
          <ErrorState error={recentJobs.error} onRetry={() => void recentJobs.refetch()} compact />
        ) : (
          <>
            <LineChart labels={dayLabels} series={[{ name: "New jobs", colour: chartColours[1], points: jobsPerDay }]} ariaLabel={`${total(jobsPerDay)} jobs posted in the last ${DAYS} days`} />
            <ChartLegend className="mt-2" series={[{ name: "New jobs", colour: chartColours[1], value: total(jobsPerDay) }]} />
            {recentJobs.data?.capped && <p className="mt-1 text-xs text-muted-foreground">Showing the latest {PAGE * MAX_PAGES} jobs.</p>}
          </>
        )}
      </InsightCard>
      <InsightCard title="User growth" description={`New sign-ups in the last ${DAYS} days.`}>
        {recentUsers.isLoading ? (
          <StatePanel kind="loading" compact />
        ) : recentUsers.isError ? (
          <ErrorState error={recentUsers.error} onRetry={() => void recentUsers.refetch()} compact />
        ) : (
          <>
            <BarChart
              labels={dayLabels.map((label, i) => (i % 5 === 0 || i === DAYS - 1 ? label : ""))}
              series={[
                { name: "Professionals", colour: chartColours[1], points: cleanersPerDay },
                { name: "Clients", colour: chartColours[0], points: clientsPerDay },
              ]}
              ariaLabel={`${total(cleanersPerDay)} professionals and ${total(clientsPerDay)} clients signed up in the last ${DAYS} days`}
            />
            <ChartLegend
              className="mt-2"
              series={[
                { name: "Professionals", colour: chartColours[1], value: total(cleanersPerDay) },
                { name: "Clients", colour: chartColours[0], value: total(clientsPerDay) },
              ]}
            />
            {recentUsers.data?.capped && <p className="mt-1 text-xs text-muted-foreground">Showing the latest {PAGE * MAX_PAGES} sign-ups.</p>}
          </>
        )}
      </InsightCard>
    </div>
  );
}

function AdminOverview() {
  const stats = useQuery({ queryKey: ["admin", "analytics"], queryFn: adminApi.getDashboardAnalytics });
  const users = useQuery({ queryKey: ["admin", "users", "recent"], queryFn: () => adminApi.listUsers({ limit: 5 }) });
  const jobs = useQuery({ queryKey: ["admin", "jobs", "recent"], queryFn: () => adminApi.listJobs({ limit: 5 }) });
  const waitlist = useQuery({ queryKey: ["admin", "waitlist", "summary"], queryFn: () => adminApi.listWaitlist({ limit: 1 }) });

  return (
    <>
      <PortalTitle title="Admin dashboard" description="Platform activity, users, jobs and performance, live from Jobira." />

      {stats.isLoading ? (
        <StatePanel kind="loading" title="Loading platform numbers…" />
      ) : stats.isError ? (
        <ErrorState error={stats.error} onRetry={() => void stats.refetch()} />
      ) : (
        stats.data && (
          <section aria-label="Platform numbers" className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-5">
            <Stat label="Users" value={stats.data.total_users} icon={UserRound} to="/admin/users" />
            <Stat label="Clients" value={stats.data.clients} icon={Users} />
            <Stat label="Cleaners" value={stats.data.cleaners} icon={Users} />
            <Stat label="Companies" value={stats.data.companies} icon={Building2} />
            <Stat label="Active jobs" value={stats.data.active_jobs} icon={BriefcaseBusiness} to="/admin/jobs" />
            <Stat label="Completed bookings" value={stats.data.completed_bookings} icon={CalendarCheck} />
            <Stat label="Bookings today" value={stats.data.bookings_today} icon={CalendarDays} to="/admin/bookings" />
            <Stat label="Pending verifications" value={stats.data.pending_verifications} icon={ShieldCheck} to="/admin/verification" tone="warn" />
            <Stat label="Open reports" value={stats.data.open_reports} icon={Flag} to="/admin/reports" tone="warn" />
            <Stat label="On the waitlist" value={waitlist.data?.stats.total ?? 0} icon={ListChecks} to="/admin/waitlist" />
          </section>
        )
      )}

      <ActivityCharts />

      <div className="mt-4 grid gap-4 xl:grid-cols-2">
        <section className="dashboard-card" aria-labelledby="recent-users">
          <div className="flex items-center justify-between border-b border-border p-4">
            <h2 id="recent-users" className="font-display font-semibold">
              Newest users
            </h2>
            <Button asChild variant="ghost" size="sm">
              <Link to="/admin/users">All users</Link>
            </Button>
          </div>
          {users.isLoading ? (
            <div className="p-4">
              <StatePanel kind="loading" compact />
            </div>
          ) : users.isError ? (
            <div className="p-4">
              <ErrorState error={users.error} onRetry={() => void users.refetch()} compact />
            </div>
          ) : (users.data?.users ?? []).length === 0 ? (
            <div className="p-4">
              <StatePanel kind="empty" title="No users yet" compact />
            </div>
          ) : (
            <ul className="divide-y divide-border">
              {(users.data?.users ?? []).map((user) => (
                <li key={user.id} className="flex items-center justify-between gap-3 p-4 text-sm">
                  <div className="min-w-0">
                    <p className="truncate font-semibold">{user.full_name}</p>
                    <p className="truncate text-xs text-muted-foreground">
                      {user.email} · joined {formatDate(user.created_at)}
                    </p>
                  </div>
                  <div className="flex shrink-0 gap-1">
                    <StatusPill status={user.role} label={user.role} />
                    {user.account_status !== "active" && <StatusPill status={user.account_status} />}
                  </div>
                </li>
              ))}
            </ul>
          )}
        </section>

        <section className="dashboard-card" aria-labelledby="recent-jobs">
          <div className="flex items-center justify-between border-b border-border p-4">
            <h2 id="recent-jobs" className="font-display font-semibold">
              Latest jobs
            </h2>
            <Button asChild variant="ghost" size="sm">
              <Link to="/admin/jobs">All jobs</Link>
            </Button>
          </div>
          {jobs.isLoading ? (
            <div className="p-4">
              <StatePanel kind="loading" compact />
            </div>
          ) : jobs.isError ? (
            <div className="p-4">
              <ErrorState error={jobs.error} onRetry={() => void jobs.refetch()} compact />
            </div>
          ) : (jobs.data?.jobs ?? []).length === 0 ? (
            <div className="p-4">
              <StatePanel kind="empty" title="No jobs posted yet" compact />
            </div>
          ) : (
            <ul className="divide-y divide-border">
              {(jobs.data?.jobs ?? []).map((job) => (
                <li key={job.id} className="flex items-center justify-between gap-3 p-4 text-sm">
                  <div className="min-w-0">
                    <p className="truncate font-semibold">{job.title}</p>
                    <p className="truncate text-xs text-muted-foreground">
                      #{job.id} · {job.location} · {formatDate(job.created_at)}
                    </p>
                  </div>
                  <StatusPill status={job.status} />
                </li>
              ))}
            </ul>
          )}
        </section>
      </div>
    </>
  );
}

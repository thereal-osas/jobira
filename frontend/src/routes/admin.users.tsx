import { useDeferredValue, useId, useState } from "react";
import { createFileRoute, Link } from "@tanstack/react-router";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Loader2, ShieldCheck, ShieldHalf, UserRound, Users, X } from "lucide-react";
import { StatGrid, StatTile } from "@/components/jobira/insights";
import { cn } from "@/lib/utils";
import { PortalTitle } from "@/components/jobira/portal-shell";
import { Dialog, FormError, FormField, Notice, selectClassName, type NoticeValue } from "@/components/jobira/dialog";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { DataTable, Pager, SearchField, StatusPill } from "@/components/jobira/trust";
import { formatDate } from "@/lib/trust";
import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";
import { adminApi, reputationApi, type AdminUser } from "@/lib/api";
import { errorMessage } from "@/lib/api-errors";
import { useAuth } from "@/lib/auth-context";

export const Route = createFileRoute("/admin/users")({
  head: () => ({ meta: [{ title: "Users | Jobira Admin" }, { name: "description", content: "Review and manage Jobira platform users." }] }),
  component: UsersPage,
});

const PAGE_SIZE = 25;

function UsersPage() {
  const queryClient = useQueryClient();
  const { user: me } = useAuth();
  const roleId = useId();
  const statusId = useId();
  const [search, setSearch] = useState("");
  const [role, setRole] = useState("");
  const [accountStatus, setAccountStatus] = useState("");
  const [offset, setOffset] = useState(0);
  const [suspending, setSuspending] = useState<AdminUser | null>(null);
  const [notice, setNotice] = useState<NoticeValue | null>(null);
  const [selectedId, setSelectedId] = useState<number | null>(null);
  const stats = useQuery({ queryKey: ["admin", "analytics"], queryFn: adminApi.getDashboardAnalytics });
  const admins = useQuery({ queryKey: ["admin", "users", "admin-count"], queryFn: () => adminApi.listUsers({ role: "admin", limit: 1 }) });
  const deferredSearch = useDeferredValue(search.trim());

  const filters = { search: deferredSearch, role, account_status: accountStatus, limit: PAGE_SIZE, offset };
  const users = useQuery({
    queryKey: ["admin", "users", filters],
    queryFn: () => adminApi.listUsers(filters),
    placeholderData: keepPreviousData,
  });

  const reactivate = useMutation({
    mutationFn: (user: AdminUser) => adminApi.reactivateUser(user.id),
    onSuccess: (user) => {
      void queryClient.invalidateQueries({ queryKey: ["admin", "users"] });
      setNotice({ tone: "success", text: `${user.full_name} can sign in again.` });
    },
    onError: (error) => setNotice({ tone: "error", text: errorMessage(error, "Could not reactivate the account.") }),
  });

  const resetPage = <T,>(setter: (value: T) => void) => (value: T) => {
    setter(value);
    setOffset(0);
  };

  return (
    <>
      <PortalTitle title="Users" description="Everyone with a Jobira account. Suspended users can't sign in or use the API." />

      {stats.data && (
        <StatGrid columns={5}>
          <StatTile icon={UserRound} value={stats.data.total_users.toLocaleString("en-GB")} label="Total users" tone="blue" />
          <StatTile icon={Users} value={stats.data.cleaners.toLocaleString("en-GB")} label="Professionals" />
          <StatTile icon={Users} value={stats.data.clients.toLocaleString("en-GB")} label="Clients" tone="violet" />
          <StatTile icon={ShieldHalf} value={admins.data?.total ?? "—"} label="Admins" tone="rose" />
          <StatTile icon={ShieldCheck} value={stats.data.pending_verifications} label="Pending verification" tone="orange" to="/admin/verification" />
        </StatGrid>
      )}

      <section className="dashboard-card grid gap-3 p-3 md:grid-cols-[1.5fr_1fr_1fr]">
        <SearchField label="Search users" value={search} onChange={resetPage(setSearch)} placeholder="Name or email" />
        <label htmlFor={roleId} className="sr-only">
          Role
        </label>
        <select id={roleId} className={selectClassName} value={role} onChange={(e) => resetPage(setRole)(e.target.value)}>
          <option value="">All roles</option>
          <option value="client">Clients</option>
          <option value="cleaner">Cleaners</option>
          <option value="company">Companies</option>
          <option value="recruiter">Recruiters</option>
          <option value="admin">Admins</option>
        </select>
        <label htmlFor={statusId} className="sr-only">
          Account status
        </label>
        <select id={statusId} className={selectClassName} value={accountStatus} onChange={(e) => resetPage(setAccountStatus)(e.target.value)}>
          <option value="">All statuses</option>
          <option value="active">Active</option>
          <option value="suspended">Suspended</option>
        </select>
      </section>

      {notice && <Notice notice={notice} onDismiss={() => setNotice(null)} />}

      <div className="mt-4 grid gap-4 xl:grid-cols-[minmax(0,1fr)_20rem]">
      <section className="dashboard-card min-w-0">
        {users.isLoading ? (
          <div className="p-4">
            <StatePanel kind="loading" title="Loading users…" />
          </div>
        ) : users.isError ? (
          <div className="p-4">
            <ErrorState error={users.error} onRetry={() => void users.refetch()} />
          </div>
        ) : (users.data?.users ?? []).length === 0 ? (
          <div className="p-4">
            <StatePanel kind="empty" title="No users match" message="Try a different search or clear the filters." />
          </div>
        ) : (
          <>
            <DataTable
              caption="Users"
              head={
                <tr>
                  <th scope="col" className="px-4 py-3">User</th>
                  <th scope="col">Role</th>
                  <th scope="col">Status</th>
                  <th scope="col">Joined</th>
                  <th scope="col" className="pr-4 text-right">Actions</th>
                </tr>
              }
            >
              {(users.data?.users ?? []).map((user) => (
                <tr key={user.id} className={cn("cursor-pointer border-t border-border align-top hover:bg-muted/40", selectedId === user.id && "bg-soft-green/40")} onClick={() => setSelectedId(user.id)}>
                  <td className="px-4 py-3">
                    <button type="button" onClick={() => setSelectedId(user.id)} className="flex items-center gap-2 text-left font-semibold hover:underline">
                      <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-secondary text-[11px] font-bold" aria-hidden="true">
                        {initialsOf(user.full_name)}
                      </span>
                      {user.full_name}
                    </button>
                    <p className="text-muted-foreground">
                      #{user.id} · {user.email}
                    </p>
                    {user.account_status === "suspended" && user.suspension_reason && (
                      <p className="mt-1 text-destructive">
                        Suspended {formatDate(user.suspended_at)}: {user.suspension_reason}
                      </p>
                    )}
                  </td>
                  <td className="py-3 capitalize">{user.role}</td>
                  <td className="py-3">
                    <StatusPill status={user.account_status} />
                  </td>
                  <td className="py-3">{formatDate(user.created_at)}</td>
                  <td className="py-3 pr-4 text-right">
                    {user.id === me?.id ? (
                      <span className="text-muted-foreground">You</span>
                    ) : user.account_status === "suspended" ? (
                      <Button size="sm" variant="outline" onClick={() => reactivate.mutate(user)} disabled={reactivate.isPending}>
                        Reactivate
                      </Button>
                    ) : (
                      <Button size="sm" variant="outline" className="text-destructive" onClick={() => setSuspending(user)}>
                        Suspend
                      </Button>
                    )}
                  </td>
                </tr>
              ))}
            </DataTable>
            <Pager total={users.data?.total ?? 0} limit={PAGE_SIZE} offset={offset} onChange={setOffset} />
          </>
        )}
      </section>
      <UserPanel user={(users.data?.users ?? []).find((u) => u.id === selectedId) ?? null} onClose={() => setSelectedId(null)} />
      </div>

      {suspending && (
        <SuspendDialog
          user={suspending}
          onClose={() => setSuspending(null)}
          onDone={() => {
            setNotice({ tone: "success", text: `${suspending.full_name} has been suspended.` });
            setSuspending(null);
          }}
        />
      )}
    </>
  );
}

function SuspendDialog({ user, onClose, onDone }: { user: AdminUser; onClose: () => void; onDone: () => void }) {
  const queryClient = useQueryClient();
  const reasonId = useId();
  const [reason, setReason] = useState("");

  const suspend = useMutation({
    mutationFn: () => adminApi.suspendUser(user.id, reason.trim()),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["admin", "users"] });
      onDone();
    },
  });

  return (
    <Dialog
      kicker="Suspend account"
      title={`Suspend ${user.full_name}?`}
      onClose={onClose}
      size="md"
      footer={
        <>
          <Button variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="destructive" onClick={() => suspend.mutate()} disabled={!reason.trim() || suspend.isPending}>
            {suspend.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
            Suspend
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <p className="text-sm text-muted-foreground">
          {user.email} will be signed out and blocked from Jobira until you reactivate the account. Their jobs, bookings and messages are kept.
        </p>
        <FormField id={reasonId} label="Reason" hint="Kept on the account for other admins to see.">
          <Textarea id={reasonId} rows={3} value={reason} onChange={(e) => setReason(e.target.value)} maxLength={500} />
        </FormField>
        {suspend.isError && <FormError>{errorMessage(suspend.error, "Could not suspend the account.")}</FormError>}
      </div>
    </Dialog>
  );
}

function initialsOf(name: string) {
  return (
    name
      .split(/\s+/)
      .filter(Boolean)
      .slice(0, 2)
      .map((part) => part[0]?.toUpperCase())
      .join("") || "?"
  );
}

// Details for the selected user. Professionals also get their public track record.
function UserPanel({ user, onClose }: { user: AdminUser | null; onClose: () => void }) {
  const reputation = useQuery({ queryKey: ["reputation", user?.id], queryFn: () => reputationApi.get(user!.id), enabled: user?.role === "cleaner", retry: false });

  if (!user) {
    return (
      <aside className="dashboard-card hidden h-fit p-5 text-sm text-muted-foreground xl:block">
        <Users className="mb-2 h-5 w-5" aria-hidden="true" />
        Select a user to see their details.
      </aside>
    );
  }

  const rep = reputation.data;
  return (
    <aside className="dashboard-card h-fit p-5 xl:sticky xl:top-24" aria-label={`${user.full_name} details`}>
      <div className="flex items-start gap-3">
        <span className="flex h-12 w-12 shrink-0 items-center justify-center rounded-full bg-soft-green font-display font-semibold text-secondary-foreground" aria-hidden="true">
          {initialsOf(user.full_name)}
        </span>
        <div className="min-w-0 flex-1">
          <p className="flex flex-wrap items-center gap-2 font-display text-lg font-semibold">
            {user.full_name} <StatusPill status={user.account_status} />
          </p>
          <p className="truncate text-xs text-muted-foreground">{user.email}</p>
        </div>
        <Button variant="ghost" size="icon" onClick={onClose} aria-label="Close details">
          <X />
        </Button>
      </div>
      <dl className="mt-4 divide-y divide-border text-sm">
        {[
          ["Account", `#${user.id}`],
          ["Role", user.role === "cleaner" ? "Professional" : user.role === "company" ? "Cleaning company" : user.role],
          ["Joined", formatDate(user.created_at)],
          ...(user.suspended_at ? [["Suspended", `${formatDate(user.suspended_at)}${user.suspension_reason ? ` · ${user.suspension_reason}` : ""}`]] : []),
        ].map(([label, value]) => (
          <div key={label} className="flex justify-between gap-3 py-2">
            <dt className="text-muted-foreground">{label}</dt>
            <dd className="text-right font-semibold capitalize [overflow-wrap:anywhere]">{value}</dd>
          </div>
        ))}
      </dl>
      {user.role === "cleaner" && (
        <div className="mt-4">
          <p className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">Track record</p>
          {reputation.isLoading ? (
            <StatePanel kind="loading" compact />
          ) : rep ? (
            <dl className="mt-2 grid grid-cols-2 gap-2 text-center">
              {[
                ["Rating", rep.total_reviews > 0 ? `${rep.average_rating.toFixed(1)} (${rep.total_reviews})` : "—"],
                ["Completed jobs", rep.completed_jobs],
                ["Repeat clients", rep.repeat_clients],
                ["Reliability", rep.reliability_score],
                ["Cancellation rate", rep.total_bookings > 0 ? `${rep.cancellation_rate}%` : "—"],
                ["Response rate", rep.eligible_response_messages > 0 ? `${rep.response_rate}%` : "—"],
              ].map(([label, value]) => (
                <div key={label as string} className="rounded-lg bg-secondary/60 p-2">
                  <dd className="font-display font-semibold">{value}</dd>
                  <dt className="text-[11px] text-muted-foreground">{label}</dt>
                </div>
              ))}
            </dl>
          ) : (
            <p className="mt-1 text-sm text-muted-foreground">No track record yet.</p>
          )}
          <Button asChild variant="outline" size="sm" className="mt-3 w-full">
            <Link to="/professionals/$cleanerId" params={{ cleanerId: String(user.id) }}>
              View public profile
            </Link>
          </Button>
        </div>
      )}
    </aside>
  );
}

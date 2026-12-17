import { useId, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Building2, Loader2, Plus, Search, UserPlus } from "lucide-react";
import { PortalTitle } from "@/components/jobira/portal-shell";
import { PortalHero } from "@/components/jobira/insights";
import { CompanyOverview } from "@/components/jobira/company-overview";
import { greeting } from "@/lib/insights";
import { FormError, FormField, Notice, selectClassName, type NoticeValue } from "@/components/jobira/dialog";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { companiesApi, type CompanyMember, type CompanyMembership, type WorkspaceType } from "@/lib/api";
import { classifyApiError, errorMessage, isApiErrorStatus } from "@/lib/api-errors";
import { useAuth } from "@/lib/auth-context";
import { userWorkspaceType, WORKSPACE_WORDS } from "@/lib/account-families";
import { cn } from "@/lib/utils";

// A pair, team, company or agency: set it up, then manage its people. Pairs and
// teams see it in the professional portal, companies and agencies in the client one.
export function WorkspacePage() {
  const { user } = useAuth();
  const type = userWorkspaceType(user);
  const memberships = useQuery({ queryKey: ["companies", "mine"], queryFn: companiesApi.listMine });
  const [selectedId, setSelectedId] = useState<number | null>(null);

  if (memberships.isLoading) return <StatePanel kind="loading" title="Loading…" />;
  if (memberships.isError) return <ErrorState error={memberships.error} onRetry={() => void memberships.refetch()} />;

  const list = memberships.data ?? [];
  if (list.length === 0) {
    if (type) return <CreateWorkspace type={type} />;
    return (
      <StatePanel
        kind="empty"
        title="You're not part of a company"
        message="If a company or team adds you as a member, it will appear here."
      />
    );
  }

  const selected = list.find((m) => m.company.id === selectedId) ?? list[0];
  const worksAsProfessional = user?.role === "cleaner";

  return (
    <>
      <PortalHero
        kicker={greeting()}
        title={selected.company.name}
        copy={selected.company.description || (worksAsProfessional ? "Manage who you work with and find jobs together." : "Post jobs, manage your team and grow your business with trusted professionals.")}
        actions={
          <>
            {worksAsProfessional ? (
              <Button asChild>
                <Link to="/jobs">
                  <Search /> Find jobs
                </Link>
              </Button>
            ) : (
              <>
                <Button asChild>
                  <Link to="/client/post-job">
                    <Plus /> Post a job
                  </Link>
                </Button>
                <Button asChild variant="outline">
                  <Link to="/professionals">Find professionals</Link>
                </Button>
              </>
            )}
            {list.length > 1 && (
              <label className="text-xs font-semibold text-muted-foreground">
                <span className="sr-only">Company</span>
                <select className={cn(selectClassName, "h-10 min-w-48")} value={selected.company.id} onChange={(e) => setSelectedId(Number(e.target.value))}>
                  {list.map((m) => (
                    <option key={m.company.id} value={m.company.id}>
                      {m.company.name}
                    </option>
                  ))}
                </select>
              </label>
            )}
          </>
        }
        quote="Reliable people. Cleaner spaces."
      />
      <CompanyWorkspace membership={selected} type={type} showJobs={!worksAsProfessional} />
    </>
  );
}

function CreateWorkspace({ type }: { type: WorkspaceType }) {
  const words = WORKSPACE_WORDS[type];
  const queryClient = useQueryClient();
  const nameId = useId();
  const descriptionId = useId();
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");

  const create = useMutation({
    mutationFn: () => companiesApi.create({ name: name.trim(), description: description.trim(), account_type: type }),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ["companies"] }),
  });

  return (
    <>
      <PortalTitle title={words.setUpTitle} description={words.setUpDescription} />
      <form
        className="dashboard-card max-w-xl space-y-4 p-6"
        onSubmit={(e) => {
          e.preventDefault();
          if (name.trim()) create.mutate();
        }}
      >
        <FormField id={nameId} label={words.nameLabel}>
          <Input id={nameId} value={name} onChange={(e) => setName(e.target.value)} placeholder={words.namePlaceholder} required maxLength={200} />
        </FormField>
        <FormField id={descriptionId} label="Description" hint="Optional.">
          <Textarea id={descriptionId} value={description} onChange={(e) => setDescription(e.target.value)} rows={3} />
        </FormField>
        {create.isError && <FormError>{errorMessage(create.error, `Could not create the ${words.noun}.`)}</FormError>}
        <Button type="submit" disabled={!name.trim() || create.isPending}>
          {create.isPending ? <Loader2 className="h-4 w-4 animate-spin" /> : <Building2 className="h-4 w-4" />}
          Create {words.noun}
        </Button>
      </form>
    </>
  );
}

function CompanyWorkspace({ membership, type, showJobs }: { membership: CompanyMembership; type: WorkspaceType | null; showJobs: boolean }) {
  const noun = type ? WORKSPACE_WORDS[type].noun : "company";
  // Agencies post vacancies; they have no cleaner seats to fill.
  const hasTeam = type !== "recruiter";
  const companyId = membership.company.id;
  const isManager = membership.status === "active" && (membership.role === "owner" || membership.role === "admin");
  const [notice, setNotice] = useState<NoticeValue | null>(null);

  const dashboard = useQuery({
    queryKey: ["companies", companyId, "dashboard"],
    queryFn: () => companiesApi.getDashboard(companyId),
    enabled: isManager,
    // 402 means there is no plan yet, so asking again won't help.
    retry: (count, error) => count < 3 && !isApiErrorStatus(error, 402),
  });

  if (!isManager) {
    return (
      <StatePanel
        kind="forbidden"
        title={`Only owners and admins can manage this ${noun}`}
        message={`You're a ${membership.role} here${membership.status === "inactive" ? " and your membership is inactive" : ""}.`}
      />
    );
  }

  const seats = dashboard.data?.seat_usage;

  return (
    <div className="space-y-4">
      {dashboard.isLoading ? (
        <StatePanel kind="loading" title="Loading dashboard…" compact />
      ) : (
        <>
          {/* The seat dashboard fails for a company without a plan; the jobs and
              team overview still work, so show those with a note. */}
          {isApiErrorStatus(dashboard.error, 402) && hasTeam && (
            <p role="status" className="mb-4 rounded-lg border border-warning/30 bg-warning/5 p-3 text-sm">
              You can add people once your {noun} is on a plan.{" "}
              <Link to="/pricing" className="font-semibold text-primary hover:underline">
                See plans
              </Link>
            </p>
          )}
          {dashboard.isError && !isApiErrorStatus(dashboard.error, 402) && hasTeam && <ErrorState error={dashboard.error} onRetry={() => void dashboard.refetch()} compact />}
          {showJobs && <CompanyOverview companyId={companyId} dashboard={dashboard.data} />}
        </>
      )}

      {hasTeam && (
        <>
          <h2 className="pt-4 font-display text-xl font-semibold">{type === "duo" ? "The two of you" : "Manage your team"}</h2>

          {seats && seats.seats_remaining <= 0 && (
            <StatePanel
              kind="limit"
              title="All places are in use"
              message="Deactivate someone to free a place, or choose a bigger plan."
              compact
            />
          )}

          {notice && <Notice notice={notice} onDismiss={() => setNotice(null)} />}

          <AddMemberForm companyId={companyId} canAddAdmins={membership.role === "owner" && showJobs} onDone={setNotice} />
          <MembersTable companyId={companyId} myRole={membership.role} canMakeAdmins={showJobs} onDone={setNotice} />
        </>
      )}
    </div>
  );
}

function useInvalidateCompany(companyId: number) {
  const queryClient = useQueryClient();
  return () => {
    void queryClient.invalidateQueries({ queryKey: ["companies", companyId] });
  };
}

function companyErrorText(error: unknown, fallback: string): string {
  if (isApiErrorStatus(error, 402)) return "There are no free places. Deactivate someone first, or choose a plan that allows more people.";
  if (classifyApiError(error) === "forbidden") return "You don't have permission to do that.";
  return errorMessage(error, fallback);
}

function AddMemberForm({ companyId, canAddAdmins, onDone }: { companyId: number; canAddAdmins: boolean; onDone: (n: NoticeValue) => void }) {
  const userId = useId();
  const roleId = useId();
  const [memberId, setMemberId] = useState("");
  const [role, setRole] = useState<"cleaner" | "admin">("cleaner");
  const invalidate = useInvalidateCompany(companyId);

  const add = useMutation({
    mutationFn: () => companiesApi.addMember(companyId, { user_id: Number(memberId), role }),
    onSuccess: () => {
      onDone({ tone: "success", text: `User #${memberId} added as ${role}.` });
      setMemberId("");
      invalidate();
    },
  });

  const valid = Number.isInteger(Number(memberId)) && Number(memberId) > 0;

  return (
    <form
      className="dashboard-card flex flex-wrap items-end gap-3 p-5"
      onSubmit={(e) => {
        e.preventDefault();
        if (valid) add.mutate();
      }}
    >
      <div className="min-w-40 flex-1">
        <FormField id={userId} label="User ID" hint="Cleaners can find their user ID on their Profile & Rates page.">
          <Input id={userId} inputMode="numeric" value={memberId} onChange={(e) => setMemberId(e.target.value.replace(/\D/g, ""))} />
        </FormField>
      </div>
      <div className="w-40">
        <FormField id={roleId} label="Role">
          <select id={roleId} className={selectClassName} value={role} onChange={(e) => setRole(e.target.value as "cleaner" | "admin")}>
            <option value="cleaner">Cleaner</option>
            {canAddAdmins && <option value="admin">Admin</option>}
          </select>
        </FormField>
      </div>
      <Button type="submit" disabled={!valid || add.isPending} className="mb-[22px]">
        {add.isPending ? <Loader2 className="h-4 w-4 animate-spin" /> : <UserPlus className="h-4 w-4" />}
        Add member
      </Button>
      {add.isError && (
        <div className="w-full">
          <FormError>{companyErrorText(add.error, "Could not add the member.")}</FormError>
        </div>
      )}
    </form>
  );
}

function MembersTable({ companyId, myRole, canMakeAdmins, onDone }: { companyId: number; myRole: CompanyMembership["role"]; canMakeAdmins: boolean; onDone: (n: NoticeValue) => void }) {
  const { user } = useAuth();
  const invalidate = useInvalidateCompany(companyId);
  const members = useQuery({
    queryKey: ["companies", companyId, "members"],
    queryFn: () => companiesApi.listMembers(companyId),
  });

  const action = useMutation({
    mutationFn: async ({ kind, member }: { kind: "remove" | "activate" | "deactivate" | "make-admin" | "make-cleaner"; member: CompanyMember }) => {
      switch (kind) {
        case "remove":
          return companiesApi.removeMember(companyId, member.user_id);
        case "activate":
          return companiesApi.updateMemberStatus(companyId, member.user_id, "active");
        case "deactivate":
          return companiesApi.updateMemberStatus(companyId, member.user_id, "inactive");
        case "make-admin":
          return companiesApi.updateMemberRole(companyId, member.user_id, "admin");
        case "make-cleaner":
          return companiesApi.updateMemberRole(companyId, member.user_id, "cleaner");
      }
    },
    onSuccess: (_, { member }) => {
      onDone({ tone: "success", text: `${member.full_name} updated.` });
      invalidate();
    },
    onError: (error) => onDone({ tone: "error", text: companyErrorText(error, "Could not update the member.") }),
  });

  // Owners manage everyone but themselves; admins manage cleaners only.
  const canManage = (member: CompanyMember) =>
    member.role !== "owner" && member.user_id !== user?.id && (myRole === "owner" || member.role === "cleaner");

  return (
    <section className="dashboard-card" aria-labelledby="members-heading">
      <h2 id="members-heading" className="border-b border-border p-4 font-display text-lg font-semibold">
        Team members
      </h2>
      <div className="p-4">
        {members.isLoading ? (
          <StatePanel kind="loading" title="Loading members…" compact />
        ) : members.isError ? (
          <ErrorState error={members.error} onRetry={() => void members.refetch()} compact />
        ) : (members.data ?? []).length === 0 ? (
          <StatePanel kind="empty" title="No members yet" compact />
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[640px] text-left text-sm">
              <thead className="text-xs uppercase tracking-wide text-muted-foreground">
                <tr>
                  <th className="py-2 pr-3 font-semibold">Name</th>
                  <th className="py-2 pr-3 font-semibold">Role</th>
                  <th className="py-2 pr-3 font-semibold">Status</th>
                  <th className="py-2 pr-3 font-semibold">Reliability</th>
                  <th className="py-2 font-semibold">
                    <span className="sr-only">Actions</span>
                  </th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border">
                {members.data!.map((member) => {
                  const busy = action.isPending && action.variables?.member.user_id === member.user_id;
                  return (
                    <tr key={member.id}>
                      <td className="py-3 pr-3">
                        <p className="font-semibold">{member.full_name}</p>
                        <p className="text-xs text-muted-foreground">
                          User #{member.user_id}
                          {member.is_verified && " · Verified"}
                          {member.badge && ` · ${member.badge}`}
                        </p>
                      </td>
                      <td className="py-3 pr-3 capitalize">{member.role}</td>
                      <td className="py-3 pr-3">
                        <span
                          className={cn(
                            "rounded-full px-2 py-0.5 text-xs font-semibold capitalize",
                            member.status === "active" ? "bg-soft-green text-brand-leaf" : "bg-secondary text-muted-foreground",
                          )}
                        >
                          {member.status}
                        </span>
                      </td>
                      <td className="py-3 pr-3">{member.reliability_score}</td>
                      <td className="py-3">
                        {canManage(member) && (
                          <div className="flex flex-wrap justify-end gap-1">
                            {busy && <Loader2 className="h-4 w-4 animate-spin self-center" aria-label="Updating" />}
                            <Button
                              size="sm"
                              variant="ghost"
                              disabled={action.isPending}
                              onClick={() => action.mutate({ kind: member.status === "active" ? "deactivate" : "activate", member })}
                            >
                              {member.status === "active" ? "Deactivate" : "Activate"}
                            </Button>
                            {myRole === "owner" && canMakeAdmins && (
                              <Button
                                size="sm"
                                variant="ghost"
                                disabled={action.isPending}
                                onClick={() => action.mutate({ kind: member.role === "admin" ? "make-cleaner" : "make-admin", member })}
                              >
                                {member.role === "admin" ? "Make cleaner" : "Make admin"}
                              </Button>
                            )}
                            <Button
                              size="sm"
                              variant="ghost"
                              className="text-destructive hover:text-destructive"
                              disabled={action.isPending}
                              onClick={() => {
                                if (window.confirm(`Remove ${member.full_name} from the team?`)) action.mutate({ kind: "remove", member });
                              }}
                            >
                              Remove
                            </Button>
                          </div>
                        )}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </section>
  );
}

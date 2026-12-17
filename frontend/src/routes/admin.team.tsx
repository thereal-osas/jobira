import { useId, useState } from "react";
import { createFileRoute } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Loader2, UserPlus } from "lucide-react";
import { PortalTitle } from "@/components/jobira/portal-shell";
import { Dialog, FormError, FormField, Notice, type NoticeValue } from "@/components/jobira/dialog";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { adminApi, REVIEW_VERIFICATIONS, type RestrictedAdmin } from "@/lib/api";
import { errorMessage, isApiErrorStatus } from "@/lib/api-errors";
import { cn } from "@/lib/utils";

export const Route = createFileRoute("/admin/team")({
  head: () => ({ meta: [{ title: "Admin team | Jobira Admin" }, { name: "description", content: "Choose who can check verification documents." }] }),
  component: AdminTeamPage,
});

// adminaccess.CreateRestricted: bcrypt stops at 72 bytes.
const MIN_PASSWORD = 12;
const MAX_PASSWORD = 72;

function AdminTeamPage() {
  const [adding, setAdding] = useState(false);
  const [editing, setEditing] = useState<RestrictedAdmin | null>(null);
  const [notice, setNotice] = useState<NoticeValue | null>(null);
  const team = useQuery({ queryKey: ["admin", "team"], queryFn: adminApi.listTeam });

  return (
    <>
      <PortalTitle
        title="Admin team"
        description="Admins you add here can only check verification documents. They can't see users, payments or anything else. Keep this list short."
        action={
          <Button onClick={() => setAdding(true)}>
            <UserPlus /> Add an admin
          </Button>
        }
      />
      {notice && <Notice notice={notice} onDismiss={() => setNotice(null)} />}

      <div className="mt-4">
        {team.isLoading ? (
          <StatePanel kind="loading" title="Loading the admin team…" />
        ) : team.isError ? (
          <ErrorState error={team.error} onRetry={() => void team.refetch()} />
        ) : (team.data ?? []).length === 0 ? (
          <StatePanel kind="empty" title="No other admins yet" message="Super admins can already check documents. Add an admin to share the work." />
        ) : (
          <ul className="grid gap-3 lg:grid-cols-2">
            {team.data!.map((admin) => (
              <TeamMember key={admin.user_id} admin={admin} onEdit={() => setEditing(admin)} />
            ))}
          </ul>
        )}
      </div>

      {adding && (
        <AddAdminDialog
          onClose={() => setAdding(false)}
          onDone={(next) => {
            setAdding(false);
            setNotice(next);
          }}
        />
      )}
      {editing && (
        <EditAccessDialog
          admin={editing}
          onClose={() => setEditing(null)}
          onDone={(text) => {
            setEditing(null);
            setNotice({ tone: "success", text });
          }}
        />
      )}
    </>
  );
}

function useMemberAccess(userId: number) {
  return useQuery({ queryKey: ["admin", "team", userId], queryFn: () => adminApi.getTeamMember(userId) });
}

function TeamMember({ admin, onEdit }: { admin: RestrictedAdmin; onEdit: () => void }) {
  const access = useMemberAccess(admin.user_id);
  const canReview = access.data?.permissions?.[REVIEW_VERIFICATIONS] === true;

  return (
    <li className="dashboard-card flex items-start justify-between gap-3 p-5">
      <div className="min-w-0">
        <p className="flex flex-wrap items-center gap-2 font-display font-semibold">
          {admin.full_name}
          <span className={cn("rounded-full px-2 py-0.5 text-xs font-semibold", admin.enabled ? "bg-soft-green text-brand-leaf" : "bg-secondary text-muted-foreground")}>
            {admin.enabled ? "Active" : "Switched off"}
          </span>
        </p>
        <p className="truncate text-xs text-muted-foreground">{admin.email}</p>
        <p className="mt-2 text-sm">
          {access.isLoading ? "Checking access…" : access.isError ? "Couldn't load their access." : canReview ? "Can check verification documents" : "Can't check documents"}
        </p>
      </div>
      <Button size="sm" variant="outline" onClick={onEdit} aria-label={`Change access for ${admin.full_name}`}>
        Change access
      </Button>
    </li>
  );
}

function AddAdminDialog({ onClose, onDone }: { onClose: () => void; onDone: (notice: NoticeValue) => void }) {
  const queryClient = useQueryClient();
  const ids = { name: useId(), email: useId(), password: useId() };
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");

  const passwordBytes = new TextEncoder().encode(password).length;
  const valid = name.trim() !== "" && email.trim() !== "" && passwordBytes >= MIN_PASSWORD && passwordBytes <= MAX_PASSWORD;

  const create = useMutation({
    mutationFn: async (): Promise<NoticeValue> => {
      const permissions = [REVIEW_VERIFICATIONS];
      const created = await adminApi.createTeamMember({ full_name: name.trim(), email: email.trim(), password, permissions });
      try {
        // New admins start switched off.
        await adminApi.updateTeamMember(created.user_id, { enabled: true, permissions, reason: "Added to check verification documents" });
        return { tone: "success", text: `${name.trim()} can now sign in and check documents.` };
      } catch {
        return { tone: "error", text: `${name.trim()} was added but is still switched off. Use Change access to turn them on.` };
      }
    },
    onSuccess: (notice) => {
      void queryClient.invalidateQueries({ queryKey: ["admin", "team"] });
      onDone(notice);
    },
  });

  return (
    <Dialog title="Add an admin" kicker="Admin team" size="md" onClose={onClose}>
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault();
          if (valid) create.mutate();
        }}
      >
        <FormField id={ids.name} label="Full name">
          <Input id={ids.name} value={name} onChange={(e) => setName(e.target.value)} maxLength={100} required autoComplete="off" />
        </FormField>
        <FormField id={ids.email} label="Email" hint="Use an address that doesn't have a Jobira account yet.">
          <Input id={ids.email} type="email" value={email} onChange={(e) => setEmail(e.target.value)} required autoComplete="off" />
        </FormField>
        <FormField id={ids.password} label="Password" hint={`At least ${MIN_PASSWORD} characters. Share it with them privately.`}>
          <Input id={ids.password} type="password" value={password} onChange={(e) => setPassword(e.target.value)} required autoComplete="new-password" />
        </FormField>
        {create.isError && (
          <FormError>
            {isApiErrorStatus(create.error, 500) ? "Could not add them. Check the email isn't already used on Jobira." : errorMessage(create.error, "Could not add the admin.")}
          </FormError>
        )}
        <div className="flex justify-end gap-2">
          <Button type="button" variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button type="submit" disabled={!valid || create.isPending}>
            {create.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
            Add admin
          </Button>
        </div>
      </form>
    </Dialog>
  );
}

function EditAccessDialog({ admin, onClose, onDone }: { admin: RestrictedAdmin; onClose: () => void; onDone: (text: string) => void }) {
  const queryClient = useQueryClient();
  const access = useMemberAccess(admin.user_id);
  const ids = { enabled: useId(), review: useId(), reason: useId() };
  const [enabled, setEnabled] = useState(admin.enabled);
  // null until changed, so it follows the loaded value.
  const [review, setReview] = useState<boolean | null>(null);
  const [reason, setReason] = useState("");

  const held = Object.entries(access.data?.permissions ?? {}).filter(([, allowed]) => allowed).map(([permission]) => permission);
  const canReview = review ?? held.includes(REVIEW_VERIFICATIONS);

  const save = useMutation({
    mutationFn: () =>
      adminApi.updateTeamMember(admin.user_id, {
        enabled,
        permissions: [...held.filter((permission) => permission !== REVIEW_VERIFICATIONS), ...(canReview ? [REVIEW_VERIFICATIONS] : [])],
        reason: reason.trim(),
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["admin", "team"] });
      onDone(`${admin.full_name}'s access is updated.`);
    },
  });

  return (
    <Dialog
      title={`Change access for ${admin.full_name}`}
      kicker="Admin team"
      size="md"
      onClose={onClose}
      footer={
        <>
          <Button variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button onClick={() => save.mutate()} disabled={!access.data || !reason.trim() || save.isPending}>
            {save.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
            Save
          </Button>
        </>
      }
    >
      {access.isLoading ? (
        <StatePanel kind="loading" compact />
      ) : access.isError ? (
        <ErrorState error={access.error} onRetry={() => void access.refetch()} compact />
      ) : (
        <div className="space-y-4">
          <label htmlFor={ids.enabled} className="flex items-center gap-2 text-sm font-semibold">
            <input id={ids.enabled} type="checkbox" checked={enabled} onChange={(e) => setEnabled(e.target.checked)} />
            Can sign in to the admin area
          </label>
          <label htmlFor={ids.review} className="flex items-center gap-2 text-sm font-semibold">
            <input id={ids.review} type="checkbox" checked={canReview} onChange={(e) => setReview(e.target.checked)} />
            Can check verification documents
          </label>
          <FormField id={ids.reason} label="Reason" hint="Kept in the audit log.">
            <Textarea id={ids.reason} rows={2} value={reason} onChange={(e) => setReason(e.target.value)} maxLength={500} />
          </FormField>
          {save.isError && <FormError>{errorMessage(save.error, "Could not update their access.")}</FormError>}
        </div>
      )}
    </Dialog>
  );
}

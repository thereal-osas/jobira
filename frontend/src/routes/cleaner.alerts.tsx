import { useId, useState } from "react";
import { createFileRoute } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { BellRing, Loader2, Pencil, Plus, Trash2 } from "lucide-react";
import { PortalTitle } from "@/components/jobira/portal-shell";
import { Dialog, FormError, FormField, Notice, type NoticeValue } from "@/components/jobira/dialog";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { jobAlertsApi, profilesApi, type JobAlert } from "@/lib/api";
import { errorMessage } from "@/lib/api-errors";
import { cn } from "@/lib/utils";

export const Route = createFileRoute("/cleaner/alerts")({
  head: () => ({ meta: [{ title: "Job alerts | Jobira" }, { name: "description", content: "Get notified about new jobs that match what you're looking for." }] }),
  component: JobAlertsPage,
});

function JobAlertsPage() {
  const queryClient = useQueryClient();
  const [editing, setEditing] = useState<JobAlert | "new" | null>(null);
  const [notice, setNotice] = useState<NoticeValue | null>(null);
  const alerts = useQuery({ queryKey: ["job-alerts"], queryFn: jobAlertsApi.listMine });
  const refresh = () => void queryClient.invalidateQueries({ queryKey: ["job-alerts"] });

  const toggle = useMutation({
    mutationFn: (alert: JobAlert) =>
      jobAlertsApi.update(alert.id, {
        location: alert.location,
        job_type: alert.job_type,
        minimum_budget: alert.minimum_budget,
        is_active: !alert.is_active,
      }),
    onSuccess: refresh,
    onError: (err) => setNotice({ tone: "error", text: errorMessage(err, "Could not update the alert.") }),
  });

  const remove = useMutation({
    mutationFn: (alert: JobAlert) => jobAlertsApi.delete(alert.id),
    onSuccess: () => {
      setNotice({ tone: "success", text: "Alert deleted." });
      refresh();
    },
    onError: (err) => setNotice({ tone: "error", text: errorMessage(err, "Could not delete the alert.") }),
  });

  const list = alerts.data ?? [];

  return (
    <>
      <PortalTitle
        title="Job alerts"
        description="Tell us what you're looking for and we'll notify you when matching jobs are posted."
        action={
          <Button onClick={() => setEditing("new")}>
            <Plus className="h-4 w-4" />
            New alert
          </Button>
        }
      />
      {notice && <Notice notice={notice} onDismiss={() => setNotice(null)} />}
      <div className="mt-4">
        {alerts.isLoading ? (
          <StatePanel kind="loading" title="Loading alerts…" />
        ) : alerts.isError ? (
          <ErrorState error={alerts.error} onRetry={() => void alerts.refetch()} />
        ) : list.length === 0 ? (
          <StatePanel
            kind="empty"
            title="No job alerts yet"
            message="Create an alert for a location and type of job."
            action={
              <Button size="sm" onClick={() => setEditing("new")}>
                New alert
              </Button>
            }
          />
        ) : (
          <ul className="dashboard-card divide-y divide-border">
            {list.map((alert) => (
              <li key={alert.id} className="flex flex-wrap items-center justify-between gap-3 p-4">
                <div className="flex min-w-0 items-start gap-3">
                  <BellRing className={cn("mt-0.5 h-4 w-4", alert.is_active ? "text-brand-leaf" : "text-muted-foreground")} aria-hidden="true" />
                  <div>
                    <p className="font-semibold">
                      {alert.job_type} in {alert.location}
                    </p>
                    <p className="text-xs text-muted-foreground">
                      {alert.minimum_budget > 0 ? `Budget from £${alert.minimum_budget}` : "Any budget"} · {alert.is_active ? "On" : "Paused"}
                    </p>
                  </div>
                </div>
                <div className="flex flex-wrap gap-1">
                  <Button size="sm" variant="ghost" disabled={toggle.isPending} onClick={() => toggle.mutate(alert)} aria-pressed={alert.is_active}>
                    {alert.is_active ? "Pause" : "Turn on"}
                  </Button>
                  <Button size="sm" variant="ghost" onClick={() => setEditing(alert)} aria-label={`Edit alert for ${alert.job_type} in ${alert.location}`}>
                    <Pencil className="h-4 w-4" />
                  </Button>
                  <Button
                    size="sm"
                    variant="ghost"
                    className="text-destructive hover:text-destructive"
                    disabled={remove.isPending}
                    onClick={() => {
                      if (window.confirm("Delete this alert?")) remove.mutate(alert);
                    }}
                    aria-label={`Delete alert for ${alert.job_type} in ${alert.location}`}
                  >
                    <Trash2 className="h-4 w-4" />
                  </Button>
                </div>
              </li>
            ))}
          </ul>
        )}
      </div>

      {editing && (
        <AlertDialog
          alert={editing === "new" ? null : editing}
          onClose={() => setEditing(null)}
          onSaved={() => {
            setNotice({ tone: "success", text: editing === "new" ? "Alert created." : "Alert updated." });
            setEditing(null);
            refresh();
          }}
        />
      )}
    </>
  );
}

function AlertDialog({ alert, onClose, onSaved }: { alert: JobAlert | null; onClose: () => void; onSaved: () => void }) {
  const locationId = useId();
  const typeId = useId();
  const budgetId = useId();
  const typesListId = useId();
  const [location, setLocation] = useState(alert?.location ?? "");
  const [jobType, setJobType] = useState(alert?.job_type ?? "");
  const [budget, setBudget] = useState(alert ? String(alert.minimum_budget) : "0");

  // Suggest the services from the cleaner's own profile.
  const profile = useQuery({ queryKey: ["cleaner-profile-me"], queryFn: profilesApi.getMine, retry: false });
  const suggestions = (profile.data?.services_offered ?? "")
    .split(",")
    .map((s) => s.trim())
    .filter(Boolean);

  const save = useMutation({
    mutationFn: () => {
      const data = { location: location.trim(), job_type: jobType.trim(), minimum_budget: Math.max(0, Number(budget) || 0) };
      return alert ? jobAlertsApi.update(alert.id, { ...data, is_active: alert.is_active }) : jobAlertsApi.create(data);
    },
    onSuccess: onSaved,
  });

  const valid = location.trim() !== "" && jobType.trim() !== "";

  return (
    <Dialog
      kicker="Job alert"
      title={alert ? "Edit alert" : "New alert"}
      onClose={onClose}
      size="md"
      footer={
        <>
          <Button variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button onClick={() => save.mutate()} disabled={!valid || save.isPending}>
            {save.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
            Save alert
          </Button>
        </>
      }
    >
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault();
          if (valid) save.mutate();
        }}
      >
        <FormField id={locationId} label="Location" hint="A town, area or postcode.">
          <Input id={locationId} value={location} onChange={(e) => setLocation(e.target.value)} required />
        </FormField>
        <FormField id={typeId} label="Type of job">
          <Input id={typeId} list={typesListId} value={jobType} onChange={(e) => setJobType(e.target.value)} required />
          <datalist id={typesListId}>
            {suggestions.map((s) => (
              <option key={s} value={s} />
            ))}
          </datalist>
        </FormField>
        <FormField id={budgetId} label="Minimum budget (£)" hint="0 for any budget.">
          <Input id={budgetId} type="number" min={0} value={budget} onChange={(e) => setBudget(e.target.value)} />
        </FormField>
        {save.isError && <FormError>{errorMessage(save.error, "Could not save the alert.")}</FormError>}
        <button type="submit" hidden />
      </form>
    </Dialog>
  );
}

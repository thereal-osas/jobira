import { useId, useState, type FormEvent, type ReactNode } from "react";
import { createFileRoute } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Loader2, Pencil, Plus, Trash2, X, Zap } from "lucide-react";
import { PortalTitle } from "@/components/jobira/portal-shell";
import { CleanerCalendar, NextAvailableSummary } from "@/components/jobira/availability";
import { Dialog, FormError, FormField, Notice, selectClassName, type NoticeValue } from "@/components/jobira/dialog";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { NumberInput } from "@/components/ui/number-input";
import {
  availabilityApi,
  availableNowApi,
  profilesApi,
  type AvailabilitySettingsRequest,
  type AvailabilitySlotStatus,
  type CleanerAvailability,
  type RecurringAvailability,
} from "@/lib/api";
import { errorMessage } from "@/lib/api-errors";
import { useAuth } from "@/lib/auth-context";
import { clock, formatDateTime, formatDay, todayISODate } from "@/lib/bookings";
import { cn } from "@/lib/utils";

export const Route = createFileRoute("/cleaner/availability")({
  head: () => ({
    meta: [
      { title: "Availability | Jobira" },
      { name: "description", content: "Set your weekly hours, date slots, time off and booking rules." },
    ],
  }),
  component: CleanerAvailabilityPage,
});

const weekdays = [
  { index: 1, name: "Monday" },
  { index: 2, name: "Tuesday" },
  { index: 3, name: "Wednesday" },
  { index: 4, name: "Thursday" },
  { index: 5, name: "Friday" },
  { index: 6, name: "Saturday" },
  { index: 0, name: "Sunday" },
];

const statusOptions: { value: AvailabilitySlotStatus; label: string }[] = [
  { value: "available", label: "Available" },
  { value: "busy", label: "Busy" },
  { value: "unavailable", label: "Unavailable" },
];

const statusTone: Record<string, string> = {
  available: "bg-soft-green text-brand-leaf",
  busy: "bg-warning/15 text-warning",
  unavailable: "bg-secondary text-muted-foreground",
};

function StatusPill({ status }: { status: string }) {
  return <span className={cn("rounded px-2 py-0.5 text-[11px] font-semibold capitalize", statusTone[status] ?? statusTone.unavailable)}>{status}</span>;
}

type Notify = (notice: NoticeValue) => void;

function useAvailabilityMutation<TArgs>(fn: (args: TArgs) => Promise<unknown>, success: string, notify: Notify, onDone?: () => void) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["availability"] });
      notify({ tone: "success", text: success });
      onDone?.();
    },
    onError: (err) => notify({ tone: "error", text: errorMessage(err) }),
  });
}

function CleanerAvailabilityPage() {
  const { user } = useAuth();
  const [notice, setNotice] = useState<NoticeValue | null>(null);

  return (
    <>
      <PortalTitle title="Availability" description="Clients can only book you inside the times you publish here, within your booking rules." />
      {notice && <Notice notice={notice} onDismiss={() => setNotice(null)} />}
      <div className="mt-4 space-y-4">
        <AvailableNowSection notify={setNotice} />
        <WeeklyHoursSection notify={setNotice} />
        <DateSlotsSection notify={setNotice} />
        <OverridesSection notify={setNotice} />
        <BlocksSection notify={setNotice} />
        <SettingsSection notify={setNotice} />
        {user && (
          <Section title="What clients see" description="Your public calendar for the next two weeks, combining everything above.">
            <NextAvailableSummary cleanerId={user.id} />
            <div className="mt-3">
              <CleanerCalendar cleanerId={user.id} showReasons />
            </div>
          </Section>
        )}
      </div>
    </>
  );
}

function Section({ title, description, action, children }: { title: string; description: string; action?: ReactNode; children: ReactNode }) {
  return (
    <section className="dashboard-card p-5">
      <div className="flex flex-col gap-3 border-b border-border pb-4 sm:flex-row sm:items-start sm:justify-between">
        <div>
          <h2 className="font-display text-lg font-semibold">{title}</h2>
          <p className="mt-0.5 text-xs text-muted-foreground">{description}</p>
        </div>
        {action}
      </div>
      <div className="mt-4">{children}</div>
    </section>
  );
}

function StatusSelect({ id, value, onChange }: { id: string; value: AvailabilitySlotStatus; onChange: (v: AvailabilitySlotStatus) => void }) {
  return (
    <select id={id} className={selectClassName} value={value} onChange={(e) => onChange(e.target.value as AvailabilitySlotStatus)}>
      {statusOptions.map((o) => (
        <option key={o.value} value={o.value}>
          {o.label}
        </option>
      ))}
    </select>
  );
}

function DeleteButton({ label, onClick, disabled }: { label: string; onClick: () => void; disabled?: boolean }) {
  return (
    <Button size="icon" variant="ghost" className="text-muted-foreground hover:text-destructive" aria-label={label} disabled={disabled} onClick={onClick}>
      <Trash2 className="h-4 w-4" />
    </Button>
  );
}

// ---------------------------------------------------------------------------
// Available Now

function AvailableNowSection({ notify }: { notify: Notify }) {
  const idPrefix = useId();
  const queryClient = useQueryClient();
  const [hours, setHours] = useState(4);
  const [radius, setRadius] = useState(10);
  const [locationInput, setLocationInput] = useState<string | null>(null);
  const [jobTypesInput, setJobTypesInput] = useState<string | null>(null);

  const profileQuery = useQuery({ queryKey: ["cleaner-profile-me"], queryFn: profilesApi.getMine, retry: false });
  const statusQuery = useQuery({ queryKey: ["available-now-me"], queryFn: availableNowApi.getMine });

  // Default to the profile until the cleaner types their own values.
  const location = locationInput ?? profileQuery.data?.location ?? "";
  const jobTypes = jobTypesInput ?? profileQuery.data?.services_offered ?? "";
  const isLive = statusQuery.data?.is_available ?? false;

  const mutation = useMutation({
    mutationFn: async () => {
      if (isLive) return availableNowApi.disableMine();
      const types = jobTypes.split(",").map((t) => t.trim()).filter(Boolean);
      if (!location.trim()) throw new Error("Enter your current base area before going live.");
      if (types.length === 0) throw new Error("Enter at least one job type.");
      return availableNowApi.setMine({ duration_minutes: hours * 60, location: location.trim(), travel_radius_miles: radius, job_types: types });
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["available-now-me"] });
      notify({ tone: "success", text: isLive ? "Available Now turned off." : `You're showing as available now for the next ${hours} hours.` });
    },
    onError: (err) => notify({ tone: "error", text: errorMessage(err, "Could not update Available Now.") }),
  });

  return (
    <Section
      title="Available Now"
      description="Show up for same-day work in client searches for a few hours."
      action={
        <Button variant={isLive ? "destructive" : "default"} onClick={() => mutation.mutate()} disabled={mutation.isPending || statusQuery.isLoading}>
          {mutation.isPending ? <Loader2 className="h-4 w-4 animate-spin" /> : <Zap className="h-4 w-4" />}
          {isLive ? "Turn off" : "Go live"}
        </Button>
      }
    >
      {statusQuery.isError ? (
        <ErrorState compact error={statusQuery.error} onRetry={() => void statusQuery.refetch()} />
      ) : isLive ? (
        <p className="text-sm">
          <span className="mr-2 rounded bg-soft-green px-2 py-0.5 text-xs font-bold text-brand-leaf">Live</span>
          {statusQuery.data?.available_until && <>Until {formatDateTime(statusQuery.data.available_until)} · </>}
          {statusQuery.data?.minutes_remaining} minutes left
        </p>
      ) : (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <FormField id={`${idPrefix}-hours`} label="For">
            <select id={`${idPrefix}-hours`} className={selectClassName} value={hours} onChange={(e) => setHours(Number(e.target.value))}>
              {[1, 2, 4, 6, 8, 12].map((h) => (
                <option key={h} value={h}>
                  {h} {h === 1 ? "hour" : "hours"}
                </option>
              ))}
            </select>
          </FormField>
          <FormField id={`${idPrefix}-radius`} label="Travel radius (miles)">
            <NumberInput id={`${idPrefix}-radius`} min={1} value={radius} onValueChange={setRadius} />
          </FormField>
          <FormField id={`${idPrefix}-location`} label="Base area">
            <Input id={`${idPrefix}-location`} value={location} onChange={(e) => setLocationInput(e.target.value)} placeholder="e.g. M1 1AE" />
          </FormField>
          <FormField id={`${idPrefix}-types`} label="Job types (comma-separated)">
            <Input id={`${idPrefix}-types`} value={jobTypes} onChange={(e) => setJobTypesInput(e.target.value)} />
          </FormField>
        </div>
      )}
    </Section>
  );
}

// ---------------------------------------------------------------------------
// Weekly hours

function WeeklyHoursSection({ notify }: { notify: Notify }) {
  const idPrefix = useId();
  const [adding, setAdding] = useState(false);
  const [days, setDays] = useState<number[]>([]);
  const [start, setStart] = useState("09:00");
  const [end, setEnd] = useState("17:00");
  const [status, setStatus] = useState<AvailabilitySlotStatus>("available");
  const [error, setError] = useState<string | null>(null);
  const [editing, setEditing] = useState<RecurringAvailability | null>(null);

  const listQuery = useQuery({ queryKey: ["availability", "recurring"], queryFn: availabilityApi.listRecurring });

  const reset = () => {
    setAdding(false);
    setDays([]);
    setError(null);
  };

  const createMutation = useAvailabilityMutation(
    () => {
      const slots = days.map((weekday) => ({ weekday, start_time: start, end_time: end, status }));
      return slots.length === 1 ? availabilityApi.createRecurring(slots[0]) : availabilityApi.createRecurringBulk(slots);
    },
    days.length === 1 ? "Weekly hours added." : `Weekly hours added for ${days.length} days.`,
    notify,
    reset,
  );
  const deleteMutation = useAvailabilityMutation((id: number) => availabilityApi.deleteRecurring(id), "Weekly hours removed.", notify);

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (days.length === 0) return setError("Choose at least one day.");
    if (end <= start) return setError("The end time must be after the start time.");
    setError(null);
    createMutation.mutate(undefined);
  };

  const toggleDay = (index: number) => setDays((current) => (current.includes(index) ? current.filter((d) => d !== index) : [...current, index]));
  // Opens the form with one day already ticked.
  const addForDay = (index: number) => {
    setDays([index]);
    setError(null);
    setAdding(true);
  };
  const slots = listQuery.data ?? [];

  return (
    <Section
      title="Weekly hours"
      description="Your regular hours, repeated every week."
      action={
        <Button size="sm" variant={adding ? "secondary" : "default"} onClick={() => (adding ? reset() : setAdding(true))}>
          {adding ? <X className="h-4 w-4" /> : <Plus className="h-4 w-4" />}
          {adding ? "Cancel" : "Add hours"}
        </Button>
      }
    >
      {adding && (
        <form onSubmit={submit} className="mb-4 space-y-3 rounded-lg border border-primary/20 bg-primary/5 p-4">
          {error && <FormError>{error}</FormError>}
          <fieldset>
            <legend className="text-xs font-semibold text-muted-foreground">Days</legend>
            <div className="mt-1.5 flex flex-wrap gap-2">
              {weekdays.map((day) => (
                <label
                  key={day.index}
                  className="flex cursor-pointer items-center gap-1.5 rounded-md border border-border bg-card px-2.5 py-1.5 text-xs font-semibold has-[:checked]:border-primary has-[:checked]:bg-primary/10"
                >
                  <input type="checkbox" className="accent-primary" checked={days.includes(day.index)} onChange={() => toggleDay(day.index)} />
                  {day.name.slice(0, 3)}
                </label>
              ))}
            </div>
          </fieldset>
          <div className="grid gap-3 sm:grid-cols-3">
            <FormField id={`${idPrefix}-start`} label="Start">
              <Input id={`${idPrefix}-start`} type="time" value={start} onChange={(e) => setStart(e.target.value)} />
            </FormField>
            <FormField id={`${idPrefix}-end`} label="End">
              <Input id={`${idPrefix}-end`} type="time" value={end} onChange={(e) => setEnd(e.target.value)} />
            </FormField>
            <FormField id={`${idPrefix}-status`} label="Status">
              <StatusSelect id={`${idPrefix}-status`} value={status} onChange={setStatus} />
            </FormField>
          </div>
          <Button type="submit" size="sm" disabled={createMutation.isPending}>
            {createMutation.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
            Save weekly hours
          </Button>
        </form>
      )}

      {listQuery.isLoading ? (
        <StatePanel kind="loading" compact title="Loading weekly hours…" />
      ) : listQuery.isError ? (
        <ErrorState compact error={listQuery.error} onRetry={() => void listQuery.refetch()} />
      ) : slots.length === 0 ? (
        <StatePanel kind="empty" compact title="No weekly hours yet" message="Add the hours you usually work so clients can book you." />
      ) : (
        <ul className="divide-y divide-border">
          {weekdays.map((day) => {
            const daySlots = slots.filter((s) => s.weekday === day.index).sort((a, b) => a.start_time.localeCompare(b.start_time));
            return (
              <li key={day.index} className="grid gap-2 py-3 sm:grid-cols-[120px_1fr_auto] sm:items-center">
                <span className="text-sm font-semibold">{day.name}</span>
                {daySlots.length === 0 ? (
                  <span className="text-xs text-muted-foreground">Not working</span>
                ) : (
                  <ul className="flex flex-wrap gap-2">
                    {daySlots.map((slot) => {
                      const range = `${clock(slot.start_time)}–${clock(slot.end_time)}`;
                      return (
                        <li key={slot.id} className="flex items-center gap-1 rounded-md border border-border py-0.5 pl-2.5 text-xs">
                          <span className="font-semibold tabular-nums">{range}</span>
                          <StatusPill status={slot.status} />
                          <Button size="icon" variant="ghost" className="h-8 w-8" aria-label={`Edit ${day.name} ${range}`} onClick={() => setEditing(slot)}>
                            <Pencil className="h-3.5 w-3.5" />
                          </Button>
                          <DeleteButton label={`Remove ${day.name} ${range}`} disabled={deleteMutation.isPending} onClick={() => deleteMutation.mutate(slot.id)} />
                        </li>
                      );
                    })}
                  </ul>
                )}
                <Button size="sm" variant="ghost" className="justify-self-start text-xs sm:justify-self-end" onClick={() => addForDay(day.index)}>
                  <Plus className="h-3.5 w-3.5" />
                  Add hours
                  <span className="sr-only"> on {day.name}</span>
                </Button>
              </li>
            );
          })}
        </ul>
      )}

      {editing && <EditWeeklySlotDialog slot={editing} notify={notify} onClose={() => setEditing(null)} />}
    </Section>
  );
}

function EditWeeklySlotDialog({ slot, notify, onClose }: { slot: RecurringAvailability; notify: Notify; onClose: () => void }) {
  const idPrefix = useId();
  const [weekday, setWeekday] = useState(slot.weekday);
  const [start, setStart] = useState(clock(slot.start_time));
  const [end, setEnd] = useState(clock(slot.end_time));
  const [status, setStatus] = useState<AvailabilitySlotStatus>((slot.status as AvailabilitySlotStatus) || "available");
  const [error, setError] = useState<string | null>(null);
  const queryClient = useQueryClient();

  const mutation = useMutation({
    mutationFn: () => availabilityApi.updateRecurring(slot.id, { weekday, start_time: start, end_time: end, status }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["availability"] });
      notify({ tone: "success", text: "Weekly hours updated." });
      onClose();
    },
    onError: (err) => setError(errorMessage(err, "Could not update these hours.")),
  });

  const submit = () => {
    if (end <= start) return setError("The end time must be after the start time.");
    setError(null);
    mutation.mutate();
  };

  return (
    <Dialog
      kicker="Edit weekly hours"
      title={weekdays.find((d) => d.index === slot.weekday)?.name ?? "Weekly hours"}
      onClose={onClose}
      size="md"
      footer={
        <>
          <Button variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button onClick={submit} disabled={mutation.isPending}>
            {mutation.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
            Save
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        {error && <FormError>{error}</FormError>}
        <FormField id={`${idPrefix}-day`} label="Day">
          <select id={`${idPrefix}-day`} className={selectClassName} value={weekday} onChange={(e) => setWeekday(Number(e.target.value))}>
            {weekdays.map((day) => (
              <option key={day.index} value={day.index}>
                {day.name}
              </option>
            ))}
          </select>
        </FormField>
        <div className="grid gap-4 sm:grid-cols-3">
          <FormField id={`${idPrefix}-start`} label="Start">
            <Input id={`${idPrefix}-start`} type="time" value={start} onChange={(e) => setStart(e.target.value)} />
          </FormField>
          <FormField id={`${idPrefix}-end`} label="End">
            <Input id={`${idPrefix}-end`} type="time" value={end} onChange={(e) => setEnd(e.target.value)} />
          </FormField>
          <FormField id={`${idPrefix}-status`} label="Status">
            <StatusSelect id={`${idPrefix}-status`} value={status} onChange={setStatus} />
          </FormField>
        </div>
      </div>
    </Dialog>
  );
}

// ---------------------------------------------------------------------------
// Date-specific slots

function DateSlotsSection({ notify }: { notify: Notify }) {
  const idPrefix = useId();
  const [adding, setAdding] = useState(false);
  const [dateInput, setDateInput] = useState("");
  const [dates, setDates] = useState<string[]>([]);
  const [start, setStart] = useState("09:00");
  const [end, setEnd] = useState("17:00");
  const [status, setStatus] = useState<AvailabilitySlotStatus>("available");
  const [notes, setNotes] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [showPast, setShowPast] = useState(false);
  const [editing, setEditing] = useState<CleanerAvailability | null>(null);

  const listQuery = useQuery({ queryKey: ["availability", "specific"], queryFn: availabilityApi.listMine });

  const reset = () => {
    setAdding(false);
    setDates([]);
    setDateInput("");
    setNotes("");
    setError(null);
  };

  const createMutation = useAvailabilityMutation(
    (dateList: string[]) => {
      const slots = dateList.map((available_date) => ({ available_date, start_time: start, end_time: end, status, notes: notes.trim() }));
      return slots.length === 1 ? availabilityApi.create(slots[0]) : availabilityApi.createBulk(slots);
    },
    "Date slots saved.",
    notify,
    reset,
  );
  const deleteMutation = useAvailabilityMutation((id: number) => availabilityApi.delete(id), "Date slot removed.", notify);

  const addDate = () => {
    if (dateInput && !dates.includes(dateInput)) setDates([...dates, dateInput].sort());
    setDateInput("");
  };

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const all = dateInput && !dates.includes(dateInput) ? [...dates, dateInput].sort() : dates;
    if (all.length === 0) return setError("Add at least one date.");
    if (end <= start) return setError("The end time must be after the start time.");
    setDates(all);
    setDateInput("");
    setError(null);
    createMutation.mutate(all);
  };

  const today = todayISODate();
  const all = [...(listQuery.data ?? [])].sort((a, b) => a.available_date.localeCompare(b.available_date) || a.start_time.localeCompare(b.start_time));
  const visible = showPast ? all : all.filter((s) => s.available_date >= today);
  const pastCount = all.length - all.filter((s) => s.available_date >= today).length;

  return (
    <Section
      title="Date slots"
      description="Extra or one-off times on specific dates. “Book again” requests must fit one of these."
      action={
        <Button size="sm" variant={adding ? "secondary" : "default"} onClick={() => (adding ? reset() : setAdding(true))}>
          {adding ? <X className="h-4 w-4" /> : <Plus className="h-4 w-4" />}
          {adding ? "Cancel" : "Add dates"}
        </Button>
      }
    >
      {adding && (
        <form onSubmit={submit} className="mb-4 space-y-3 rounded-lg border border-primary/20 bg-primary/5 p-4">
          {error && <FormError>{error}</FormError>}
          <div className="flex flex-wrap items-end gap-2">
            <div className="w-full sm:w-48">
              <FormField id={`${idPrefix}-date`} label="Date">
                <Input id={`${idPrefix}-date`} type="date" min={today} value={dateInput} onChange={(e) => setDateInput(e.target.value)} />
              </FormField>
            </div>
            <Button type="button" size="sm" variant="outline" onClick={addDate} disabled={!dateInput}>
              <Plus className="h-4 w-4" />
              Add another date
            </Button>
          </div>
          {dates.length > 0 && (
            <ul className="flex flex-wrap gap-2" aria-label="Dates to add">
              {dates.map((d) => (
                <li key={d} className="flex items-center gap-1 rounded-full bg-card px-2.5 py-0.5 text-xs font-semibold">
                  {formatDay(d)}
                  <button type="button" aria-label={`Remove ${formatDay(d)}`} onClick={() => setDates(dates.filter((x) => x !== d))}>
                    <X className="h-3 w-3" />
                  </button>
                </li>
              ))}
            </ul>
          )}
          <div className="grid gap-3 sm:grid-cols-4">
            <FormField id={`${idPrefix}-start`} label="Start">
              <Input id={`${idPrefix}-start`} type="time" value={start} onChange={(e) => setStart(e.target.value)} />
            </FormField>
            <FormField id={`${idPrefix}-end`} label="End">
              <Input id={`${idPrefix}-end`} type="time" value={end} onChange={(e) => setEnd(e.target.value)} />
            </FormField>
            <FormField id={`${idPrefix}-status`} label="Status">
              <StatusSelect id={`${idPrefix}-status`} value={status} onChange={setStatus} />
            </FormField>
            <FormField id={`${idPrefix}-notes`} label="Notes (optional)">
              <Input id={`${idPrefix}-notes`} value={notes} onChange={(e) => setNotes(e.target.value)} />
            </FormField>
          </div>
          <p className="text-[11px] text-muted-foreground">Several dates are saved together; if one clashes with an existing slot, none are saved.</p>
          <Button type="submit" size="sm" disabled={createMutation.isPending}>
            {createMutation.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
            Save date slots
          </Button>
        </form>
      )}

      {listQuery.isLoading ? (
        <StatePanel kind="loading" compact title="Loading date slots…" />
      ) : listQuery.isError ? (
        <ErrorState compact error={listQuery.error} onRetry={() => void listQuery.refetch()} />
      ) : visible.length === 0 ? (
        <StatePanel kind="empty" compact title="No upcoming date slots" />
      ) : (
        <ul className="divide-y divide-border">
          {visible.map((slot) => (
            <li key={slot.id} className="flex flex-wrap items-center justify-between gap-2 py-2.5">
              <span className="text-sm">
                <strong>{formatDay(slot.available_date, { weekday: "short", day: "numeric", month: "short", year: "numeric" })}</strong>{" "}
                <span className="text-muted-foreground">
                  {clock(slot.start_time)}–{clock(slot.end_time)}
                </span>{" "}
                <StatusPill status={slot.status} />
                {slot.notes && <span className="ml-2 text-xs text-muted-foreground">{slot.notes}</span>}
              </span>
              <span className="flex items-center">
                <Button size="icon" variant="ghost" aria-label={`Edit slot on ${formatDay(slot.available_date)}`} onClick={() => setEditing(slot)}>
                  <Pencil className="h-4 w-4" />
                </Button>
                <DeleteButton
                  label={`Remove slot on ${formatDay(slot.available_date)}`}
                  disabled={deleteMutation.isPending}
                  onClick={() => deleteMutation.mutate(slot.id)}
                />
              </span>
            </li>
          ))}
        </ul>
      )}
      {pastCount > 0 && (
        <Button size="sm" variant="ghost" className="mt-2" onClick={() => setShowPast(!showPast)}>
          {showPast ? "Hide past slots" : `Show ${pastCount} past slots`}
        </Button>
      )}

      {editing && <EditSlotDialog slot={editing} notify={notify} onClose={() => setEditing(null)} />}
    </Section>
  );
}

function EditSlotDialog({ slot, notify, onClose }: { slot: CleanerAvailability; notify: Notify; onClose: () => void }) {
  const idPrefix = useId();
  const [date, setDate] = useState(slot.available_date);
  const [start, setStart] = useState(clock(slot.start_time));
  const [end, setEnd] = useState(clock(slot.end_time));
  const [status, setStatus] = useState<AvailabilitySlotStatus>((slot.status as AvailabilitySlotStatus) || "available");
  const [notes, setNotes] = useState(slot.notes);
  const [error, setError] = useState<string | null>(null);
  const queryClient = useQueryClient();

  const mutation = useMutation({
    mutationFn: () => availabilityApi.update(slot.id, { available_date: date, start_time: start, end_time: end, status, notes: notes.trim() }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["availability"] });
      notify({ tone: "success", text: "Date slot updated." });
      onClose();
    },
    onError: (err) => setError(errorMessage(err, "Could not update the slot.")),
  });

  const submit = () => {
    if (!date) return setError("Choose a date.");
    if (end <= start) return setError("The end time must be after the start time.");
    setError(null);
    mutation.mutate();
  };

  return (
    <Dialog
      kicker="Edit date slot"
      title={formatDay(slot.available_date, { weekday: "long", day: "numeric", month: "long" })}
      onClose={onClose}
      size="md"
      footer={
        <>
          <Button variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button onClick={submit} disabled={mutation.isPending}>
            {mutation.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
            Save
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        {error && <FormError>{error}</FormError>}
        <FormField id={`${idPrefix}-date`} label="Date">
          <Input id={`${idPrefix}-date`} type="date" value={date} onChange={(e) => setDate(e.target.value)} />
        </FormField>
        <div className="grid gap-4 sm:grid-cols-3">
          <FormField id={`${idPrefix}-start`} label="Start">
            <Input id={`${idPrefix}-start`} type="time" value={start} onChange={(e) => setStart(e.target.value)} />
          </FormField>
          <FormField id={`${idPrefix}-end`} label="End">
            <Input id={`${idPrefix}-end`} type="time" value={end} onChange={(e) => setEnd(e.target.value)} />
          </FormField>
          <FormField id={`${idPrefix}-status`} label="Status">
            <StatusSelect id={`${idPrefix}-status`} value={status} onChange={setStatus} />
          </FormField>
        </div>
        <FormField id={`${idPrefix}-notes`} label="Notes">
          <Input id={`${idPrefix}-notes`} value={notes} onChange={(e) => setNotes(e.target.value)} />
        </FormField>
      </div>
    </Dialog>
  );
}

// ---------------------------------------------------------------------------
// Overrides

function OverridesSection({ notify }: { notify: Notify }) {
  const idPrefix = useId();
  const [adding, setAdding] = useState(false);
  const [date, setDate] = useState("");
  const [start, setStart] = useState("09:00");
  const [end, setEnd] = useState("17:00");
  const [status, setStatus] = useState<AvailabilitySlotStatus>("unavailable");
  const [reason, setReason] = useState("");
  const [error, setError] = useState<string | null>(null);

  const listQuery = useQuery({ queryKey: ["availability", "overrides"], queryFn: availabilityApi.listOverrides });

  const reset = () => {
    setAdding(false);
    setDate("");
    setReason("");
    setError(null);
  };

  const createMutation = useAvailabilityMutation(
    () => availabilityApi.createOverride({ available_date: date, start_time: start, end_time: end, status, reason: reason.trim() }),
    "Override added.",
    notify,
    reset,
  );
  const deleteMutation = useAvailabilityMutation((id: number) => availabilityApi.deleteOverride(id), "Override removed.", notify);

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!date) return setError("Choose a date.");
    if (end <= start) return setError("The end time must be after the start time.");
    setError(null);
    createMutation.mutate(undefined);
  };

  const overrides = listQuery.data ?? [];

  return (
    <Section
      title="Overrides"
      description="Change your weekly hours on a single date, for example a shorter day or extra hours."
      action={
        <Button size="sm" variant={adding ? "secondary" : "default"} onClick={() => (adding ? reset() : setAdding(true))}>
          {adding ? <X className="h-4 w-4" /> : <Plus className="h-4 w-4" />}
          {adding ? "Cancel" : "Add override"}
        </Button>
      }
    >
      {adding && (
        <form onSubmit={submit} className="mb-4 space-y-3 rounded-lg border border-primary/20 bg-primary/5 p-4">
          {error && <FormError>{error}</FormError>}
          <div className="grid gap-3 sm:grid-cols-5">
            <FormField id={`${idPrefix}-date`} label="Date">
              <Input id={`${idPrefix}-date`} type="date" min={todayISODate()} value={date} onChange={(e) => setDate(e.target.value)} />
            </FormField>
            <FormField id={`${idPrefix}-start`} label="Start">
              <Input id={`${idPrefix}-start`} type="time" value={start} onChange={(e) => setStart(e.target.value)} />
            </FormField>
            <FormField id={`${idPrefix}-end`} label="End">
              <Input id={`${idPrefix}-end`} type="time" value={end} onChange={(e) => setEnd(e.target.value)} />
            </FormField>
            <FormField id={`${idPrefix}-status`} label="Status">
              <StatusSelect id={`${idPrefix}-status`} value={status} onChange={setStatus} />
            </FormField>
            <FormField id={`${idPrefix}-reason`} label="Reason (optional)">
              <Input id={`${idPrefix}-reason`} value={reason} onChange={(e) => setReason(e.target.value)} />
            </FormField>
          </div>
          <Button type="submit" size="sm" disabled={createMutation.isPending}>
            {createMutation.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
            Save override
          </Button>
        </form>
      )}

      {listQuery.isLoading ? (
        <StatePanel kind="loading" compact title="Loading overrides…" />
      ) : listQuery.isError ? (
        <ErrorState compact error={listQuery.error} onRetry={() => void listQuery.refetch()} />
      ) : overrides.length === 0 ? (
        <StatePanel kind="empty" compact title="No upcoming overrides" />
      ) : (
        <ul className="divide-y divide-border">
          {overrides.map((o) => (
            <li key={o.id} className="flex flex-wrap items-center justify-between gap-2 py-2.5">
              <span className="text-sm">
                <strong>{formatDay(o.availability_date)}</strong>{" "}
                <span className="text-muted-foreground">
                  {clock(o.start_time)}–{clock(o.end_time)}
                </span>{" "}
                <StatusPill status={o.status} />
                {o.reason && <span className="ml-2 text-xs text-muted-foreground">{o.reason}</span>}
              </span>
              <DeleteButton label={`Remove override on ${formatDay(o.availability_date)}`} disabled={deleteMutation.isPending} onClick={() => deleteMutation.mutate(o.id)} />
            </li>
          ))}
        </ul>
      )}
    </Section>
  );
}

// ---------------------------------------------------------------------------
// Time off (blocks)

function BlocksSection({ notify }: { notify: Notify }) {
  const idPrefix = useId();
  const [adding, setAdding] = useState(false);
  const [startAt, setStartAt] = useState("");
  const [endAt, setEndAt] = useState("");
  const [reason, setReason] = useState("");
  const [error, setError] = useState<string | null>(null);

  const listQuery = useQuery({ queryKey: ["availability", "blocks"], queryFn: availabilityApi.listBlocks });

  const reset = () => {
    setAdding(false);
    setStartAt("");
    setEndAt("");
    setReason("");
    setError(null);
  };

  const createMutation = useAvailabilityMutation(
    () => availabilityApi.createBlock({ start_at: new Date(startAt).toISOString(), end_at: new Date(endAt).toISOString(), reason: reason.trim() }),
    "Time off added.",
    notify,
    reset,
  );
  const deleteMutation = useAvailabilityMutation((id: number) => availabilityApi.deleteBlock(id), "Time off removed.", notify);

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!startAt || !endAt) return setError("Choose when your time off starts and ends.");
    if (new Date(endAt) <= new Date(startAt)) return setError("The end must be after the start.");
    if (!reason.trim()) return setError("Add a reason. Only you can see it.");
    setError(null);
    createMutation.mutate(undefined);
  };

  const [now] = useState(() => Date.now());
  const blocks = (listQuery.data ?? []).filter((b) => new Date(b.end_at).getTime() >= now).sort((a, b) => a.start_at.localeCompare(b.start_at));

  return (
    <Section
      title="Time off"
      description="Block out holidays or appointments. Clients can't book you during these times."
      action={
        <Button size="sm" variant={adding ? "secondary" : "default"} onClick={() => (adding ? reset() : setAdding(true))}>
          {adding ? <X className="h-4 w-4" /> : <Plus className="h-4 w-4" />}
          {adding ? "Cancel" : "Add time off"}
        </Button>
      }
    >
      {adding && (
        <form onSubmit={submit} className="mb-4 space-y-3 rounded-lg border border-primary/20 bg-primary/5 p-4">
          {error && <FormError>{error}</FormError>}
          <div className="grid gap-3 sm:grid-cols-3">
            <FormField id={`${idPrefix}-start`} label="From">
              <Input id={`${idPrefix}-start`} type="datetime-local" value={startAt} onChange={(e) => setStartAt(e.target.value)} />
            </FormField>
            <FormField id={`${idPrefix}-end`} label="Until">
              <Input id={`${idPrefix}-end`} type="datetime-local" value={endAt} onChange={(e) => setEndAt(e.target.value)} />
            </FormField>
            <FormField id={`${idPrefix}-reason`} label="Reason (private)">
              <Input id={`${idPrefix}-reason`} value={reason} onChange={(e) => setReason(e.target.value)} />
            </FormField>
          </div>
          <Button type="submit" size="sm" disabled={createMutation.isPending}>
            {createMutation.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
            Save time off
          </Button>
        </form>
      )}

      {listQuery.isLoading ? (
        <StatePanel kind="loading" compact title="Loading time off…" />
      ) : listQuery.isError ? (
        <ErrorState compact error={listQuery.error} onRetry={() => void listQuery.refetch()} />
      ) : blocks.length === 0 ? (
        <StatePanel kind="empty" compact title="No upcoming time off" />
      ) : (
        <ul className="divide-y divide-border">
          {blocks.map((b) => (
            <li key={b.id} className="flex flex-wrap items-center justify-between gap-2 py-2.5">
              <span className="text-sm">
                <strong>{formatDateTime(b.start_at)}</strong> → <strong>{formatDateTime(b.end_at)}</strong>
                <span className="ml-2 text-xs text-muted-foreground">{b.reason}</span>
              </span>
              <DeleteButton label={`Remove time off starting ${formatDateTime(b.start_at)}`} disabled={deleteMutation.isPending} onClick={() => deleteMutation.mutate(b.id)} />
            </li>
          ))}
        </ul>
      )}
    </Section>
  );
}

// ---------------------------------------------------------------------------
// Booking rules

const settingsFields: { key: Exclude<keyof AvailabilitySettingsRequest, "timezone">; label: string; hint: string; min: number }[] = [
  { key: "min_notice_minutes", label: "Minimum notice (minutes)", hint: "How far ahead clients must book.", min: 0 },
  { key: "min_booking_minutes", label: "Shortest booking (minutes)", hint: "", min: 1 },
  { key: "max_booking_minutes", label: "Longest booking (minutes)", hint: "", min: 1 },
  { key: "buffer_minutes", label: "Gap between bookings (minutes)", hint: "Travel and rest time.", min: 0 },
  { key: "booking_horizon_days", label: "Bookable up to (days ahead)", hint: "", min: 1 },
];

function SettingsSection({ notify }: { notify: Notify }) {
  const settingsQuery = useQuery({ queryKey: ["availability", "settings"], queryFn: availabilityApi.getSettings });

  return (
    <Section title="Booking rules" description="Applied to every booking request, on top of your availability.">
      {settingsQuery.isLoading ? (
        <StatePanel kind="loading" compact title="Loading booking rules…" />
      ) : settingsQuery.isError ? (
        <ErrorState compact error={settingsQuery.error} onRetry={() => void settingsQuery.refetch()} />
      ) : (
        <SettingsForm
          key={settingsQuery.data!.updated_at}
          initial={{
            min_notice_minutes: settingsQuery.data!.min_notice_minutes,
            min_booking_minutes: settingsQuery.data!.min_booking_minutes,
            max_booking_minutes: settingsQuery.data!.max_booking_minutes,
            buffer_minutes: settingsQuery.data!.buffer_minutes,
            booking_horizon_days: settingsQuery.data!.booking_horizon_days,
            timezone: settingsQuery.data!.timezone,
          }}
          notify={notify}
        />
      )}
    </Section>
  );
}

function SettingsForm({ initial, notify }: { initial: AvailabilitySettingsRequest; notify: Notify }) {
  const idPrefix = useId();
  const [values, setValues] = useState(initial);
  const [error, setError] = useState<string | null>(null);
  const mutation = useAvailabilityMutation(() => availabilityApi.updateSettings(values), "Booking rules saved.", notify);

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (values.min_notice_minutes < 0 || values.buffer_minutes < 0) return setError("Notice and gap can't be negative.");
    if (values.min_booking_minutes <= 0 || values.max_booking_minutes <= 0 || values.booking_horizon_days <= 0) {
      return setError("Booking lengths and the booking window must be more than zero.");
    }
    if (values.max_booking_minutes < values.min_booking_minutes) return setError("The longest booking can't be shorter than the shortest.");
    if (!values.timezone.trim()) return setError("Enter a timezone.");
    setError(null);
    mutation.mutate(undefined);
  };

  return (
    <form onSubmit={submit} className="space-y-4">
      {error && <FormError>{error}</FormError>}
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        {settingsFields.map((field) => (
          <FormField key={field.key} id={`${idPrefix}-${field.key}`} label={field.label} hint={field.hint || undefined}>
            <NumberInput
              id={`${idPrefix}-${field.key}`}
              min={field.min}
              step={1}
              value={values[field.key]}
              onValueChange={(value) => setValues({ ...values, [field.key]: value })}
            />
          </FormField>
        ))}
        <FormField id={`${idPrefix}-tz`} label="Timezone" hint="IANA name, for example Europe/London.">
          <Input id={`${idPrefix}-tz`} value={values.timezone} onChange={(e) => setValues({ ...values, timezone: e.target.value })} />
        </FormField>
      </div>
      <Button type="submit" size="sm" disabled={mutation.isPending}>
        {mutation.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
        Save booking rules
      </Button>
    </form>
  );
}

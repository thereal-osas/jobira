import { useId, useState, type ReactNode } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { AlertTriangle, CalendarDays, Camera, Clock, Loader2, MapPin, Star, User } from "lucide-react";
import { Dialog, FormError, FormField } from "./dialog";
import { ErrorState, StatePanel } from "./state-panel";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import {
  availabilityApi,
  bookingTimelineApi,
  bookingsApi,
  repeatBookingsApi,
  workHistoryApi,
  type Booking,
  type CalendarSlot,
} from "@/lib/api";
import { errorMessage, isApiErrorStatus } from "@/lib/api-errors";
import {
  bookingTitle,
  clock,
  formatDateTime,
  formatDay,
  formatSchedule,
  hasNoShow,
  localToRFC3339,
  todayISODate,
  useInvalidateBookings,
  type BookingItem,
} from "@/lib/bookings";
import { cn } from "@/lib/utils";
import { useCleanerName } from "@/lib/cleaner-names";

// ---------------------------------------------------------------------------
// Status badges

const bookingStatusMeta: Record<string, { label: string; tone: string }> = {
  pending: { label: "Awaiting confirmation", tone: "bg-secondary text-muted-foreground" },
  confirmed: { label: "Confirmed", tone: "bg-accent/10 text-accent" },
  in_progress: { label: "In progress", tone: "bg-warning/15 text-warning" },
  completed: { label: "Completed", tone: "bg-soft-green text-brand-leaf" },
  closed: { label: "Closed", tone: "bg-soft-green text-brand-leaf" },
  cancelled: { label: "Cancelled", tone: "bg-destructive/10 text-destructive" },
};

export function BookingStatusBadge({ status }: { status: string }) {
  const meta = bookingStatusMeta[status] ?? { label: status.replaceAll("_", " "), tone: "bg-secondary text-muted-foreground" };
  return <span className={cn("rounded px-2 py-0.5 text-xs font-semibold capitalize", meta.tone)}>{meta.label}</span>;
}

const noShowMeta: Record<string, { label: string; tone: string }> = {
  reported: { label: "No-show reported", tone: "bg-warning/15 text-warning" },
  disputed: { label: "No-show disputed", tone: "bg-warning/15 text-warning" },
  confirmed: { label: "No-show confirmed", tone: "bg-destructive/10 text-destructive" },
  rejected: { label: "No-show report rejected", tone: "bg-secondary text-muted-foreground" },
};

export function NoShowBadge({ booking }: { booking: Booking }) {
  if (!hasNoShow(booking)) return null;
  const meta = noShowMeta[booking.no_show_status] ?? { label: `No-show ${booking.no_show_status}`, tone: "bg-secondary text-muted-foreground" };
  return (
    <span className={cn("inline-flex items-center gap-1 rounded px-2 py-0.5 text-xs font-semibold", meta.tone)}>
      <AlertTriangle className="h-3 w-3" aria-hidden="true" />
      {meta.label}
    </span>
  );
}

// Penalties are not shown until the no-show policy is agreed (decision #10).
export function NoShowSummary({ booking }: { booking: Booking }) {
  if (!hasNoShow(booking)) return null;

  return (
    <div className="mt-3 space-y-1.5 rounded-md border border-warning/30 bg-warning/5 p-3 text-xs">
      <p>
        <strong>Reported:</strong> {booking.no_show_reason}
        {booking.no_show_reported_at && <span className="text-muted-foreground"> · {formatDateTime(booking.no_show_reported_at)}</span>}
      </p>
      {booking.no_show_response && (
        <p>
          <strong>Cleaner's response:</strong> {booking.no_show_response}
        </p>
      )}
      {(booking.no_show_status === "confirmed" || booking.no_show_status === "rejected") && (
        <p>
          <strong>Review outcome:</strong> {booking.no_show_status === "confirmed" ? "Upheld" : "Not upheld"}
          {booking.no_show_review_note && <> · {booking.no_show_review_note}</>}
        </p>
      )}
      {(booking.no_show_status === "reported" || booking.no_show_status === "disputed") && (
        <p className="text-muted-foreground">Awaiting review by the Jobira team.</p>
      )}
    </div>
  );
}

// ---------------------------------------------------------------------------
// Booking card

export function BookingCard({
  item,
  counterpart,
  actions,
  children,
}: {
  item: BookingItem;
  counterpart: "client" | "cleaner";
  actions?: ReactNode;
  children?: ReactNode;
}) {
  const { booking, history } = item;
  const cleanerName = useCleanerName(counterpart === "cleaner" ? booking.cleaner_id : 0, history?.cleaner_name);
  const otherName = counterpart === "cleaner" ? cleanerName : history?.client_name || `Client #${booking.client_id}`;

  return (
    <article className="dashboard-card p-5">
      <div className="flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <BookingStatusBadge status={booking.status} />
            <NoShowBadge booking={booking} />
            <span className="text-xs text-muted-foreground">Booking #{booking.id}</span>
          </div>
          <h2 className="mt-1.5 font-display text-base font-semibold">{bookingTitle(item)}</h2>
          <p className="mt-1 flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-muted-foreground">
            <span className="flex items-center gap-1">
              <Clock className="h-3 w-3" aria-hidden="true" />
              {formatSchedule(booking.scheduled_at, booking.scheduled_end_at)}
            </span>
            {history?.location && (
              <span className="flex items-center gap-1">
                <MapPin className="h-3 w-3" aria-hidden="true" />
                {history.location}
              </span>
            )}
            <span className="flex items-center gap-1 font-medium text-foreground">
              <User className="h-3 w-3" aria-hidden="true" />
              {otherName}
            </span>
            {history && history.budget > 0 && <span>Job budget £{history.budget}</span>}
          </p>
          {booking.status === "cancelled" && booking.cancellation_reason && (
            <p className="mt-2 text-xs text-muted-foreground">
              <strong>Cancellation reason:</strong> {booking.cancellation_reason}
            </p>
          )}
          {booking.status === "closed" && booking.client_rating != null && (
            <p className="mt-2 flex items-center gap-1 text-xs text-muted-foreground">
              <Star className="h-3 w-3 fill-current text-brand-leaf" aria-hidden="true" />
              Rated {booking.client_rating}/5{booking.closure_comment && <> · “{booking.closure_comment}”</>}
            </p>
          )}
          <NoShowSummary booking={booking} />
          {children}
        </div>
        {actions && <div className="flex shrink-0 flex-wrap items-center gap-2 lg:max-w-sm lg:justify-end">{actions}</div>}
      </div>
    </article>
  );
}

// ---------------------------------------------------------------------------
// Scheduling fields shared by create and book-again

function useNextAvailable(cleanerId: number) {
  return useQuery({
    queryKey: ["availability", "next", cleanerId],
    queryFn: () => availabilityApi.getNextAvailable(cleanerId),
    retry: (count, err) => !isApiErrorStatus(err, 404) && count < 2,
  });
}

function NextAvailableHint({ cleanerId, onUse }: { cleanerId: number; onUse: (slot: CalendarSlot) => void }) {
  const nextQuery = useNextAvailable(cleanerId);

  if (nextQuery.isLoading) {
    return <p className="text-xs text-muted-foreground">Checking the cleaner's availability…</p>;
  }

  if (nextQuery.isError) {
    return (
      <p className="text-xs text-muted-foreground">
        {isApiErrorStatus(nextQuery.error, 404)
          ? "This cleaner hasn't published availability for the next 30 days. You can still request a time."
          : "Couldn't load the cleaner's availability."}
      </p>
    );
  }

  const slot = nextQuery.data;
  if (!slot) return null;

  return (
    <p className="flex flex-wrap items-center gap-2 rounded-md bg-soft-green/60 p-2.5 text-xs">
      <CalendarDays className="h-3.5 w-3.5 text-brand-leaf" aria-hidden="true" />
      Next available:{" "}
      <strong>
        {formatDay(slot.date)}, {clock(slot.start_time)}–{clock(slot.end_time)}
      </strong>
      <Button type="button" size="sm" variant="outline" className="h-7" onClick={() => onUse(slot)}>
        Use this slot
      </Button>
    </p>
  );
}

function useScheduleFields() {
  const [date, setDate] = useState("");
  const [start, setStart] = useState("09:00");
  const [end, setEnd] = useState("12:00");

  const validate = (): string | null => {
    if (!date || !start || !end) return "Choose a date, start time and end time.";
    if (end <= start) return "The end time must be after the start time.";
    if (new Date(`${date}T${start}:00`).getTime() <= Date.now()) return "Choose a start time in the future.";
    return null;
  };

  const applySlot = (slot: CalendarSlot) => {
    setDate(slot.date);
    setStart(clock(slot.start_time));
    setEnd(clock(slot.end_time));
  };

  return {
    date,
    start,
    end,
    setDate,
    setStart,
    setEnd,
    validate,
    applySlot,
    scheduledAt: () => localToRFC3339(date, start),
    scheduledEndAt: () => localToRFC3339(date, end),
  };
}

function ScheduleInputs({ fields, idPrefix }: { fields: ReturnType<typeof useScheduleFields>; idPrefix: string }) {
  return (
    <div className="grid gap-4 sm:grid-cols-3">
      <FormField id={`${idPrefix}-date`} label="Date">
        <Input id={`${idPrefix}-date`} type="date" min={todayISODate()} value={fields.date} onChange={(e) => fields.setDate(e.target.value)} />
      </FormField>
      <FormField id={`${idPrefix}-start`} label="Start">
        <Input id={`${idPrefix}-start`} type="time" value={fields.start} onChange={(e) => fields.setStart(e.target.value)} />
      </FormField>
      <FormField id={`${idPrefix}-end`} label="End">
        <Input id={`${idPrefix}-end`} type="time" value={fields.end} onChange={(e) => fields.setEnd(e.target.value)} />
      </FormField>
    </div>
  );
}

// ---------------------------------------------------------------------------
// Create

export function CreateBookingDialog({
  jobId,
  jobTitle,
  cleanerId,
  cleanerName,
  applicationId,
  onClose,
  onCreated,
}: {
  jobId: number;
  jobTitle: string;
  cleanerId: number;
  cleanerName: string;
  applicationId?: number;
  onClose: () => void;
  onCreated: (booking: Booking) => void;
}) {
  const idPrefix = useId();
  const fields = useScheduleFields();
  const [error, setError] = useState<string | null>(null);
  const invalidate = useInvalidateBookings();

  const createMutation = useMutation({
    mutationFn: () =>
      bookingsApi.create({
        job_id: jobId,
        cleaner_id: cleanerId,
        application_id: applicationId,
        scheduled_at: fields.scheduledAt(),
        scheduled_end_at: fields.scheduledEndAt(),
      }),
    onSuccess: (booking) => {
      invalidate();
      onCreated(booking);
    },
    onError: (err) => setError(errorMessage(err, "Could not create the booking.")),
  });

  const submit = () => {
    const problem = fields.validate();
    setError(problem);
    if (!problem) createMutation.mutate();
  };

  return (
    <Dialog
      kicker="Book a cleaner"
      title={`${cleanerName} · ${jobTitle}`}
      onClose={onClose}
      size="md"
      footer={
        <>
          <Button variant="outline" onClick={onClose}>
            Back
          </Button>
          <Button onClick={submit} disabled={createMutation.isPending}>
            {createMutation.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
            Send booking request
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <p className="text-xs leading-5 text-muted-foreground">
          The cleaner confirms the booking before it goes ahead. The time must fit their published availability and booking rules.
          Payment for the work is agreed directly with the cleaner, not through Jobira.
        </p>
        {error && <FormError>{error}</FormError>}
        <NextAvailableHint cleanerId={cleanerId} onUse={fields.applySlot} />
        <ScheduleInputs fields={fields} idPrefix={idPrefix} />
      </div>
    </Dialog>
  );
}

// ---------------------------------------------------------------------------
// Reason dialogs (cancel, report no-show, respond to no-show)

function ReasonDialog({
  kicker,
  title,
  label,
  description,
  submitLabel,
  destructive,
  onClose,
  onSubmit,
  pending,
  error,
}: {
  kicker: string;
  title: string;
  label: string;
  description?: string;
  submitLabel: string;
  destructive?: boolean;
  onClose: () => void;
  onSubmit: (text: string) => void;
  pending: boolean;
  error: string | null;
}) {
  const id = useId();
  const [text, setText] = useState("");
  const [localError, setLocalError] = useState<string | null>(null);

  const submit = () => {
    if (!text.trim()) {
      setLocalError(`${label} is required.`);
      return;
    }
    setLocalError(null);
    onSubmit(text.trim());
  };

  return (
    <Dialog
      kicker={kicker}
      title={title}
      onClose={onClose}
      size="md"
      footer={
        <>
          <Button variant="outline" onClick={onClose}>
            Back
          </Button>
          <Button variant={destructive ? "destructive" : "default"} onClick={submit} disabled={pending}>
            {pending && <Loader2 className="h-4 w-4 animate-spin" />}
            {submitLabel}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        {description && <p className="text-xs leading-5 text-muted-foreground">{description}</p>}
        {(localError || error) && <FormError>{localError ?? error}</FormError>}
        <FormField id={id} label={label}>
          <Textarea id={id} className="min-h-[100px]" value={text} onChange={(e) => setText(e.target.value)} />
        </FormField>
      </div>
    </Dialog>
  );
}

function useBookingAction<T>(fn: (text: string) => Promise<T>, onDone: (result: T) => void) {
  const [error, setError] = useState<string | null>(null);
  const invalidate = useInvalidateBookings();
  const mutation = useMutation({
    mutationFn: fn,
    onMutate: () => setError(null),
    onSuccess: (result) => {
      invalidate();
      onDone(result);
    },
    onError: (err) => setError(errorMessage(err)),
  });
  return { mutation, error };
}

export function CancelBookingDialog({ booking, title, onClose, onDone }: { booking: Booking; title: string; onClose: () => void; onDone: (b: Booking) => void }) {
  const { mutation, error } = useBookingAction((reason) => bookingsApi.cancel(booking.id, reason), onDone);
  return (
    <ReasonDialog
      kicker={booking.status === "pending" ? "Decline or cancel booking" : "Cancel booking"}
      title={title}
      label="Reason"
      description="The other person is notified and sees this reason."
      submitLabel="Cancel booking"
      destructive
      onClose={onClose}
      onSubmit={(reason) => mutation.mutate(reason)}
      pending={mutation.isPending}
      error={error}
    />
  );
}

export function ReportNoShowDialog({ booking, title, onClose, onDone }: { booking: Booking; title: string; onClose: () => void; onDone: (b: Booking) => void }) {
  const { mutation, error } = useBookingAction((reason) => bookingsApi.reportNoShow(booking.id, reason), onDone);
  return (
    <ReasonDialog
      kicker="Report a no-show"
      title={title}
      label="What happened"
      description="The cleaner can respond before the Jobira team reviews the report. You can only report once per booking."
      submitLabel="Submit report"
      onClose={onClose}
      onSubmit={(reason) => mutation.mutate(reason)}
      pending={mutation.isPending}
      error={error}
    />
  );
}

export function RespondNoShowDialog({ booking, title, onClose, onDone }: { booking: Booking; title: string; onClose: () => void; onDone: (b: Booking) => void }) {
  const { mutation, error } = useBookingAction((response) => bookingsApi.respondToNoShow(booking.id, response), onDone);
  return (
    <ReasonDialog
      kicker="Respond to a no-show report"
      title={title}
      label="Your response"
      description={`The client reported: “${booking.no_show_reason}”. You can respond once; the Jobira team then reviews both sides.`}
      submitLabel="Send response"
      onClose={onClose}
      onSubmit={(response) => mutation.mutate(response)}
      pending={mutation.isPending}
      error={error}
    />
  );
}

// ---------------------------------------------------------------------------
// Close-out

export function CloseBookingDialog({
  booking,
  title,
  cleanerName,
  onClose,
  onDone,
}: {
  booking: Booking;
  title: string;
  cleanerName: string;
  onClose: () => void;
  onDone: (b: Booking) => void;
}) {
  const idPrefix = useId();
  const [confirmed, setConfirmed] = useState(true);
  const [rating, setRating] = useState(0);
  const [hireAgain, setHireAgain] = useState(true);
  const [comment, setComment] = useState("");
  const [addFavourite, setAddFavourite] = useState(false);
  const [setPreferred, setSetPreferred] = useState(false);
  const [localError, setLocalError] = useState<string | null>(null);
  const { mutation, error } = useBookingAction(
    () =>
      bookingsApi.close(booking.id, {
        client_confirmed_completion: confirmed,
        client_rating: rating,
        client_would_hire_again: hireAgain,
        closure_comment: comment.trim(),
        add_to_favourites: addFavourite,
        set_as_preferred: setPreferred,
      }),
    onDone,
  );

  const submit = () => {
    if (rating < 1) return setLocalError("Choose a rating from 1 to 5.");
    if (!comment.trim()) return setLocalError("Add a short comment about the work.");
    setLocalError(null);
    mutation.mutate("");
  };

  const checkbox = (id: string, checked: boolean, onChange: (v: boolean) => void, label: string) => (
    <label htmlFor={id} className="flex items-center gap-2 text-sm">
      <input id={id} type="checkbox" className="h-4 w-4 accent-primary" checked={checked} onChange={(e) => onChange(e.target.checked)} />
      {label}
    </label>
  );

  return (
    <Dialog
      kicker="Close out booking"
      title={title}
      onClose={onClose}
      size="md"
      footer={
        <>
          <Button variant="outline" onClick={onClose}>
            Back
          </Button>
          <Button onClick={submit} disabled={mutation.isPending}>
            {mutation.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
            Close booking
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        {(localError || error) && <FormError>{localError ?? error}</FormError>}
        {checkbox(`${idPrefix}-confirmed`, confirmed, setConfirmed, `${cleanerName} completed the work`)}

        <fieldset>
          <legend className="text-xs font-semibold text-muted-foreground">Rating</legend>
          <div className="mt-1.5 flex gap-1" role="radiogroup" aria-label="Rating out of 5">
            {[1, 2, 3, 4, 5].map((value) => (
              <button
                key={value}
                type="button"
                role="radio"
                aria-checked={rating === value}
                aria-label={`${value} out of 5`}
                onClick={() => setRating(value)}
                className="rounded p-1 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                <Star className={cn("h-6 w-6", value <= rating ? "fill-current text-brand-leaf" : "text-muted-foreground")} aria-hidden="true" />
              </button>
            ))}
          </div>
        </fieldset>

        <FormField id={`${idPrefix}-comment`} label="Comment">
          <Textarea id={`${idPrefix}-comment`} className="min-h-[90px]" value={comment} onChange={(e) => setComment(e.target.value)} />
        </FormField>

        <div className="space-y-2">
          {checkbox(`${idPrefix}-hire`, hireAgain, setHireAgain, "I would hire this cleaner again")}
          {checkbox(`${idPrefix}-fav`, addFavourite, setAddFavourite, "Add to my favourites")}
          {checkbox(`${idPrefix}-pref`, setPreferred, setSetPreferred, "Set as a preferred cleaner")}
        </div>
      </div>
    </Dialog>
  );
}

// ---------------------------------------------------------------------------
// Book again

export function BookAgainDialog({
  booking,
  title,
  cleanerName,
  onClose,
  onDone,
}: {
  booking: Booking;
  title: string;
  cleanerName: string;
  onClose: () => void;
  onDone: () => void;
}) {
  const idPrefix = useId();
  const fields = useScheduleFields();
  const [message, setMessage] = useState("");
  const [error, setError] = useState<string | null>(null);
  const invalidate = useInvalidateBookings();

  const mutation = useMutation({
    mutationFn: () =>
      repeatBookingsApi.bookAgain(booking.id, {
        scheduled_at: fields.scheduledAt(),
        scheduled_end_at: fields.scheduledEndAt(),
        message: message.trim(),
      }),
    onSuccess: () => {
      invalidate();
      onDone();
    },
    onError: (err) =>
      setError(
        isApiErrorStatus(err, 409)
          ? `${cleanerName} isn't available at that time. Pick a time inside one of their published date slots.`
          : errorMessage(err, "Could not book again."),
      ),
  });

  const submit = () => {
    const problem = fields.validate();
    setError(problem);
    if (!problem) mutation.mutate();
  };

  return (
    <Dialog
      kicker="Book again"
      title={`${cleanerName} · ${title}`}
      onClose={onClose}
      size="md"
      footer={
        <>
          <Button variant="outline" onClick={onClose}>
            Back
          </Button>
          <Button onClick={submit} disabled={mutation.isPending}>
            {mutation.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
            Book again
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <p className="text-xs leading-5 text-muted-foreground">
          Creates a new booking for the same job. It must fall inside one of {cleanerName}'s date-specific availability slots.
        </p>
        {error && <FormError>{error}</FormError>}
        <NextAvailableHint cleanerId={booking.cleaner_id} onUse={fields.applySlot} />
        <ScheduleInputs fields={fields} idPrefix={idPrefix} />
        <FormField id={`${idPrefix}-message`} label="Message (optional)">
          <Textarea id={`${idPrefix}-message`} value={message} onChange={(e) => setMessage(e.target.value)} />
        </FormField>
      </div>
    </Dialog>
  );
}

// ---------------------------------------------------------------------------
// Details: timeline and work history

export function BookingTimelineList({ bookingId }: { bookingId: number }) {
  const timelineQuery = useQuery({
    queryKey: ["booking-timeline", bookingId],
    queryFn: () => bookingTimelineApi.get(bookingId),
  });

  const history = timelineQuery.data?.history ?? [];

  return (
    <section>
      <h4 className="text-[11px] font-bold uppercase tracking-wider text-muted-foreground">Timeline</h4>
      {timelineQuery.isLoading ? (
        <Loader2 className="mt-2 h-4 w-4 animate-spin text-muted-foreground" aria-label="Loading timeline" />
      ) : timelineQuery.isError ? (
        <p className="mt-2 text-xs text-destructive">{errorMessage(timelineQuery.error, "Couldn't load the timeline.")}</p>
      ) : history.length === 0 ? (
        <p className="mt-2 text-xs text-muted-foreground">No events recorded yet.</p>
      ) : (
        <ol className="mt-2 space-y-2 border-l border-border pl-3">
          {history.map((event) => (
            <li key={event.id} className="text-xs">
              <span className="font-semibold capitalize">
                {event.from_status && event.from_status !== event.to_status
                  ? `${event.from_status.replaceAll("_", " ")} → ${event.to_status.replaceAll("_", " ")}`
                  : event.to_status.replaceAll("_", " ")}
              </span>
              <span className="text-muted-foreground"> · {formatDateTime(event.created_at)}</span>
              {event.note && <p className="text-muted-foreground">{event.note}</p>}
            </li>
          ))}
        </ol>
      )}
    </section>
  );
}

function WorkHistoryDetails({ bookingId }: { bookingId: number }) {
  const detailQuery = useQuery({
    queryKey: ["work-history", "booking", bookingId],
    queryFn: () => workHistoryApi.getForBooking(bookingId),
  });

  if (detailQuery.isLoading) return <StatePanel kind="loading" compact title="Loading work history…" />;
  if (detailQuery.isError) return <ErrorState compact error={detailQuery.error} onRetry={() => void detailQuery.refetch()} />;

  const detail = detailQuery.data!;
  const photos = [...(detail.before_photos ?? []), ...(detail.after_photos ?? [])];

  return (
    <section className="space-y-3">
      <h4 className="text-[11px] font-bold uppercase tracking-wider text-muted-foreground">Work history</h4>
      <dl className="grid grid-cols-2 gap-x-3 gap-y-1.5 text-xs">
        <dt className="text-muted-foreground">Client</dt>
        <dd className="text-right font-semibold">{detail.client_name}</dd>
        <dt className="text-muted-foreground">Cleaner</dt>
        <dd className="text-right font-semibold">{detail.cleaner_name}</dd>
        <dt className="text-muted-foreground">Job type</dt>
        <dd className="text-right font-semibold capitalize">{detail.job_type.replaceAll("_", " ")}</dd>
        {detail.completed_at && (
          <>
            <dt className="text-muted-foreground">Completed</dt>
            <dd className="text-right font-semibold">{formatDateTime(detail.completed_at)}</dd>
          </>
        )}
        <dt className="text-muted-foreground">Review</dt>
        <dd className="text-right font-semibold">{detail.review.rating != null ? `${detail.review.rating}/5` : "None yet"}</dd>
        <dt className="text-muted-foreground">Work proof</dt>
        <dd className="text-right font-semibold">
          {detail.work_proof.before_count} before · {detail.work_proof.after_count} after
          {detail.work_proof.is_verified_work && <span className="ml-1 text-brand-leaf">· Verified</span>}
        </dd>
        {detail.is_repeat_client && (
          <>
            <dt className="text-muted-foreground">Repeat client</dt>
            <dd className="text-right font-semibold">Yes</dd>
          </>
        )}
      </dl>
      {detail.review.comment && <p className="text-xs text-muted-foreground">“{detail.review.comment}”</p>}
      {photos.length > 0 && (
        <ul className="grid grid-cols-3 gap-2">
          {photos.map((photo) => (
            <li key={photo.id}>
              <a href={photo.photo_url} target="_blank" rel="noreferrer noopener" className="block overflow-hidden rounded-md border border-border">
                <img src={photo.photo_url} alt={photo.caption || `${photo.proof_type} photo`} className="aspect-square w-full object-cover" loading="lazy" />
              </a>
              <p className="mt-1 flex items-center gap-1 text-[10px] capitalize text-muted-foreground">
                <Camera className="h-3 w-3" aria-hidden="true" />
                {photo.proof_type}
              </p>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

export function BookingDetailsDialog({ booking, title, onClose }: { booking: Booking; title: string; onClose: () => void }) {
  return (
    <Dialog
      kicker={`Booking #${booking.id}`}
      title={title}
      onClose={onClose}
      footer={
        <Button variant="outline" onClick={onClose}>
          Close
        </Button>
      }
    >
      <div className="flex flex-wrap items-center gap-2">
        <BookingStatusBadge status={booking.status} />
        <NoShowBadge booking={booking} />
        <span className="text-xs text-muted-foreground">{formatSchedule(booking.scheduled_at, booking.scheduled_end_at)}</span>
      </div>
      <NoShowSummary booking={booking} />
      <div className="mt-5 grid gap-6 sm:grid-cols-2">
        <WorkHistoryDetails bookingId={booking.id} />
        <BookingTimelineList bookingId={booking.id} />
      </div>
    </Dialog>
  );
}

// ---------------------------------------------------------------------------
// Tabs

export function FilterTabs<T extends string>({
  tabs,
  value,
  onChange,
  label,
}: {
  tabs: readonly { value: T; label: string; count?: number }[];
  value: T;
  onChange: (value: T) => void;
  label: string;
}) {
  return (
    <div className="flex flex-wrap gap-2" role="tablist" aria-label={label}>
      {tabs.map((tab) => (
        <Button
          key={tab.value}
          size="sm"
          role="tab"
          aria-selected={value === tab.value}
          variant={value === tab.value ? "secondary" : "ghost"}
          onClick={() => onChange(tab.value)}
        >
          {tab.label}
          {tab.count != null && tab.count > 0 && <span className="rounded-full bg-primary/10 px-1.5 text-[10px] font-bold text-primary">{tab.count}</span>}
        </Button>
      ))}
    </div>
  );
}


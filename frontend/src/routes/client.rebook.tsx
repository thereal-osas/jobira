import { useId, useState } from "react";
import { createFileRoute, Link } from "@tanstack/react-router";
import { useMutation, useQuery } from "@tanstack/react-query";
import { Heart, Loader2, MapPin, RotateCcw, Send, ShieldCheck, Trash2 } from "lucide-react";
import { PortalTitle } from "@/components/jobira/portal-shell";
import { Dialog, FormError, FormField, Notice, type NoticeValue } from "@/components/jobira/dialog";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { BookAgainDialog, BookingStatusBadge } from "@/components/jobira/bookings";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { NumberInput } from "@/components/ui/number-input";
import { Textarea } from "@/components/ui/textarea";
import { preferredCleanersApi, repeatBookingsApi, type PreferredCleanerSummary } from "@/lib/api";
import { errorMessage } from "@/lib/api-errors";
import { bookingTitle, formatDateTime, formatSchedule, scheduledTime, useInvalidateBookings, useMyBookings, type BookingItem } from "@/lib/bookings";
import { useCleanerNames } from "@/lib/cleaner-names";

export const Route = createFileRoute("/client/rebook")({
  head: () => ({
    meta: [
      { title: "Rebook & Preferred Cleaners | Jobira" },
      { name: "description", content: "Rebook past cleaners and manage your preferred cleaners." },
    ],
  }),
  component: ClientRebookPage,
});

function ClientRebookPage() {
  const [notice, setNotice] = useState<NoticeValue | null>(null);
  const [requesting, setRequesting] = useState<PreferredCleanerSummary | null>(null);
  const [bookingAgain, setBookingAgain] = useState<BookingItem | null>(null);
  const invalidate = useInvalidateBookings();

  const preferredQuery = useQuery({ queryKey: ["preferred-cleaners", "mine"], queryFn: preferredCleanersApi.listMine });
  const repeatQuery = useQuery({ queryKey: ["repeat-bookings", "mine"], queryFn: repeatBookingsApi.listMine });
  const { bookingsQuery, items } = useMyBookings();

  const removeMutation = useMutation({
    mutationFn: (cleaner: PreferredCleanerSummary) => preferredCleanersApi.remove(cleaner.cleaner_id),
    onSuccess: (_, cleaner) => {
      invalidate();
      setNotice({ tone: "success", text: `${cleaner.full_name} removed from your preferred cleaners.` });
    },
    onError: (err) => setNotice({ tone: "error", text: errorMessage(err, "Could not remove this cleaner.") }),
  });

  const finished = items
    .filter((i) => i.booking.status === "completed" || i.booking.status === "closed")
    .sort((a, b) => scheduledTime(b.booking) - scheduledTime(a.booking));

  const lookUpName = useCleanerNames(finished.filter((i) => !i.history?.cleaner_name).map((i) => i.booking.cleaner_id));
  const cleanerName = (item: BookingItem) => item.history?.cleaner_name || lookUpName(item.booking.cleaner_id);

  return (
    <>
      <PortalTitle title="Rebook & preferred cleaners" description="Book a past cleaner again, or send your preferred cleaners a new job." />

      {notice && <Notice notice={notice} onDismiss={() => setNotice(null)} />}

      <section className="dashboard-card mt-4 p-5">
        <h2 className="font-display text-lg font-semibold">Preferred cleaners</h2>
        <p className="mt-1 text-xs text-muted-foreground">
          Set a cleaner as preferred when you close out a booking. Sending a request posts a new job and invites them to it.
        </p>
        <div className="mt-4">
          {preferredQuery.isLoading ? (
            <StatePanel kind="loading" compact title="Loading preferred cleaners…" />
          ) : preferredQuery.isError ? (
            <ErrorState compact error={preferredQuery.error} onRetry={() => void preferredQuery.refetch()} />
          ) : (preferredQuery.data ?? []).length === 0 ? (
            <StatePanel kind="empty" compact title="No preferred cleaners yet" message="Close out a completed booking and tick “Set as a preferred cleaner”." />
          ) : (
            <ul className="grid gap-3 md:grid-cols-2">
              {(preferredQuery.data ?? []).map((cleaner) => (
                <li key={cleaner.id} className="rounded-lg border border-border bg-secondary/30 p-4">
                  <div className="flex items-start justify-between gap-3">
                    <div className="min-w-0">
                      <p className="flex flex-wrap items-center gap-2 text-sm font-semibold">
                        {cleaner.full_name}
                        {cleaner.is_verified && (
                          <span className="inline-flex items-center gap-1 rounded bg-soft-green px-1.5 py-0.5 text-[0.68rem] font-bold text-brand-leaf">
                            <ShieldCheck className="h-3 w-3" aria-hidden="true" />
                            Verified
                          </span>
                        )}
                      </p>
                      {(cleaner.city || cleaner.region) && (
                        <p className="mt-1 flex items-center gap-1 text-xs text-muted-foreground">
                          <MapPin className="h-3 w-3" aria-hidden="true" />
                          {[cleaner.city, cleaner.region].filter(Boolean).join(", ")}
                        </p>
                      )}
                      <p className="mt-1 text-xs text-muted-foreground">
                        {cleaner.jobs_completed} jobs completed · {cleaner.years_experience} yrs experience
                        {cleaner.badge && <> · {cleaner.badge}</>}
                      </p>
                      <p className="mt-1 text-[11px] text-muted-foreground">Preferred since {formatDateTime(cleaner.preferred_since)}</p>
                    </div>
                    <Button
                      size="icon"
                      variant="ghost"
                      className="shrink-0 text-muted-foreground hover:text-destructive"
                      aria-label={`Remove ${cleaner.full_name} from preferred cleaners`}
                      disabled={removeMutation.isPending}
                      onClick={() => removeMutation.mutate(cleaner)}
                    >
                      <Trash2 className="h-4 w-4" />
                    </Button>
                  </div>
                  <Button size="sm" className="mt-3" onClick={() => setRequesting(cleaner)}>
                    <Send className="h-4 w-4" />
                    Send a new job
                  </Button>
                </li>
              ))}
            </ul>
          )}
        </div>
      </section>

      <section className="dashboard-card mt-4 p-5">
        <h2 className="font-display text-lg font-semibold">Book a past cleaner again</h2>
        <p className="mt-1 text-xs text-muted-foreground">Creates a new booking for the same job at a time the cleaner has marked as available.</p>
        <div className="mt-4">
          {bookingsQuery.isLoading ? (
            <StatePanel kind="loading" compact title="Loading past bookings…" />
          ) : bookingsQuery.isError ? (
            <ErrorState compact error={bookingsQuery.error} onRetry={() => void bookingsQuery.refetch()} />
          ) : finished.length === 0 ? (
            <StatePanel kind="empty" compact title="No completed bookings yet" />
          ) : (
            <ul className="divide-y divide-border">
              {finished.map((item) => (
                <li key={item.booking.id} className="flex flex-col gap-3 py-3 sm:flex-row sm:items-center sm:justify-between">
                  <div className="min-w-0">
                    <p className="flex flex-wrap items-center gap-2 text-sm font-semibold">
                      {bookingTitle(item)} <BookingStatusBadge status={item.booking.status} />
                    </p>
                    <p className="mt-1 text-xs text-muted-foreground">
                      {cleanerName(item)} · {formatSchedule(item.booking.scheduled_at, item.booking.scheduled_end_at)}
                    </p>
                  </div>
                  <Button size="sm" variant="outline" className="shrink-0" onClick={() => setBookingAgain(item)}>
                    <RotateCcw className="h-4 w-4" />
                    Book again
                  </Button>
                </li>
              ))}
            </ul>
          )}
        </div>
      </section>

      <section className="dashboard-card mt-4 p-5">
        <h2 className="font-display text-lg font-semibold">Requests sent to preferred cleaners</h2>
        <div className="mt-4">
          {repeatQuery.isLoading ? (
            <StatePanel kind="loading" compact title="Loading requests…" />
          ) : repeatQuery.isError ? (
            <ErrorState compact error={repeatQuery.error} onRetry={() => void repeatQuery.refetch()} />
          ) : (repeatQuery.data ?? []).length === 0 ? (
            <StatePanel kind="empty" compact title="No requests sent yet" />
          ) : (
            <ul className="divide-y divide-border">
              {(repeatQuery.data ?? []).map((request) => (
                <li key={request.id} className="py-3 text-xs">
                  <p className="flex flex-wrap items-center gap-2">
                    <strong className="text-sm">Job #{request.job_id}</strong>
                    <span className="rounded bg-secondary px-2 py-0.5 font-semibold capitalize">{request.status}</span>
                    <span className="text-muted-foreground">Sent {formatDateTime(request.created_at)}</span>
                  </p>
                  {request.message && <p className="mt-1 text-muted-foreground">“{request.message}”</p>}
                </li>
              ))}
            </ul>
          )}
          <p className="mt-3 text-xs text-muted-foreground">
            Each request is also a job in{" "}
            <Link to="/client/jobs" className="font-semibold text-primary underline">
              My jobs
            </Link>
            , where you can see the cleaner's application.
          </p>
        </div>
      </section>

      {requesting && (
        <RequestCleanerDialog
          cleaner={requesting}
          onClose={() => setRequesting(null)}
          onDone={() => {
            setRequesting(null);
            invalidate();
            setNotice({ tone: "success", text: `Job posted and ${requesting.full_name} has been invited.` });
          }}
        />
      )}
      {bookingAgain && (
        <BookAgainDialog
          booking={bookingAgain.booking}
          title={bookingTitle(bookingAgain)}
          cleanerName={cleanerName(bookingAgain)}
          onClose={() => setBookingAgain(null)}
          onDone={() => {
            setNotice({ tone: "success", text: `New booking requested with ${cleanerName(bookingAgain)}.` });
            setBookingAgain(null);
          }}
        />
      )}
    </>
  );
}

const jobTypeSuggestions = ["Housekeeping & domestic cleaning", "Deep cleaning", "End of tenancy", "Commercial cleaning", "Airbnb turnover"];

function RequestCleanerDialog({ cleaner, onClose, onDone }: { cleaner: PreferredCleanerSummary; onClose: () => void; onDone: () => void }) {
  const idPrefix = useId();
  const [title, setTitle] = useState("");
  const [description, setDescription] = useState("");
  const [location, setLocation] = useState("");
  const [jobType, setJobType] = useState("");
  const [budget, setBudget] = useState(0);
  const [message, setMessage] = useState("");
  const [error, setError] = useState<string | null>(null);

  const mutation = useMutation({
    mutationFn: () =>
      repeatBookingsApi.requestCleaner(cleaner.cleaner_id, {
        title: title.trim(),
        description: description.trim(),
        location: location.trim(),
        job_type: jobType.trim(),
        budget: Math.max(0, Math.round(budget)),
        message: message.trim(),
      }),
    onSuccess: onDone,
    onError: (err) => setError(errorMessage(err, "Could not send the request.")),
  });

  const submit = () => {
    if (!title.trim() || !description.trim() || !location.trim() || !jobType.trim()) {
      setError("Title, description, location and job type are required.");
      return;
    }
    setError(null);
    mutation.mutate();
  };

  return (
    <Dialog
      kicker="Send a new job"
      title={cleaner.full_name}
      onClose={onClose}
      footer={
        <>
          <Button variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button onClick={submit} disabled={mutation.isPending}>
            {mutation.isPending ? <Loader2 className="h-4 w-4 animate-spin" /> : <Heart className="h-4 w-4" />}
            Post job & invite
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        {error && <FormError>{error}</FormError>}
        <FormField id={`${idPrefix}-title`} label="Job title">
          <Input id={`${idPrefix}-title`} value={title} onChange={(e) => setTitle(e.target.value)} />
        </FormField>
        <FormField id={`${idPrefix}-description`} label="Description">
          <Textarea id={`${idPrefix}-description`} value={description} onChange={(e) => setDescription(e.target.value)} />
        </FormField>
        <FormField id={`${idPrefix}-location`} label="Location" hint="Include the UK postcode so distance can be worked out.">
          <Input id={`${idPrefix}-location`} value={location} onChange={(e) => setLocation(e.target.value)} />
        </FormField>
        <div className="grid gap-4 sm:grid-cols-2">
          <FormField id={`${idPrefix}-type`} label="Job type">
            <Input id={`${idPrefix}-type`} list={`${idPrefix}-types`} value={jobType} onChange={(e) => setJobType(e.target.value)} />
            <datalist id={`${idPrefix}-types`}>
              {jobTypeSuggestions.map((type) => (
                <option key={type} value={type} />
              ))}
            </datalist>
          </FormField>
          <FormField id={`${idPrefix}-budget`} label="Budget (£, whole pounds)">
            <NumberInput id={`${idPrefix}-budget`} min={0} step={1} value={budget} onValueChange={setBudget} />
          </FormField>
        </div>
        <FormField id={`${idPrefix}-message`} label={`Message to ${cleaner.full_name} (optional)`}>
          <Textarea id={`${idPrefix}-message`} value={message} onChange={(e) => setMessage(e.target.value)} />
        </FormField>
      </div>
    </Dialog>
  );
}

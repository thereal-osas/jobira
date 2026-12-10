import { useId, useState, type FormEvent } from "react";
import { createFileRoute } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Gavel, Loader2, Search } from "lucide-react";
import { PortalTitle } from "@/components/jobira/portal-shell";
import { FormError, FormField, Notice, type NoticeValue } from "@/components/jobira/dialog";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { BookingStatusBadge, BookingTimelineList, NoShowBadge, NoShowSummary } from "@/components/jobira/bookings";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { bookingsApi, type Booking } from "@/lib/api";
import { errorMessage } from "@/lib/api-errors";
import { formatDateTime, formatSchedule } from "@/lib/bookings";

export const Route = createFileRoute("/admin/bookings")({
  head: () => ({
    meta: [
      { title: "Bookings & No-shows | Jobira Admin" },
      { name: "description", content: "Look up bookings and review no-show reports." },
    ],
  }),
  component: AdminBookingsPage,
});

function AdminBookingsPage() {
  const inputId = useId();
  const [input, setInput] = useState("");
  const [bookingId, setBookingId] = useState<number | null>(null);
  const [notice, setNotice] = useState<NoticeValue | null>(null);

  const bookingQuery = useQuery({
    queryKey: ["bookings", "admin", bookingId],
    queryFn: () => bookingsApi.getById(bookingId!),
    enabled: bookingId != null,
  });

  const lookup = (e: FormEvent) => {
    e.preventDefault();
    const id = Number(input.trim());
    setNotice(null);
    setBookingId(Number.isInteger(id) && id > 0 ? id : null);
  };

  return (
    <>
      <PortalTitle title="Bookings & no-shows" description="Look up a booking to see its history and review a no-show report." />

      {notice && <Notice notice={notice} onDismiss={() => setNotice(null)} />}

      <section className="dashboard-card mt-4 p-5">
        <form onSubmit={lookup} className="flex flex-col gap-3 sm:flex-row sm:items-end">
          <div className="flex-1">
            <FormField id={inputId} label="Booking ID" hint="Use the booking number from the report, notification or user.">
              <Input id={inputId} inputMode="numeric" value={input} onChange={(e) => setInput(e.target.value)} placeholder="e.g. 128" />
            </FormField>
          </div>
          <Button type="submit" className="sm:mb-5">
            <Search className="h-4 w-4" />
            Look up
          </Button>
        </form>
      </section>

      <div className="mt-4">
        {bookingId == null ? (
          <StatePanel kind="empty" title="No booking selected" message="Enter a booking ID to see its status, no-show report and timeline." />
        ) : bookingQuery.isLoading ? (
          <StatePanel kind="loading" title="Loading booking…" />
        ) : bookingQuery.isError ? (
          <ErrorState error={bookingQuery.error} onRetry={() => void bookingQuery.refetch()} />
        ) : (
          <BookingReview booking={bookingQuery.data!} onReviewed={(text) => setNotice({ tone: "success", text })} />
        )}
      </div>
    </>
  );
}

function BookingReview({ booking, onReviewed }: { booking: Booking; onReviewed: (text: string) => void }) {
  const needsReview = booking.no_show_status === "reported" || booking.no_show_status === "disputed";

  return (
    <section className="dashboard-card grid gap-6 p-5 lg:grid-cols-[1fr_320px]">
      <div className="min-w-0">
        <div className="flex flex-wrap items-center gap-2">
          <h2 className="font-display text-lg font-semibold">Booking #{booking.id}</h2>
          <BookingStatusBadge status={booking.status} />
          <NoShowBadge booking={booking} />
        </div>
        <dl className="mt-3 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1.5 text-xs">
          <dt className="text-muted-foreground">Job</dt>
          <dd>#{booking.job_id}</dd>
          <dt className="text-muted-foreground">Client</dt>
          <dd>User #{booking.client_id}</dd>
          <dt className="text-muted-foreground">Cleaner</dt>
          <dd>User #{booking.cleaner_id}</dd>
          <dt className="text-muted-foreground">Scheduled</dt>
          <dd>{formatSchedule(booking.scheduled_at, booking.scheduled_end_at)}</dd>
          <dt className="text-muted-foreground">Created</dt>
          <dd>{formatDateTime(booking.created_at)}</dd>
          {booking.cancellation_reason && (
            <>
              <dt className="text-muted-foreground">Cancellation</dt>
              <dd>{booking.cancellation_reason}</dd>
            </>
          )}
        </dl>

        <NoShowSummary booking={booking} />
        {!booking.no_show_status || booking.no_show_status === "none" ? (
          <p className="mt-3 text-xs text-muted-foreground">No no-show has been reported for this booking.</p>
        ) : null}

        {needsReview && <NoShowReviewForm booking={booking} onReviewed={onReviewed} />}
      </div>

      <BookingTimelineList bookingId={booking.id} />
    </section>
  );
}

function NoShowReviewForm({ booking, onReviewed }: { booking: Booking; onReviewed: (text: string) => void }) {
  const idPrefix = useId();
  const queryClient = useQueryClient();
  const [decision, setDecision] = useState<"confirmed" | "rejected" | "">("");
  const [note, setNote] = useState("");
  const [error, setError] = useState<string | null>(null);

  const mutation = useMutation({
    mutationFn: () => bookingsApi.reviewNoShow(booking.id, decision as "confirmed" | "rejected", note.trim()),
    onSuccess: (updated) => {
      queryClient.setQueryData(["bookings", "admin", booking.id], updated);
      void queryClient.invalidateQueries({ queryKey: ["booking-timeline", booking.id] });
      onReviewed(decision === "confirmed" ? "No-show upheld. The booking has been cancelled." : "No-show report rejected.");
    },
    onError: (err) => setError(errorMessage(err, "Could not save the review.")),
  });

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!decision) {
      setError("Choose whether to uphold or reject the report.");
      return;
    }
    setError(null);
    mutation.mutate();
  };

  const radio = (value: "confirmed" | "rejected", label: string, hint: string) => (
    <label htmlFor={`${idPrefix}-${value}`} className="flex cursor-pointer items-start gap-2 rounded-md border border-border p-3 text-sm has-[:checked]:border-primary has-[:checked]:bg-primary/5">
      <input
        id={`${idPrefix}-${value}`}
        type="radio"
        name={`${idPrefix}-decision`}
        className="mt-0.5 accent-primary"
        checked={decision === value}
        onChange={() => setDecision(value)}
      />
      <span>
        <span className="font-semibold">{label}</span>
        <span className="block text-xs text-muted-foreground">{hint}</span>
      </span>
    </label>
  );

  return (
    <form onSubmit={submit} className="mt-5 space-y-3 border-t border-border pt-4">
      <h3 className="flex items-center gap-2 font-display text-sm font-semibold">
        <Gavel className="h-4 w-4" aria-hidden="true" />
        Review no-show report
      </h3>
      {booking.no_show_status === "reported" && (
        <p className="text-xs text-muted-foreground">The cleaner hasn't responded yet. You can still review now.</p>
      )}
      {error && <FormError>{error}</FormError>}
      <fieldset className="grid gap-2 sm:grid-cols-2">
        <legend className="sr-only">Decision</legend>
        {radio("confirmed", "Uphold", "The cleaner didn't attend. The booking is cancelled.")}
        {radio("rejected", "Reject", "The report isn't upheld. The booking is unchanged.")}
      </fieldset>
      <FormField id={`${idPrefix}-note`} label="Note (optional, recorded on the timeline)">
        <Textarea id={`${idPrefix}-note`} value={note} onChange={(e) => setNote(e.target.value)} />
      </FormField>
      <Button type="submit" disabled={mutation.isPending}>
        {mutation.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
        Save decision
      </Button>
    </form>
  );
}

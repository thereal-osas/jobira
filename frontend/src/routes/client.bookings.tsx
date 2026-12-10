import { createFileRoute, Link } from "@tanstack/react-router";
import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { AlertTriangle, CheckCircle2, Heart, Info, MessageCircle, RotateCcw, Star, XCircle } from "lucide-react";
import { PortalTitle } from "@/components/jobira/portal-shell";
import { ChatModal } from "@/components/jobira/chat-modal";
import { Notice, type NoticeValue } from "@/components/jobira/dialog";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import {
  BookAgainDialog,
  BookingCard,
  BookingDetailsDialog,
  CancelBookingDialog,
  CloseBookingDialog,
  FilterTabs,
  ReportNoShowDialog,
} from "@/components/jobira/bookings";
import { Button } from "@/components/ui/button";
import { preferredCleanersApi } from "@/lib/api";
import { errorMessage } from "@/lib/api-errors";
import { bookingTitle, canReportNoShow, scheduledTime, useInvalidateBookings, useMyBookings, type BookingItem } from "@/lib/bookings";
import { useCleanerNames } from "@/lib/cleaner-names";

export const Route = createFileRoute("/client/bookings")({
  head: () => ({
    meta: [
      { title: "My Bookings | Jobira" },
      { name: "description", content: "View, manage and track your cleaning bookings on Jobira." },
    ],
  }),
  component: ClientBookingsPage,
});

const tabs = [
  { value: "upcoming", label: "Upcoming", statuses: ["pending", "confirmed"] },
  { value: "in_progress", label: "In progress", statuses: ["in_progress"] },
  { value: "to_close", label: "To close out", statuses: ["completed"] },
  { value: "history", label: "History", statuses: ["closed", "cancelled"] },
  { value: "all", label: "All", statuses: [] },
] as const;

type Tab = (typeof tabs)[number]["value"];

type ActiveDialog = { kind: "details" | "cancel" | "close" | "no-show" | "book-again"; item: BookingItem } | null;

function ClientBookingsPage() {
  const [tab, setTab] = useState<Tab>("upcoming");
  const [dialog, setDialog] = useState<ActiveDialog>(null);
  const [chat, setChat] = useState<{ id: number; name: string } | null>(null);
  const [notice, setNotice] = useState<NoticeValue | null>(null);
  const { bookingsQuery, historyQuery, items } = useMyBookings();
  const invalidate = useInvalidateBookings();

  const preferredQuery = useQuery({ queryKey: ["preferred-cleaners", "mine"], queryFn: preferredCleanersApi.listMine });
  const preferredIds = new Set((preferredQuery.data ?? []).map((p) => p.cleaner_id));

  const preferMutation = useMutation({
    mutationFn: (cleanerId: number) => preferredCleanersApi.add(cleanerId),
    onSuccess: () => {
      invalidate();
      setNotice({ tone: "success", text: "Added to your preferred cleaners." });
    },
    onError: (err) => setNotice({ tone: "error", text: errorMessage(err, "Could not add this cleaner as preferred.") }),
  });

  const counts = Object.fromEntries(
    tabs.map((t) => [t.value, t.statuses.length === 0 ? items.length : items.filter((i) => (t.statuses as readonly string[]).includes(i.booking.status)).length]),
  ) as Record<Tab, number>;

  const current = tabs.find((t) => t.value === tab)!;
  const visible = items
    .filter((i) => current.statuses.length === 0 || (current.statuses as readonly string[]).includes(i.booking.status))
    .sort((a, b) => (tab === "upcoming" ? scheduledTime(a.booking) - scheduledTime(b.booking) : scheduledTime(b.booking) - scheduledTime(a.booking)));

  // Older bookings may have no work history yet, so look those names up.
  const lookUpName = useCleanerNames(items.filter((i) => !i.history?.cleaner_name).map((i) => i.booking.cleaner_id));
  const cleanerName = (item: BookingItem) => item.history?.cleaner_name || lookUpName(item.booking.cleaner_id);

  const finish = (text: string) => {
    setDialog(null);
    setNotice({ tone: "success", text });
  };

  return (
    <>
      <PortalTitle
        title="My bookings"
        description="Track each booking from request to close-out, and rebook the cleaners you trust."
        action={
          <Button variant="outline" asChild>
            <Link to="/client/rebook">
              <RotateCcw className="h-4 w-4" />
              Rebook & preferred
            </Link>
          </Button>
        }
      />

      {notice && <Notice notice={notice} onDismiss={() => setNotice(null)} />}

      <section className="dashboard-card mt-4">
        <header className="border-b border-border p-4">
          <FilterTabs
            label="Filter bookings"
            value={tab}
            onChange={setTab}
            tabs={tabs.map((t) => ({ value: t.value, label: t.label, count: t.value === "to_close" ? counts[t.value] : undefined }))}
          />
        </header>

        <div className="space-y-3 p-4">
          {bookingsQuery.isLoading ? (
            <StatePanel kind="loading" title="Loading your bookings…" />
          ) : bookingsQuery.isError ? (
            <ErrorState error={bookingsQuery.error} onRetry={() => void bookingsQuery.refetch()} />
          ) : items.length === 0 ? (
            <StatePanel
              kind="empty"
              title="No bookings yet"
              message="Accept an applicant on one of your jobs, then book them from the applicants list."
              action={
                <Button asChild size="sm">
                  <Link to="/client/jobs">Go to my jobs</Link>
                </Button>
              }
            />
          ) : visible.length === 0 ? (
            <StatePanel kind="empty" compact title="No bookings in this tab" />
          ) : (
            <>
              {historyQuery.isError && (
                <p className="flex items-center gap-1.5 text-xs text-muted-foreground">
                  <Info className="h-3.5 w-3.5" aria-hidden="true" />
                  Job titles and names are unavailable right now, so bookings show their IDs.
                </p>
              )}
              {visible.map((item) => {
                const { booking } = item;
                const active = ["pending", "confirmed", "in_progress"].includes(booking.status);
                const finished = booking.status === "completed" || booking.status === "closed";

                return (
                  <BookingCard
                    key={booking.id}
                    item={item}
                    counterpart="cleaner"
                    actions={
                      <>
                        {booking.status === "completed" && (
                          <Button size="sm" onClick={() => setDialog({ kind: "close", item })}>
                            <Star className="h-4 w-4" />
                            Close out & rate
                          </Button>
                        )}
                        {finished && (
                          <Button size="sm" variant="outline" onClick={() => setDialog({ kind: "book-again", item })}>
                            <RotateCcw className="h-4 w-4" />
                            Book again
                          </Button>
                        )}
                        {finished &&
                          (preferredIds.has(booking.cleaner_id) ? (
                            <span className="inline-flex items-center gap-1 text-xs font-semibold text-brand-leaf">
                              <Heart className="h-3.5 w-3.5 fill-current" aria-hidden="true" />
                              Preferred
                            </span>
                          ) : (
                            <Button
                              size="sm"
                              variant="ghost"
                              disabled={preferMutation.isPending || !preferredQuery.isSuccess}
                              onClick={() => preferMutation.mutate(booking.cleaner_id)}
                            >
                              <Heart className="h-4 w-4" />
                              Set as preferred
                            </Button>
                          ))}
                        {canReportNoShow(booking) && (
                          <Button size="sm" variant="outline" onClick={() => setDialog({ kind: "no-show", item })}>
                            <AlertTriangle className="h-4 w-4" />
                            Report no-show
                          </Button>
                        )}
                        {booking.status !== "cancelled" && (
                          <Button size="sm" variant="outline" onClick={() => setChat({ id: booking.id, name: cleanerName(item) })}>
                            <MessageCircle className="h-4 w-4" />
                            Chat
                          </Button>
                        )}
                        <Button size="sm" variant="ghost" onClick={() => setDialog({ kind: "details", item })}>
                          <CheckCircle2 className="h-4 w-4" />
                          Details
                        </Button>
                        {active && (
                          <Button
                            size="sm"
                            variant="ghost"
                            className="text-destructive hover:text-destructive"
                            onClick={() => setDialog({ kind: "cancel", item })}
                          >
                            <XCircle className="h-4 w-4" />
                            Cancel
                          </Button>
                        )}
                      </>
                    }
                  >
                    {booking.status === "pending" && (
                      <p className="mt-2 text-xs text-muted-foreground">Waiting for {cleanerName(item)} to confirm.</p>
                    )}
                  </BookingCard>
                );
              })}
            </>
          )}
        </div>
      </section>

      {dialog?.kind === "details" && (
        <BookingDetailsDialog booking={dialog.item.booking} title={bookingTitle(dialog.item)} onClose={() => setDialog(null)} />
      )}
      {dialog?.kind === "cancel" && (
        <CancelBookingDialog
          booking={dialog.item.booking}
          title={bookingTitle(dialog.item)}
          onClose={() => setDialog(null)}
          onDone={() => finish("Booking cancelled. The cleaner has been notified.")}
        />
      )}
      {dialog?.kind === "close" && (
        <CloseBookingDialog
          booking={dialog.item.booking}
          title={bookingTitle(dialog.item)}
          cleanerName={cleanerName(dialog.item)}
          onClose={() => setDialog(null)}
          onDone={() => finish("Booking closed. Thanks for rating your cleaner.")}
        />
      )}
      {dialog?.kind === "no-show" && (
        <ReportNoShowDialog
          booking={dialog.item.booking}
          title={bookingTitle(dialog.item)}
          onClose={() => setDialog(null)}
          onDone={() => finish("No-show reported. The cleaner can respond before the Jobira team reviews it.")}
        />
      )}
      {dialog?.kind === "book-again" && (
        <BookAgainDialog
          booking={dialog.item.booking}
          title={bookingTitle(dialog.item)}
          cleanerName={cleanerName(dialog.item)}
          onClose={() => setDialog(null)}
          onDone={() => finish(`New booking requested with ${cleanerName(dialog.item)}.`)}
        />
      )}

      {chat && <ChatModal isOpen onClose={() => setChat(null)} bookingId={chat.id} recipientName={chat.name} />}
    </>
  );
}

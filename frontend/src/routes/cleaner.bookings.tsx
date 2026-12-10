import { useState } from "react";
import { createFileRoute } from "@tanstack/react-router";
import { useMutation } from "@tanstack/react-query";
import { Camera, Check, CheckCircle2, Info, Loader2, MessageSquare, MessageSquareWarning, Play, XCircle } from "lucide-react";
import { PortalTitle } from "@/components/jobira/portal-shell";
import { ChatModal } from "@/components/jobira/chat-modal";
import { Notice, type NoticeValue } from "@/components/jobira/dialog";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { BookingCard, BookingDetailsDialog, CancelBookingDialog, FilterTabs, RespondNoShowDialog } from "@/components/jobira/bookings";
import { WorkProofDialog } from "@/components/jobira/work-proof";
import { Button } from "@/components/ui/button";
import { bookingsApi, type Booking } from "@/lib/api";
import { errorMessage } from "@/lib/api-errors";
import { bookingTitle, scheduledTime, useInvalidateBookings, useMyBookings, type BookingItem } from "@/lib/bookings";

export const Route = createFileRoute("/cleaner/bookings")({
  head: () => ({
    meta: [
      { title: "My Bookings | Jobira" },
      { name: "description", content: "Confirm, start and complete your cleaning bookings." },
    ],
  }),
  component: CleanerBookingsPage,
});

const tabs = [
  { value: "requests", label: "Requests", statuses: ["pending"] },
  { value: "upcoming", label: "Upcoming", statuses: ["confirmed"] },
  { value: "in_progress", label: "In progress", statuses: ["in_progress"] },
  { value: "completed", label: "Awaiting close-out", statuses: ["completed"] },
  { value: "history", label: "History", statuses: ["closed", "cancelled"] },
  { value: "all", label: "All", statuses: [] },
] as const;

type Tab = (typeof tabs)[number]["value"];

type ActiveDialog = { kind: "details" | "cancel" | "respond" | "proof"; item: BookingItem } | null;

type LifecycleAction = "confirm" | "start" | "complete";

const lifecycleCall: Record<LifecycleAction, (id: number) => Promise<Booking>> = {
  confirm: bookingsApi.confirm,
  start: bookingsApi.start,
  complete: bookingsApi.complete,
};

const lifecycleNotice: Record<LifecycleAction, string> = {
  confirm: "Booking confirmed. The client has been notified.",
  start: "Booking started.",
  complete: "Booking marked as completed. The client will close it out and rate the work.",
};

function CleanerBookingsPage() {
  const [tab, setTab] = useState<Tab>("requests");
  const [dialog, setDialog] = useState<ActiveDialog>(null);
  const [chat, setChat] = useState<{ id: number; name: string } | null>(null);
  const [notice, setNotice] = useState<NoticeValue | null>(null);
  const { bookingsQuery, historyQuery, items } = useMyBookings();
  const invalidate = useInvalidateBookings();

  const lifecycleMutation = useMutation({
    mutationFn: ({ id, action }: { id: number; action: LifecycleAction }) => lifecycleCall[action](id),
    onSuccess: (booking, { action }) => {
      invalidate();
      setNotice({ tone: "success", text: lifecycleNotice[action] });
      if (action === "complete") {
        const item = items.find((i) => i.booking.id === booking.id);
        if (item) setDialog({ kind: "proof", item: { ...item, booking } });
      }
    },
    onError: (err) => setNotice({ tone: "error", text: errorMessage(err, "Could not update the booking.") }),
  });

  const counts = Object.fromEntries(
    tabs.map((t) => [t.value, t.statuses.length === 0 ? items.length : items.filter((i) => (t.statuses as readonly string[]).includes(i.booking.status)).length]),
  ) as Record<Tab, number>;

  const current = tabs.find((t) => t.value === tab)!;
  const ascending = tab === "requests" || tab === "upcoming" || tab === "in_progress";
  const visible = items
    .filter((i) => current.statuses.length === 0 || (current.statuses as readonly string[]).includes(i.booking.status))
    .sort((a, b) => (ascending ? 1 : -1) * (scheduledTime(a.booking) - scheduledTime(b.booking)));

  const clientName = (item: BookingItem) => item.history?.client_name || `Client #${item.booking.client_id}`;
  const busy = (id: number) => lifecycleMutation.isPending && lifecycleMutation.variables?.id === id;

  const finish = (text: string) => {
    setDialog(null);
    setNotice({ tone: "success", text });
  };

  return (
    <>
      <PortalTitle title="My bookings" description="Confirm new requests, start and complete your jobs, and keep clients in the loop." />

      {notice && <Notice notice={notice} onDismiss={() => setNotice(null)} />}

      <section className="dashboard-card mt-4">
        <header className="border-b border-border p-4">
          <FilterTabs
            label="Filter bookings"
            value={tab}
            onChange={setTab}
            tabs={tabs.map((t) => ({ value: t.value, label: t.label, count: t.value === "requests" ? counts[t.value] : undefined }))}
          />
        </header>

        <div className="space-y-3 p-4">
          {bookingsQuery.isLoading ? (
            <StatePanel kind="loading" title="Loading your bookings…" />
          ) : bookingsQuery.isError ? (
            <ErrorState error={bookingsQuery.error} onRetry={() => void bookingsQuery.refetch()} />
          ) : items.length === 0 ? (
            <StatePanel kind="empty" title="No bookings yet" message="When a client books you after accepting your proposal, the request appears here." />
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
                const cancellable = ["pending", "confirmed", "in_progress"].includes(booking.status);
                const canRespond = booking.no_show_status === "reported" && !booking.no_show_response;
                const canAddProof = ["confirmed", "in_progress", "completed", "closed"].includes(booking.status);

                return (
                  <BookingCard
                    key={booking.id}
                    item={item}
                    counterpart="client"
                    actions={
                      <>
                        {booking.status === "pending" && (
                          <Button size="sm" disabled={busy(booking.id)} onClick={() => lifecycleMutation.mutate({ id: booking.id, action: "confirm" })}>
                            {busy(booking.id) ? <Loader2 className="h-4 w-4 animate-spin" /> : <Check className="h-4 w-4" />}
                            Confirm
                          </Button>
                        )}
                        {booking.status === "confirmed" && (
                          <Button size="sm" disabled={busy(booking.id)} onClick={() => lifecycleMutation.mutate({ id: booking.id, action: "start" })}>
                            {busy(booking.id) ? <Loader2 className="h-4 w-4 animate-spin" /> : <Play className="h-4 w-4" />}
                            Start
                          </Button>
                        )}
                        {booking.status === "in_progress" && (
                          <Button size="sm" disabled={busy(booking.id)} onClick={() => lifecycleMutation.mutate({ id: booking.id, action: "complete" })}>
                            {busy(booking.id) ? <Loader2 className="h-4 w-4 animate-spin" /> : <CheckCircle2 className="h-4 w-4" />}
                            Mark completed
                          </Button>
                        )}
                        {canRespond && (
                          <Button size="sm" variant="outline" onClick={() => setDialog({ kind: "respond", item })}>
                            <MessageSquareWarning className="h-4 w-4" />
                            Respond to no-show
                          </Button>
                        )}
                        {canAddProof && (
                          <Button size="sm" variant="outline" onClick={() => setDialog({ kind: "proof", item })}>
                            <Camera className="h-4 w-4" />
                            Add work proof
                          </Button>
                        )}
                        {booking.status !== "cancelled" && (
                          <Button size="sm" variant="outline" onClick={() => setChat({ id: booking.id, name: clientName(item) })}>
                            <MessageSquare className="h-4 w-4" />
                            Chat
                          </Button>
                        )}
                        <Button size="sm" variant="ghost" onClick={() => setDialog({ kind: "details", item })}>
                          Details
                        </Button>
                        {cancellable && (
                          <Button
                            size="sm"
                            variant="ghost"
                            className="text-destructive hover:text-destructive"
                            onClick={() => setDialog({ kind: "cancel", item })}
                          >
                            <XCircle className="h-4 w-4" />
                            {booking.status === "pending" ? "Decline" : "Cancel"}
                          </Button>
                        )}
                      </>
                    }
                  />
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
          onDone={() => finish("Booking cancelled. The client has been notified.")}
        />
      )}
      {dialog?.kind === "respond" && (
        <RespondNoShowDialog
          booking={dialog.item.booking}
          title={bookingTitle(dialog.item)}
          onClose={() => setDialog(null)}
          onDone={() => finish("Response sent. The Jobira team will review the report.")}
        />
      )}
      {dialog?.kind === "proof" && (
        <WorkProofDialog
          booking={dialog.item.booking}
          title={bookingTitle(dialog.item)}
          onClose={() => setDialog(null)}
          onDone={() => {
            invalidate();
            finish("Work proof added.");
          }}
        />
      )}

      {chat && <ChatModal isOpen onClose={() => setChat(null)} bookingId={chat.id} recipientName={chat.name} />}
    </>
  );
}

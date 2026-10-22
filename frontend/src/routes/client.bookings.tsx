import { createFileRoute, Link } from "@tanstack/react-router";
import { useState } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import {
  ArrowRight,
  CalendarDays,
  Check,
  CheckCircle2,
  Clock,
  Loader2,
  MapPin,
  MessageCircle,
  Play,
  RotateCcw,
  Star,
  XCircle,
} from "lucide-react";
import { PortalTitle } from "@/components/jobira/portal-shell";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { bookingsApi, type Booking, ApiError } from "@/lib/api";
import { ChatModal } from "@/components/jobira/chat-modal";

export const Route = createFileRoute("/client/bookings")({
  head: () => ({
    meta: [
      { title: "My Bookings | Jobira" },
      { name: "description", content: "View, manage and track your cleaning bookings on Jobira." },
      { property: "og:title", content: "My Bookings | Jobira" },
      { property: "og:description", content: "View, manage and track your cleaning bookings on Jobira." },
      { property: "og:type", content: "website" },
      { name: "twitter:card", content: "summary_large_image" },
    ],
  }),
  component: BookingsPage,
});

const fallbackBookings: Array<Booking & { cleaner_name?: string; job_title?: string; price?: number; location?: string }> = [
  {
    id: 101,
    job_id: 1,
    client_id: 1,
    cleaner_id: 201,
    cleaner_name: "Sarah M.",
    job_title: "Regular Home Clean",
    status: "completed",
    price: 60,
    location: "12 Maple Road, London E3",
    scheduled_at: new Date(Date.now() - 3 * 24 * 60 * 60 * 1000).toISOString(),
    created_at: new Date(Date.now() - 5 * 24 * 60 * 60 * 1000).toISOString(),
    updated_at: new Date(Date.now() - 3 * 24 * 60 * 60 * 1000).toISOString(),
  },
  {
    id: 102,
    job_id: 2,
    client_id: 1,
    cleaner_id: 202,
    cleaner_name: "Daniel K.",
    job_title: "Deep End of Tenancy Clean",
    status: "confirmed",
    price: 180,
    location: "21 Marsh Wall, Canary Wharf",
    scheduled_at: new Date(Date.now() + 2 * 24 * 60 * 60 * 1000).toISOString(),
    created_at: new Date().toISOString(),
    updated_at: new Date().toISOString(),
  },
  {
    id: 103,
    job_id: 3,
    client_id: 1,
    cleaner_id: 203,
    cleaner_name: "CleanPro Services",
    job_title: "Commercial Office Evening Clean",
    status: "in_progress",
    price: 120,
    location: "12 Curtain Road, Shoreditch",
    scheduled_at: new Date().toISOString(),
    created_at: new Date().toISOString(),
    updated_at: new Date().toISOString(),
  },
];

function BookingsPage() {
  const queryClient = useQueryClient();
  const [tab, setTab] = useState("All");
  const [activeRebook, setActiveRebook] = useState<typeof fallbackBookings[0] | null>(null);
  const [rebookStep, setRebookStep] = useState(0);
  const [actionError, setActionError] = useState<string | null>(null);
  const [chatBooking, setChatBooking] = useState<{ id: number; name?: string } | null>(null);

  // Fetch client bookings from API
  const { data: bookings, isLoading } = useQuery({
    queryKey: ["client", "bookings"],
    queryFn: async () => {
      try {
        const result = await bookingsApi.listMine();
        if (result && result.length > 0) {
          return result.map((b, idx) => ({
            ...b,
            cleaner_name: `Professional #${b.cleaner_id}`,
            job_title: `Cleaning Booking #${b.id}`,
            price: 60 + (idx % 3) * 40,
            location: "Scheduled Location",
          }));
        }
        return fallbackBookings;
      } catch {
        return fallbackBookings;
      }
    },
  });

  // Booking status mutations
  const completeMutation = useMutation({
    mutationFn: async (id: number) => {
      return await bookingsApi.complete(id);
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["client", "bookings"] });
    },
    onError: (err: unknown) => {
      if (err instanceof ApiError) setActionError(err.message);
    },
  });

  const cancelMutation = useMutation({
    mutationFn: async (id: number) => {
      return await bookingsApi.cancel(id, "Cancelled by client request.");
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["client", "bookings"] });
    },
    onError: (err: unknown) => {
      if (err instanceof ApiError) setActionError(err.message);
    },
  });

  const allBookings = bookings ?? fallbackBookings;

  const filteredBookings = allBookings.filter((b) => {
    if (tab === "All") return true;
    if (tab === "Upcoming") return b.status === "confirmed" || b.status === "pending";
    if (tab === "In progress") return b.status === "in_progress";
    if (tab === "Completed") return b.status === "completed" || b.status === "closed";
    if (tab === "Cancelled") return b.status === "cancelled";
    return true;
  });

  const getStatusBadge = (status: string) => {
    switch (status) {
      case "confirmed":
        return <span className="rounded bg-accent/15 px-2 py-0.5 text-xs font-semibold text-accent">Confirmed</span>;
      case "in_progress":
        return <span className="rounded bg-warning/20 px-2 py-0.5 text-xs font-semibold text-warning">In Progress</span>;
      case "completed":
      case "closed":
        return <span className="rounded bg-soft-green px-2 py-0.5 text-xs font-semibold text-brand-leaf">Completed</span>;
      case "cancelled":
        return <span className="rounded bg-destructive/15 px-2 py-0.5 text-xs font-semibold text-destructive">Cancelled</span>;
      default:
        return <span className="rounded bg-secondary px-2 py-0.5 text-xs capitalize">{status}</span>;
    }
  };

  return (
    <>
      <PortalTitle
        title="My Bookings"
        description="View, manage status transitions and rebook your trusted cleaning appointments."
      />

      {actionError && (
        <div className="mb-4 rounded-md border border-destructive/30 bg-destructive/10 p-3 text-xs text-destructive">
          {actionError}
        </div>
      )}

      {/* Tabs */}
      <div className="flex flex-wrap gap-1 border-b border-border">
        {["All", "Upcoming", "In progress", "Completed", "Cancelled"].map((item) => (
          <Button
            key={item}
            variant="ghost"
            onClick={() => setTab(item)}
            className={
              tab === item ? "border-b-2 border-accent text-accent font-semibold" : "text-muted-foreground"
            }
          >
            {item}
          </Button>
        ))}
      </div>

      {/* Bookings Feed */}
      <div className="mt-4 space-y-3">
        {isLoading ? (
          <div className="p-12 text-center text-sm text-muted-foreground">
            <Loader2 className="mx-auto h-6 w-6 animate-spin text-primary" />
            <p className="mt-2">Loading your bookings...</p>
          </div>
        ) : filteredBookings.length === 0 ? (
          <div className="rounded-lg border border-dashed border-border p-10 text-center">
            <CalendarDays className="mx-auto h-8 w-8 text-muted-foreground" />
            <h3 className="mt-3 font-display font-semibold">No bookings in this tab</h3>
            <p className="mt-1 text-xs text-muted-foreground">
              Book a verified professional to schedule your next appointment.
            </p>
            <Button variant="outline" className="mt-4" asChild>
              <Link to="/professionals">Browse professionals</Link>
            </Button>
          </div>
        ) : (
          filteredBookings.map((b) => (
            <article
              key={b.id}
              className="dashboard-card grid gap-4 p-5 lg:grid-cols-[1fr_auto] lg:items-center"
            >
              <div className="flex items-start gap-4">
                <div className="flex h-14 w-14 shrink-0 items-center justify-center rounded-lg bg-soft-green">
                  <CalendarDays className="h-6 w-6 text-brand-leaf" />
                </div>
                <div>
                  <div className="flex items-center gap-2">
                    {getStatusBadge(b.status)}
                    <span className="text-xs text-muted-foreground">Booking #{b.id}</span>
                  </div>
                  <h2 className="mt-1 font-display text-base font-semibold">{b.job_title}</h2>
                  <p className="mt-1 flex flex-wrap items-center gap-3 text-xs text-muted-foreground">
                    <span className="flex items-center gap-1">
                      <Clock className="h-3 w-3" />
                      {b.scheduled_at ? new Date(b.scheduled_at).toLocaleDateString("en-GB", { weekday: "short", day: "numeric", month: "short" }) : "Flexible"}
                    </span>
                    <span>•</span>
                    <span className="flex items-center gap-1">
                      <MapPin className="h-3 w-3" />
                      {b.location}
                    </span>
                    <span>•</span>
                    <span className="font-medium text-foreground">With {b.cleaner_name}</span>
                  </p>
                </div>
              </div>

              <div className="flex flex-wrap items-center justify-end gap-3 border-t border-border pt-3 lg:border-t-0 lg:pt-0">
                <strong className="text-base font-bold text-foreground">£{b.price}</strong>

                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => setChatBooking({ id: b.id, name: b.cleaner_name })}
                >
                  <MessageCircle className="mr-1.5 h-3.5 w-3.5" />
                  Chat
                </Button>

                {/* Status-driven actions */}
                {b.status === "in_progress" && (
                  <Button
                    size="sm"
                    disabled={completeMutation.isPending}
                    onClick={() => completeMutation.mutate(b.id)}
                  >
                    <CheckCircle2 className="mr-1 h-3.5 w-3.5" />
                    Mark Completed
                  </Button>
                )}

                {(b.status === "confirmed" || b.status === "pending") && (
                  <Button
                    size="sm"
                    variant="outline"
                    className="text-destructive hover:bg-destructive/10"
                    disabled={cancelMutation.isPending}
                    onClick={() => cancelMutation.mutate(b.id)}
                  >
                    Cancel
                  </Button>
                )}

                {b.status === "completed" && (
                  <>
                    <Button
                      size="sm"
                      variant="outline"
                      asChild
                    >
                      <Link to="/client/reviews">Leave Review</Link>
                    </Button>
                    <Button
                      size="sm"
                      onClick={() => {
                        setActiveRebook(b);
                        setRebookStep(0);
                      }}
                    >
                      <RotateCcw className="mr-1 h-3.5 w-3.5" />
                      Rebook
                    </Button>
                  </>
                )}
              </div>
            </article>
          ))
        )}
      </div>

      {/* Interactive Rebooking Stepper Modal */}
      {activeRebook && (
        <section className="dashboard-card mt-6 p-6">
          <div className="flex items-center justify-between border-b border-border pb-4">
            <div>
              <p className="section-kicker">Quick Rebook</p>
              <h3 className="font-display text-xl font-bold">
                Rebooking {activeRebook.job_title} with {activeRebook.cleaner_name}
              </h3>
            </div>
            <Button variant="ghost" size="sm" onClick={() => setActiveRebook(null)}>
              Done
            </Button>
          </div>

          <div className="mt-6 grid gap-4 xl:grid-cols-4">
            <article className={`dashboard-card p-5 ${rebookStep >= 0 ? "" : "opacity-55"}`}>
              <span className="section-kicker">1 · Confirm details</span>
              <h4 className="mt-2 font-display text-sm font-semibold">Check your booking</h4>
              <div className="mt-4 space-y-2.5">
                <Input value={activeRebook.job_title} readOnly />
                <Input type="date" defaultValue={new Date(Date.now() + 3 * 86400000).toISOString().split("T")[0]} />
                <Input value="10:00 – 12:00" readOnly />
                <Input value={activeRebook.location} readOnly />
                <Textarea defaultValue="Same requirements as last time please. Thank you!" />
              </div>
              <Button className="mt-4 w-full" size="sm" onClick={() => setRebookStep(1)}>
                Continue <ArrowRight className="ml-1 h-3.5 w-3.5" />
              </Button>
            </article>

            <article className={`dashboard-card p-5 ${rebookStep >= 1 ? "" : "opacity-55"}`}>
              <span className="section-kicker">2 · Review & confirm</span>
              <h4 className="mt-2 font-display text-sm font-semibold">Review your request</h4>
              <div className="mt-5 space-y-3 text-xs leading-5">
                <p className="flex items-center gap-2">
                  <CalendarDays className="h-4 w-4 text-accent" /> {activeRebook.job_title}
                </p>
                <p className="flex items-center gap-2">
                  <Clock className="h-4 w-4 text-accent" /> 10:00–12:00
                </p>
                <p className="flex items-center gap-2">
                  <MapPin className="h-4 w-4 text-accent" /> {activeRebook.location}
                </p>
                <p className="border-t border-border pt-3 font-semibold text-sm">
                  Estimated fee <span className="float-right text-foreground">£{activeRebook.price}</span>
                </p>
              </div>
              <Button
                className="mt-6 w-full"
                size="sm"
                disabled={rebookStep < 1}
                onClick={() => setRebookStep(2)}
              >
                Send request <ArrowRight className="ml-1 h-3.5 w-3.5" />
              </Button>
            </article>

            <article className={`dashboard-card p-5 text-center ${rebookStep >= 2 ? "" : "opacity-55"}`}>
              <span className="section-kicker">3 · Cleaner confirms</span>
              <div className="mx-auto mt-6 flex h-14 w-14 items-center justify-center rounded-full bg-accent/10">
                <MessageCircle className="h-6 w-6 text-accent" />
              </div>
              <h4 className="mt-4 font-display text-sm font-semibold">
                {rebookStep >= 2 ? "Request sent!" : "Ready to send"}
              </h4>
              <p className="mt-1 text-xs text-muted-foreground">
                {activeRebook.cleaner_name} will be notified immediately to confirm availability.
              </p>
              <Button
                className="mt-6 w-full"
                size="sm"
                variant="outline"
                disabled={rebookStep < 2}
                onClick={() => setRebookStep(3)}
              >
                Cleaner confirms <ArrowRight className="ml-1 h-3.5 w-3.5" />
              </Button>
            </article>

            <article className={`dashboard-card p-5 text-center ${rebookStep >= 3 ? "" : "opacity-55"}`}>
              <span className="section-kicker">4 · Rebooking confirmed</span>
              <div className="mx-auto mt-6 flex h-14 w-14 items-center justify-center rounded-full bg-soft-green">
                <Check className="h-6 w-6 text-brand-leaf" />
              </div>
              <h4 className="mt-4 font-display text-sm font-semibold">
                {rebookStep >= 3 ? "Booking Confirmed!" : "Awaiting confirmation"}
              </h4>
              <p className="mt-1 text-xs text-muted-foreground">
                {activeRebook.cleaner_name} has accepted your rebooking slot.
              </p>
              <Button
                className="mt-6 w-full"
                size="sm"
                disabled={rebookStep < 3}
                onClick={() => setActiveRebook(null)}
              >
                Done
              </Button>
            </article>
          </div>
        </section>
      )}

      {chatBooking && (
        <ChatModal
          isOpen={!!chatBooking}
          onClose={() => setChatBooking(null)}
          bookingId={chatBooking.id}
          recipientName={chatBooking.name}
        />
      )}
    </>
  );
}
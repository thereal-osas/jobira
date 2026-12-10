import { useState } from "react";
import { createFileRoute } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Camera, CheckCircle2, ChevronDown, Image as ImageIcon, Loader2, Plus, ShieldCheck, Trash2 } from "lucide-react";
import { MetricGrid, PortalTitle } from "@/components/jobira/portal-shell";
import { BookingStatusBadge } from "@/components/jobira/bookings";
import { Notice, type NoticeValue } from "@/components/jobira/dialog";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { WorkProofDialog } from "@/components/jobira/work-proof";
import { Button } from "@/components/ui/button";
import { workProofApi, type WorkProof } from "@/lib/api";
import { errorMessage } from "@/lib/api-errors";
import { useAuth } from "@/lib/auth-context";
import { bookingTitle, formatDateTime, scheduledTime, useMyBookings, type BookingItem } from "@/lib/bookings";
import { cn } from "@/lib/utils";

export const Route = createFileRoute("/cleaner/portfolio")({
  head: () => ({
    meta: [
      { title: "Work proof | Jobira" },
      { name: "description", content: "Add before and after photos to your bookings to build your verified work record." },
    ],
  }),
  component: WorkProofPage,
});

// workproof.bookingAllowsProof
const proofStatuses = new Set(["confirmed", "in_progress", "completed", "closed"]);
// workproof.maxPhotosPerType
const maxPhotosPerType = 10;

function WorkProofPage() {
  const { user } = useAuth();
  const [notice, setNotice] = useState<NoticeValue | null>(null);
  const { bookingsQuery, items } = useMyBookings();

  const summary = useQuery({
    queryKey: ["work-proof", "summary", user?.id],
    queryFn: () => workProofApi.getSummary(user!.id),
    enabled: Boolean(user),
  });

  const eligible = items.filter((item) => proofStatuses.has(item.booking.status)).sort((a, b) => scheduledTime(b.booking) - scheduledTime(a.booking));

  return (
    <>
      <PortalTitle
        title="Work proof"
        description="Before and after photos on a booking mark it as verified work on your profile. Photo upload is coming; for now add photos by their web address."
      />

      {summary.isLoading ? (
        <StatePanel kind="loading" title="Loading your verified work…" compact />
      ) : summary.isError ? (
        <ErrorState error={summary.error} onRetry={() => void summary.refetch()} compact />
      ) : summary.data ? (
        <MetricGrid
          items={[
            { label: "Verified jobs", value: String(summary.data.verified_jobs), note: "Before and after", icon: ShieldCheck },
            { label: "Before photos", value: String(summary.data.before_photos), note: "Uploaded", icon: Camera, tone: "blue" },
            { label: "After photos", value: String(summary.data.after_photos), note: "Uploaded", icon: CheckCircle2, tone: "violet" },
            { label: "All photos", value: String(summary.data.total_photos), note: "In total", icon: ImageIcon, tone: "orange" },
          ]}
        />
      ) : null}

      {notice && <Notice notice={notice} onDismiss={() => setNotice(null)} />}

      <section className="mt-4 space-y-3" aria-label="Bookings that can have work proof">
        {bookingsQuery.isLoading ? (
          <StatePanel kind="loading" title="Loading your bookings…" />
        ) : bookingsQuery.isError ? (
          <ErrorState error={bookingsQuery.error} onRetry={() => void bookingsQuery.refetch()} />
        ) : eligible.length === 0 ? (
          <StatePanel kind="empty" title="No bookings to add proof to yet" message="Once a booking is confirmed you can add before and after photos to it." />
        ) : (
          eligible.map((item) => <BookingProofCard key={item.booking.id} item={item} onNotice={setNotice} />)
        )}
      </section>
    </>
  );
}

function BookingProofCard({ item, onNotice }: { item: BookingItem; onNotice: (n: NoticeValue) => void }) {
  const queryClient = useQueryClient();
  const [expanded, setExpanded] = useState(false);
  const [adding, setAdding] = useState(false);
  const title = bookingTitle(item);
  const bookingId = item.booking.id;

  const proof = useQuery({
    queryKey: ["work-proof", "booking", bookingId],
    queryFn: () => workProofApi.getBookingProof(bookingId),
    enabled: expanded,
  });

  const refresh = () => {
    void queryClient.invalidateQueries({ queryKey: ["work-proof"] });
    void queryClient.invalidateQueries({ queryKey: ["work-history"] });
  };

  const remove = useMutation({
    mutationFn: (proofId: number) => workProofApi.delete(proofId),
    onSuccess: () => {
      onNotice({ tone: "success", text: "Photo removed." });
      refresh();
    },
    onError: (err) => onNotice({ tone: "error", text: errorMessage(err, "Could not remove the photo.") }),
  });

  const summary = item.history?.work_proof;
  const data = proof.data;
  const full = data ? data.before_count >= maxPhotosPerType && data.after_count >= maxPhotosPerType : false;

  return (
    <article className="dashboard-card p-5">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="font-display font-semibold">{title}</h2>
            <BookingStatusBadge status={item.booking.status} />
            {(data?.is_verified_work ?? summary?.is_verified_work) && (
              <span className="inline-flex items-center gap-1 rounded-full bg-soft-green px-2 py-0.5 text-[11px] font-semibold text-brand-leaf">
                <ShieldCheck className="h-3 w-3" aria-hidden="true" />
                Verified work
              </span>
            )}
          </div>
          <p className="mt-1 text-xs text-muted-foreground">
            {item.history?.client_name && `${item.history.client_name} · `}
            {formatDateTime(item.booking.scheduled_at)}
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          <Button size="sm" variant="outline" onClick={() => setAdding(true)} disabled={full}>
            <Plus className="h-4 w-4" />
            Add photo
          </Button>
          <Button size="sm" variant="ghost" onClick={() => setExpanded((v) => !v)} aria-expanded={expanded}>
            <ChevronDown className={cn("h-4 w-4 transition-transform", expanded && "rotate-180")} aria-hidden="true" />
            {expanded ? "Hide photos" : "Show photos"}
          </Button>
        </div>
      </div>

      {expanded && (
        <div className="mt-4 border-t border-border pt-4">
          {proof.isLoading ? (
            <StatePanel kind="loading" title="Loading photos…" compact />
          ) : proof.isError ? (
            <ErrorState error={proof.error} onRetry={() => void proof.refetch()} compact />
          ) : data ? (
            <div className="grid gap-4 md:grid-cols-2">
              <PhotoColumn label="Before" photos={data.before_photos ?? []} count={data.before_count} onDelete={(id) => remove.mutate(id)} deleting={remove.isPending} />
              <PhotoColumn label="After" photos={data.after_photos ?? []} count={data.after_count} onDelete={(id) => remove.mutate(id)} deleting={remove.isPending} />
            </div>
          ) : null}
        </div>
      )}

      {adding && (
        <WorkProofDialog
          booking={item.booking}
          title={title}
          onClose={() => setAdding(false)}
          onDone={() => {
            setAdding(false);
            setExpanded(true);
            onNotice({ tone: "success", text: "Photo added." });
            refresh();
          }}
        />
      )}
    </article>
  );
}

function PhotoColumn({
  label,
  photos,
  count,
  onDelete,
  deleting,
}: {
  label: string;
  photos: WorkProof[];
  count: number;
  onDelete: (id: number) => void;
  deleting: boolean;
}) {
  return (
    <div>
      <p className="text-xs font-bold uppercase tracking-wider text-muted-foreground">
        {label} · {count}/{maxPhotosPerType}
      </p>
      {photos.length === 0 ? (
        <p className="mt-2 text-xs text-muted-foreground">No {label.toLowerCase()} photos yet.</p>
      ) : (
        <ul className="mt-2 grid grid-cols-2 gap-2">
          {photos.map((photo) => (
            <li key={photo.id} className="overflow-hidden rounded-lg border border-border">
              <a href={photo.photo_url} target="_blank" rel="noreferrer noopener">
                <img src={photo.photo_url} alt={photo.caption || `${label} photo`} className="aspect-[4/3] w-full bg-secondary object-cover" loading="lazy" />
              </a>
              <div className="flex items-start justify-between gap-1 p-2">
                <p className="line-clamp-2 text-[11px] text-muted-foreground">{photo.caption || formatDateTime(photo.created_at)}</p>
                <Button
                  size="sm"
                  variant="ghost"
                  className="h-7 w-7 shrink-0 p-0 text-destructive hover:text-destructive"
                  disabled={deleting}
                  onClick={() => {
                    if (window.confirm("Remove this photo?")) onDelete(photo.id);
                  }}
                  aria-label={`Remove ${label.toLowerCase()} photo`}
                >
                  {deleting ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Trash2 className="h-3.5 w-3.5" />}
                </Button>
              </div>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

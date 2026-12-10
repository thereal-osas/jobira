import { useEffect, useId, useRef, useState } from "react";
import { createFileRoute, Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, BadgeCheck, Ban, Flag, Heart, Loader2, Mail, MapPin, Pencil, Star, Trash2 } from "lucide-react";
import { PublicShell } from "@/components/jobira/shell";
import { CleanerCalendar, NextAvailableSummary } from "@/components/jobira/availability";
import { Dialog, FormError, FormField, Notice, type NoticeValue } from "@/components/jobira/dialog";
import { InviteDialog } from "@/components/jobira/invite-dialog";
import { AchievementList, ReputationSummary } from "@/components/jobira/reputation";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { ReportCleanerDialog, ReportDialog } from "@/components/jobira/trust";
import { formatDate } from "@/lib/trust";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { blockedCleanersApi, clientNotesApi, favoritesApi, publicProfilesApi, recentViewsApi, reputationApi, reviewsApi, type ClientCleanerNote } from "@/lib/api";
import { errorMessage, isApiErrorStatus } from "@/lib/api-errors";
import { useAuth } from "@/lib/auth-context";
import { requireAuth } from "@/lib/route-guards";
import { CleanerCode } from "@/components/jobira/cleaner-name";

export const Route = createFileRoute("/professionals_/$cleanerId")({
  head: () => ({ meta: [{ title: "Cleaner profile | Jobira" }, { name: "description", content: "Ratings, reliability, availability and verification for a Jobira cleaner." }] }),
  beforeLoad: requireAuth,
  component: CleanerProfilePage,
});

function CleanerProfilePage() {
  const { cleanerId: rawId } = Route.useParams();
  const cleanerId = Number(rawId);
  const { user } = useAuth();
  const isClient = user?.role === "client";
  const [notice, setNotice] = useState<NoticeValue | null>(null);
  const [dialog, setDialog] = useState<"invite" | "report-cleaner" | "report" | "block" | null>(null);

  const profile = useQuery({ queryKey: ["public-profile", cleanerId], queryFn: () => publicProfilesApi.get(cleanerId), enabled: cleanerId > 0 });
  const reputation = useQuery({ queryKey: ["reputation", cleanerId], queryFn: () => reputationApi.get(cleanerId), enabled: cleanerId > 0 });

  // Record one view per visit. Only clients' views count.
  const recorded = useRef(false);
  useEffect(() => {
    if (!isClient || !profile.data || recorded.current) return;
    recorded.current = true;
    void recentViewsApi.record(cleanerId).catch(() => undefined);
  }, [isClient, profile.data, cleanerId]);

  if (!Number.isInteger(cleanerId) || cleanerId <= 0) {
    return (
      <PublicShell>
        <div className="page-wrap section-pad">
          <StatePanel kind="empty" title="Profile not found" />
        </div>
      </PublicShell>
    );
  }

  const name = profile.data?.full_name || profile.data?.public_code || "Cleaner";
  const services = (profile.data?.services_offered ?? "")
    .split(",")
    .map((s) => s.trim())
    .filter(Boolean);

  return (
    <PublicShell>
      <div className="page-wrap section-pad">
        <Link to="/professionals" className="inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground">
          <ArrowLeft className="h-4 w-4" aria-hidden="true" /> All professionals
        </Link>

        {profile.isLoading ? (
          <div className="mt-6">
            <StatePanel kind="loading" title="Loading profile…" />
          </div>
        ) : profile.isError ? (
          <div className="mt-6">
            {isApiErrorStatus(profile.error, 404) ? (
              <StatePanel kind="empty" title="This profile isn't available" message="The cleaner may not have set up a profile yet, or the account is no longer active." />
            ) : (
              <ErrorState error={profile.error} onRetry={() => void profile.refetch()} />
            )}
          </div>
        ) : (
          profile.data && (
            <div className="mt-6 grid gap-6 lg:grid-cols-[1fr_320px]">
              <div className="space-y-6">
                <header className="rounded-xl border border-border bg-card p-6">
                  <div className="flex flex-wrap items-start justify-between gap-4">
                    <div>
                      <h1 className="flex items-center gap-2 font-display text-2xl font-semibold">
                        {name}
                        {profile.data.is_verified && (
                          <span className="inline-flex items-center gap-1 rounded bg-soft-green px-1.5 py-0.5 text-xs font-bold text-brand-leaf">
                            <BadgeCheck className="h-3.5 w-3.5" aria-hidden="true" /> Verified
                          </span>
                        )}
                      </h1>
                      <p className="mt-1 flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
                        {reputation.data?.badge || profile.data.badge || "New on Jobira"}
                        {profile.data.public_code && (
                          <span>
                            Jobira ID <CleanerCode code={profile.data.public_code} />
                          </span>
                        )}
                      </p>
                      <p className="mt-1 flex items-center gap-1 text-sm text-muted-foreground">
                        <MapPin className="h-3.5 w-3.5" aria-hidden="true" />
                        {[profile.data.city || profile.data.location, profile.data.postcode_area].filter(Boolean).join(" · ") || "Location not set"}
                        {profile.data.travel_radius_miles > 0 && ` · travels up to ${profile.data.travel_radius_miles} miles`}
                      </p>
                    </div>
                    <div className="text-right">
                      <p className="font-display text-2xl font-semibold">{profile.data.hourly_rate > 0 ? `£${profile.data.hourly_rate}` : "—"}</p>
                      <p className="text-xs text-muted-foreground">per hour</p>
                    </div>
                  </div>
                  {profile.data.bio && <p className="mt-4 whitespace-pre-line text-sm leading-6">{profile.data.bio}</p>}
                  {services.length > 0 && (
                    <ul className="mt-4 flex flex-wrap gap-1.5" aria-label="Services">
                      {services.map((s) => (
                        <li key={s} className="rounded-md border border-border bg-muted/60 px-2 py-1 text-xs text-muted-foreground">
                          {s}
                        </li>
                      ))}
                    </ul>
                  )}
                  <p className="mt-4 text-xs text-muted-foreground">
                    {profile.data.years_experience > 0 ? `${profile.data.years_experience} years' experience · ` : ""}
                    On Jobira since {formatDate(profile.data.created_at)}
                  </p>
                </header>

                <section className="rounded-xl border border-border bg-card p-6" aria-labelledby="reputation-heading">
                  <h2 id="reputation-heading" className="font-display text-lg font-semibold">
                    Track record
                  </h2>
                  <p className="mb-4 text-xs text-muted-foreground">From completed Jobira bookings and verified reviews.</p>
                  {reputation.isLoading ? (
                    <StatePanel kind="loading" compact />
                  ) : reputation.isError ? (
                    <ErrorState error={reputation.error} onRetry={() => void reputation.refetch()} compact />
                  ) : (
                    reputation.data && (
                      <>
                        <ReputationSummary reputation={reputation.data} />
                        <h3 className="mb-2 mt-6 text-sm font-semibold">Badges earned</h3>
                        <AchievementList reputation={reputation.data} earnedOnly />
                      </>
                    )
                  )}
                </section>

                <LatestReviews cleanerId={cleanerId} />

                <section className="rounded-xl border border-border bg-card p-6" aria-labelledby="availability-heading">
                  <h2 id="availability-heading" className="mb-3 font-display text-lg font-semibold">
                    Availability
                  </h2>
                  <div className="space-y-3">
                    <NextAvailableSummary cleanerId={cleanerId} />
                    <CleanerCalendar cleanerId={cleanerId} days={7} />
                  </div>
                </section>
              </div>

              <aside className="space-y-4">
                {notice && <Notice notice={notice} onDismiss={() => setNotice(null)} />}
                {isClient ? (
                  <>
                    <div className="rounded-xl border border-border bg-card p-5">
                      <div className="flex flex-col gap-2">
                        <Button onClick={() => setDialog("invite")}>
                          <Mail className="h-4 w-4" /> Invite to a job
                        </Button>
                        <FavouriteButton cleanerId={cleanerId} onNotice={setNotice} />
                      </div>
                    </div>
                    <PrivateNotes cleanerId={cleanerId} />
                    <div className="flex flex-wrap gap-2 text-sm">
                      <Button variant="ghost" size="sm" className="text-muted-foreground" onClick={() => setDialog("report-cleaner")}>
                        <Flag className="h-4 w-4" /> Report
                      </Button>
                      <Button variant="ghost" size="sm" className="text-muted-foreground" onClick={() => setDialog("block")}>
                        <Ban className="h-4 w-4" /> Block
                      </Button>
                    </div>
                  </>
                ) : (
                  user?.id !== cleanerId && (
                    <Button variant="ghost" size="sm" className="text-muted-foreground" onClick={() => setDialog("report")}>
                      <Flag className="h-4 w-4" /> Report this profile
                    </Button>
                  )
                )}
              </aside>
            </div>
          )
        )}
      </div>

      {dialog === "invite" && (
        <InviteDialog
          cleanerId={cleanerId}
          cleanerName={name}
          onClose={() => setDialog(null)}
          onSent={(jobTitle) => {
            setNotice({ tone: "success", text: `${name} has been invited to "${jobTitle}".` });
            setDialog(null);
          }}
        />
      )}
      {dialog === "report-cleaner" && (
        <ReportCleanerDialog
          cleanerId={cleanerId}
          cleanerName={name}
          onClose={() => setDialog(null)}
          onSent={() => {
            setNotice({ tone: "success", text: "Thanks. Our team will review your report." });
            setDialog(null);
          }}
        />
      )}
      {dialog === "report" && (
        <ReportDialog
          subject={name}
          defaults={{ reported_user_id: cleanerId, report_type: "user" }}
          onClose={() => setDialog(null)}
          onSent={() => {
            setNotice({ tone: "success", text: "Thanks. Our team will review your report." });
            setDialog(null);
          }}
        />
      )}
      {dialog === "block" && (
        <BlockDialog
          cleanerId={cleanerId}
          cleanerName={name}
          onClose={() => setDialog(null)}
          onBlocked={() => {
            setNotice({ tone: "success", text: `${name} is blocked. They won't appear in your searches or be able to apply to your jobs.` });
            setDialog(null);
          }}
        />
      )}
    </PublicShell>
  );
}

function FavouriteButton({ cleanerId, onNotice }: { cleanerId: number; onNotice: (n: NoticeValue) => void }) {
  const queryClient = useQueryClient();
  const favourites = useQuery({ queryKey: ["favorites"], queryFn: favoritesApi.listMine });
  const isFavourite = (favourites.data ?? []).some((f) => f.cleaner_id === cleanerId);

  const toggle = useMutation({
    mutationFn: async () => {
      if (isFavourite) await favoritesApi.remove(cleanerId);
      else await favoritesApi.add(cleanerId);
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["favorites"] });
      void queryClient.invalidateQueries({ queryKey: ["cleaning-team"] });
    },
    onError: (error) => onNotice({ tone: "error", text: errorMessage(error, "Could not update your favourites.") }),
  });

  return (
    <Button variant="outline" onClick={() => toggle.mutate()} disabled={favourites.isLoading || toggle.isPending} aria-pressed={isFavourite}>
      <Heart className={isFavourite ? "h-4 w-4 fill-current text-violet" : "h-4 w-4"} />
      {isFavourite ? "In your favourites" : "Add to favourites"}
    </Button>
  );
}

function PrivateNotes({ cleanerId }: { cleanerId: number }) {
  const queryClient = useQueryClient();
  const noteId = useId();
  const [draft, setDraft] = useState("");
  const [editing, setEditing] = useState<ClientCleanerNote | null>(null);
  const [editText, setEditText] = useState("");
  const notes = useQuery({ queryKey: ["client-notes", cleanerId], queryFn: () => clientNotesApi.list(cleanerId) });
  const invalidate = () => queryClient.invalidateQueries({ queryKey: ["client-notes", cleanerId] });

  const add = useMutation({
    mutationFn: () => clientNotesApi.create(cleanerId, draft.trim()),
    onSuccess: () => {
      setDraft("");
      void invalidate();
    },
  });
  const save = useMutation({
    mutationFn: () => clientNotesApi.update(editing!.id, editText.trim()),
    onSuccess: () => {
      setEditing(null);
      void invalidate();
    },
  });
  const remove = useMutation({ mutationFn: (id: number) => clientNotesApi.remove(id), onSuccess: () => void invalidate() });

  return (
    <section className="rounded-xl border border-border bg-card p-5" aria-labelledby={`${noteId}-heading`}>
      <h2 id={`${noteId}-heading`} className="font-display font-semibold">
        Your private notes
      </h2>
      <p className="text-xs text-muted-foreground">Only you can see these.</p>

      {notes.isLoading ? (
        <div className="mt-3">
          <StatePanel kind="loading" compact />
        </div>
      ) : notes.isError ? (
        <div className="mt-3">
          <ErrorState error={notes.error} onRetry={() => void notes.refetch()} compact />
        </div>
      ) : (
        <ul className="mt-3 space-y-2">
          {(notes.data ?? []).map((note) => (
            <li key={note.id} className="rounded-md border border-border p-2 text-sm">
              {editing?.id === note.id ? (
                <div className="space-y-2">
                  <Textarea rows={3} value={editText} onChange={(e) => setEditText(e.target.value)} aria-label="Edit note" maxLength={2000} />
                  <div className="flex gap-2">
                    <Button size="sm" onClick={() => save.mutate()} disabled={!editText.trim() || save.isPending}>
                      Save
                    </Button>
                    <Button size="sm" variant="ghost" onClick={() => setEditing(null)}>
                      Cancel
                    </Button>
                  </div>
                </div>
              ) : (
                <>
                  <p className="whitespace-pre-wrap">{note.note}</p>
                  <div className="mt-1 flex items-center justify-between text-[11px] text-muted-foreground">
                    <span>{formatDate(note.updated_at, true)}</span>
                    <span className="flex gap-1">
                      <button
                        type="button"
                        className="rounded p-1 hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                        onClick={() => {
                          setEditing(note);
                          setEditText(note.note);
                        }}
                        aria-label="Edit note"
                      >
                        <Pencil className="h-3.5 w-3.5" />
                      </button>
                      <button
                        type="button"
                        className="rounded p-1 hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                        onClick={() => remove.mutate(note.id)}
                        aria-label="Delete note"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    </span>
                  </div>
                </>
              )}
            </li>
          ))}
        </ul>
      )}

      <form
        className="mt-3 space-y-2"
        onSubmit={(e) => {
          e.preventDefault();
          if (draft.trim()) add.mutate();
        }}
      >
        <label htmlFor={noteId} className="sr-only">
          New note
        </label>
        <Textarea id={noteId} rows={2} value={draft} onChange={(e) => setDraft(e.target.value)} placeholder="e.g. Great with pets, prefers mornings" maxLength={2000} />
        <Button type="submit" size="sm" variant="outline" disabled={!draft.trim() || add.isPending}>
          {add.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
          Add note
        </Button>
        {(add.isError || save.isError || remove.isError) && <FormError>{errorMessage(add.error ?? save.error ?? remove.error, "Could not save the note.")}</FormError>}
      </form>
    </section>
  );
}

function BlockDialog({ cleanerId, cleanerName, onClose, onBlocked }: { cleanerId: number; cleanerName: string; onClose: () => void; onBlocked: () => void }) {
  const queryClient = useQueryClient();
  const reasonId = useId();
  const [reason, setReason] = useState("");

  const block = useMutation({
    mutationFn: () => blockedCleanersApi.block(cleanerId, reason.trim()),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["profiles", "search"] });
      onBlocked();
    },
  });

  return (
    <Dialog
      kicker="Block cleaner"
      title={`Block ${cleanerName}?`}
      onClose={onClose}
      size="md"
      footer={
        <>
          <Button variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="destructive" onClick={() => block.mutate()} disabled={block.isPending}>
            {block.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
            Block
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <p className="text-sm text-muted-foreground">They won't appear in your searches and can't apply to your jobs. They aren't told. If they did something wrong, report them too.</p>
        <FormField id={reasonId} label="Reason" hint="Optional. Only Jobira admins can see this.">
          <Input id={reasonId} value={reason} onChange={(e) => setReason(e.target.value)} maxLength={200} />
        </FormField>
        {block.isError && (
          <FormError>{isApiErrorStatus(block.error, 409) ? `${cleanerName} is already blocked.` : errorMessage(block.error, "Could not block this cleaner.")}</FormError>
        )}
      </div>
    </Dialog>
  );
}

function LatestReviews({ cleanerId }: { cleanerId: number }) {
  const reviews = useQuery({ queryKey: ["reviews", "cleaner", cleanerId], queryFn: () => reviewsApi.listByCleaner(cleanerId) });
  const list = reviews.data ?? [];

  return (
    <section className="rounded-xl border border-border bg-card p-6" aria-labelledby="reviews-heading">
      <h2 id="reviews-heading" className="mb-3 font-display text-lg font-semibold">
        Reviews {list.length > 0 && `(${list.length})`}
      </h2>
      {reviews.isLoading ? (
        <StatePanel kind="loading" compact />
      ) : reviews.isError ? (
        <ErrorState error={reviews.error} onRetry={() => void reviews.refetch()} compact />
      ) : list.length === 0 ? (
        <p className="text-sm text-muted-foreground">No reviews yet. Only clients who completed a booking can leave one.</p>
      ) : (
        <ul className="divide-y divide-border">
          {list.slice(0, 10).map((review) => (
            <li key={review.id} className="py-3">
              <div className="flex items-center justify-between">
                <p className="flex items-center gap-1 text-sm font-semibold" aria-label={`${review.rating} out of 5`}>
                  <Star className="h-3.5 w-3.5 fill-current text-warning" aria-hidden="true" />
                  {review.rating}
                </p>
                <span className="text-xs text-muted-foreground">{formatDate(review.created_at)}</span>
              </div>
              {review.comment && <p className="mt-1 text-sm text-muted-foreground">{review.comment}</p>}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

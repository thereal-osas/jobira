import { Link } from "@tanstack/react-router";
import { useQueries, useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { CheckCircle2, Heart, MapPin, Star } from "lucide-react";
import { MetricGrid, PortalTitle } from "./portal-shell";
import { Button } from "@/components/ui/button";
import { ErrorState, StatePanel } from "./state-panel";
import { favoritesApi, publicProfilesApi, reviewsApi } from "@/lib/api";
import { useAuth } from "@/lib/auth-context";
import { useTheme } from "@/lib/theme";
import { formatDate } from "@/lib/trust";
import { CleanerName } from "@/components/jobira/cleaner-name";
import { BillingPortalButton } from "./billing";

export function ClientFavouritesPage() {
  const queryClient = useQueryClient();
  const favourites = useQuery({ queryKey: ["favorites"], queryFn: favoritesApi.listMine });
  const list = favourites.data ?? [];
  const profiles = useQueries({
    queries: list.map((f) => ({ queryKey: ["public-profile", f.cleaner_id], queryFn: () => publicProfilesApi.get(f.cleaner_id), retry: false })),
  });

  const remove = useMutation({
    mutationFn: (cleanerId: number) => favoritesApi.remove(cleanerId),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["favorites"] });
      void queryClient.invalidateQueries({ queryKey: ["cleaning-team"] });
    },
  });

  return (
    <>
      <PortalTitle
        title="Favourites"
        description="Cleaners you've saved, so you can find and invite them again quickly."
        action={
          <Button variant="outline" asChild>
            <Link to="/professionals">Find professionals</Link>
          </Button>
        }
      />
      {favourites.isLoading ? (
        <StatePanel kind="loading" title="Loading your favourites…" />
      ) : favourites.isError ? (
        <ErrorState error={favourites.error} onRetry={() => void favourites.refetch()} />
      ) : list.length === 0 ? (
        <StatePanel kind="empty" title="No favourites yet" message="Open a cleaner's profile and choose “Add to favourites” to save them here." />
      ) : (
        <ul className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          {list.map((fav, index) => {
            const profile = profiles[index]?.data;
            const name = profile?.full_name || profile?.public_code || (profiles[index]?.isLoading ? "Loading…" : "Cleaner");
            return (
              <li key={fav.id} className="dashboard-card flex flex-col p-5">
                <div className="flex items-start justify-between gap-3">
                  <div className="min-w-0">
                    <h2 className="truncate font-display font-semibold">{name}</h2>
                    <p className="mt-1 flex items-center gap-1 text-xs text-muted-foreground">
                      <MapPin className="h-3 w-3" aria-hidden="true" />
                      {profile ? [profile.city || profile.location, profile.postcode_area].filter(Boolean).join(" · ") || "Location not set" : profiles[index]?.isError ? "Profile unavailable" : "…"}
                    </p>
                  </div>
                  <Button size="icon" variant="ghost" aria-label={`Remove ${name} from favourites`} onClick={() => remove.mutate(fav.cleaner_id)} disabled={remove.isPending}>
                    <Heart className="fill-current text-violet" />
                  </Button>
                </div>
                {profile && (
                  <p className="mt-3 text-xs text-muted-foreground">
                    {profile.badge || "New on Jobira"} · {profile.jobs_completed} jobs done{profile.hourly_rate > 0 && ` · £${profile.hourly_rate}/hr`}
                  </p>
                )}
                <p className="mt-1 text-[11px] text-muted-foreground">Saved {formatDate(fav.created_at)}</p>
                <div className="mt-auto pt-4">
                  <Button size="sm" variant="outline" className="w-full" asChild>
                    <Link to="/professionals/$cleanerId" params={{ cleanerId: String(fav.cleaner_id) }}>
                      View profile
                    </Link>
                  </Button>
                </div>
              </li>
            );
          })}
        </ul>
      )}
    </>
  );
}

export function ClientReviewsPage() {
  const reviews = useQuery({ queryKey: ["reviews", "mine"], queryFn: reviewsApi.listMine });
  const list = reviews.data ?? [];
  const average = list.length > 0 ? list.reduce((sum, r) => sum + r.rating, 0) / list.length : 0;

  return (
    <>
      <PortalTitle
        title="Reviews"
        description="Reviews you've left for cleaners. You leave a review when you close out a completed booking."
        action={
          <Button asChild variant="outline">
            <Link to="/client/bookings">Go to my bookings</Link>
          </Button>
        }
      />
      {reviews.isLoading ? (
        <StatePanel kind="loading" title="Loading your reviews…" />
      ) : reviews.isError ? (
        <ErrorState error={reviews.error} onRetry={() => void reviews.refetch()} />
      ) : list.length === 0 ? (
        <StatePanel kind="empty" title="No reviews yet" message="When a booking is completed, close it out from My bookings to rate your cleaner." />
      ) : (
        <>
          <MetricGrid
            items={[
              { label: "Reviews given", value: String(list.length), note: "All time", icon: Star, tone: "orange" },
              { label: "Average rating you gave", value: average.toFixed(1), note: "Out of 5", icon: CheckCircle2 },
            ]}
          />
          <ul className="dashboard-card mt-4 divide-y divide-border">
            {list.map((review) => (
              <li key={review.id} className="p-5">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <Link to="/professionals/$cleanerId" params={{ cleanerId: String(review.cleaner_id) }} className="text-sm font-semibold text-primary hover:underline">
                    <CleanerName cleanerId={review.cleaner_id} />
                  </Link>
                  <span className="text-sm text-warning" aria-label={`${review.rating} out of 5`}>
                    ★ {review.rating}
                  </span>
                </div>
                <p className="mt-1 text-xs text-muted-foreground">
                  Booking #{review.booking_id} · {formatDate(review.created_at)}
                </p>
                {review.comment && <p className="mt-2 text-sm">{review.comment}</p>}
              </li>
            ))}
          </ul>
        </>
      )}
    </>
  );
}

// There are no endpoints yet for changing your name, email, password or
// notification preferences, so this page shows the account read-only.
export function ClientSettingsPage() {
  const { user, logout } = useAuth();
  const { theme, followsTime, toggleTheme, followTimeOfDay } = useTheme();

  return (
    <>
      <PortalTitle title="Settings" description="Your account details, appearance and billing." />
      <div className="grid gap-4 lg:grid-cols-2">
        <section className="dashboard-card p-6" aria-labelledby="account-heading">
          <h2 id="account-heading" className="font-display text-lg font-semibold">
            Account
          </h2>
          <dl className="mt-4 space-y-3 text-sm">
            <div>
              <dt className="text-xs font-semibold text-muted-foreground">Name</dt>
              <dd>{user?.full_name}</dd>
            </div>
            <div>
              <dt className="text-xs font-semibold text-muted-foreground">Email</dt>
              <dd>{user?.email}</dd>
            </div>
            <div>
              <dt className="text-xs font-semibold text-muted-foreground">Account type</dt>
              <dd className="capitalize">{user?.role}</dd>
            </div>
            {user?.created_at && (
              <div>
                <dt className="text-xs font-semibold text-muted-foreground">Member since</dt>
                <dd>{formatDate(user.created_at)}</dd>
              </div>
            )}
          </dl>
          <p className="mt-4 text-xs text-muted-foreground">
            To change your name or email, <Link to="/client/reports" className="text-primary underline-offset-2 hover:underline">contact the Jobira team</Link>.
          </p>
        </section>

        <section className="dashboard-card space-y-6 p-6" aria-labelledby="prefs-heading">
          <div>
            <h2 id="prefs-heading" className="font-display text-lg font-semibold">
              Appearance
            </h2>
            <p className="mt-1 text-xs text-muted-foreground">
              {followsTime
                ? "Jobira follows the time where you are: light during the day, dark from the evening."
                : `You've switched to ${theme} mode. Jobira goes back to following the time of day at the next sunrise or evening change.`}
            </p>
            <div className="mt-3 flex flex-wrap gap-2">
              <Button variant="outline" onClick={toggleTheme}>
                Switch to {theme === "light" ? "dark" : "light"} mode
              </Button>
              {!followsTime && (
                <Button variant="ghost" onClick={followTimeOfDay}>
                  Follow the time of day now
                </Button>
              )}
            </div>
          </div>
          <div>
            <h3 className="text-sm font-semibold">Plan & billing</h3>
            <p className="mt-1 text-xs text-muted-foreground">Manage your Jobira plan, payment method and invoices in the Stripe billing portal.</p>
            <div className="mt-3 flex flex-wrap gap-2">
              <BillingPortalButton />
              <Button asChild variant="ghost">
                <Link to="/client/payments">Plan details</Link>
              </Button>
            </div>
          </div>
          <div>
            <h3 className="text-sm font-semibold">Sign out</h3>
            <Button variant="outline" className="mt-3" onClick={logout}>
              Sign out of Jobira
            </Button>
          </div>
        </section>
      </div>
    </>
  );
}

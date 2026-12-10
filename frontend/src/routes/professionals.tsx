import { useDeferredValue, useId, useState } from "react";
import { createFileRoute, Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { BadgeCheck, MapPin } from "lucide-react";
import { PublicShell } from "@/components/jobira/shell";
import { EmptyCallout, PageIntro } from "@/components/jobira/shared";
import { selectClassName } from "@/components/jobira/dialog";
import { LeaderboardView } from "@/components/jobira/reputation";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { SearchField } from "@/components/jobira/trust";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { profilesApi, reputationApi, type CleanerProfile } from "@/lib/api";
import { useAuth } from "@/lib/auth-context";
import { CleanerCode } from "@/components/jobira/cleaner-name";

export const Route = createFileRoute("/professionals")({
  head: () => ({
    meta: [
      { title: "Find Professionals | Jobira" },
      { name: "description", content: "Find trusted cleaners, housekeepers, agents and other professionals near you, with real ratings, reliability scores and verification." },
      { property: "og:title", content: "Find Professionals | Jobira" },
      { property: "og:description", content: "Find trusted cleaners, housekeepers, agents and other professionals near you, with real ratings, reliability scores and verification." },
    ],
  }),
  component: ProfessionalsPage,
});

function initials(name: string) {
  return (
    name
      .split(/\s+/)
      .filter(Boolean)
      .slice(0, 2)
      .map((part) => part[0]?.toUpperCase())
      .join("") || "?"
  );
}

function ProfessionalsPage() {
  const { isAuthenticated } = useAuth();

  return (
    <PublicShell>
      <section className="border-b border-border bg-secondary py-14">
        <div className="page-wrap">
          <PageIntro
            kicker="Find professionals"
            title="Trusted people, ready to help."
            copy="Every rating, reliability score and badge here comes from real Jobira bookings and reviews."
          />
        </div>
      </section>

      <section className="section-pad">
        <div className="page-wrap space-y-12">
          {isAuthenticated ? (
            <ProfileDirectory />
          ) : (
            <div className="rounded-xl border border-border bg-card p-6 text-center">
              <h2 className="font-display text-xl font-semibold">Sign in to browse every professional</h2>
              <p className="mt-1 text-sm text-muted-foreground">Profiles, availability and contact options are for Jobira members. It's free to join.</p>
              <div className="mt-4 flex justify-center gap-2">
                <Button asChild>
                  <Link to="/register">Create an account</Link>
                </Button>
                <Button asChild variant="outline">
                  <Link to="/login" search={{ redirect: "/professionals" }}>
                    Sign in
                  </Link>
                </Button>
              </div>
            </div>
          )}

          <div>
            <p className="section-kicker">Leaderboard</p>
            <div className="mb-4 mt-1 flex flex-wrap items-end justify-between gap-2">
              <h2 className="font-display text-2xl font-semibold">Top professionals on Jobira</h2>
              <Link to="/reputation" className="text-sm font-semibold text-primary underline-offset-2 hover:underline">
                How reputation works
              </Link>
            </div>
            <LeaderboardView queryKey="public-leaderboard" fetcher={reputationApi.leaderboard} profileLinks={isAuthenticated} />
          </div>
        </div>
      </section>

      <EmptyCallout
        title="Need to hire for a specific job?"
        copy="Post your requirements in a few minutes and receive proposals from professionals near you."
        to="/post-job"
        action="Post a job"
      />
    </PublicShell>
  );
}

function ProfileDirectory() {
  const verifiedId = useId();
  const [nameOrCode, setNameOrCode] = useState("");
  const [city, setCity] = useState("");
  const [postcodeArea, setPostcodeArea] = useState("");
  const [service, setService] = useState("");
  const [maxRate, setMaxRate] = useState("");
  const [verified, setVerified] = useState("");

  const filters = {
    q: useDeferredValue(nameOrCode.trim()),
    city: useDeferredValue(city.trim()),
    postcode_area: useDeferredValue(postcodeArea.trim().toUpperCase()),
    services_offered: useDeferredValue(service.trim()),
    max_hourly_rate: useDeferredValue(maxRate.trim()),
    is_verified: verified,
  };

  const profiles = useQuery({ queryKey: ["profiles", "search", filters], queryFn: () => profilesApi.search(filters) });
  const list = profiles.data ?? [];
  const hasFilters = Object.values(filters).some(Boolean);

  return (
    <div>
      <p className="section-kicker">Browse</p>
      <h2 className="mb-4 mt-1 font-display text-2xl font-semibold">Professionals on Jobira</h2>

      <div className="grid gap-3 rounded-xl border border-border bg-card p-3 sm:grid-cols-2 lg:grid-cols-6">
        <SearchField label="Name or Jobira ID" value={nameOrCode} onChange={setNameOrCode} placeholder="Name or ID, e.g. JB-7KQ4M" />
        <SearchField label="City" value={city} onChange={setCity} placeholder="City (exact)" />
        <SearchField label="Postcode area" value={postcodeArea} onChange={setPostcodeArea} placeholder="Postcode area, e.g. M1" />
        <SearchField label="Service" value={service} onChange={setService} placeholder="Service, e.g. housekeeping" />
        <label className="block">
          <span className="sr-only">Maximum hourly rate</span>
          <Input type="number" min={0} inputMode="numeric" value={maxRate} onChange={(e) => setMaxRate(e.target.value)} placeholder="Max £ per hour" />
        </label>
        <div>
          <label htmlFor={verifiedId} className="sr-only">
            Verification
          </label>
          <select id={verifiedId} className={selectClassName} value={verified} onChange={(e) => setVerified(e.target.value)}>
            <option value="">Verified or not</option>
            <option value="true">Verified only</option>
          </select>
        </div>
      </div>

      <div className="mt-4">
        {profiles.isLoading ? (
          <StatePanel kind="loading" title="Finding professionals…" />
        ) : profiles.isError ? (
          <ErrorState error={profiles.error} onRetry={() => void profiles.refetch()} />
        ) : list.length === 0 ? (
          <StatePanel
            kind="empty"
            title={hasFilters ? "No professionals match these filters" : "No profiles yet"}
            message={hasFilters ? "Try a nearby city or remove a filter." : "Professionals appear here once they've set up a profile."}
          />
        ) : (
          <ul className="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
            {list.map((profile) => (
              <ProfileCard key={profile.user_id} profile={profile} />
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}

function ProfileCard({ profile }: { profile: CleanerProfile }) {
  const name = profile.full_name || profile.public_code || "Professional";
  const services = profile.services_offered
    .split(",")
    .map((s) => s.trim())
    .filter(Boolean);
  const place = [profile.city || profile.location, profile.postcode_area].filter(Boolean).join(" · ");

  return (
    <li className="flex flex-col rounded-xl border border-border bg-card p-5 shadow-sm transition-colors hover:border-primary/50">
      <div className="flex items-start gap-3">
        <span className="flex h-12 w-12 shrink-0 items-center justify-center rounded-full bg-soft-green font-display font-semibold text-secondary-foreground" aria-hidden="true">
          {initials(name)}
        </span>
        <div className="min-w-0">
          <h3 className="flex items-center gap-1 font-display font-semibold">
            <span className="truncate">{name}</span>
            {profile.is_verified && <BadgeCheck className="h-4 w-4 shrink-0 text-brand-leaf" aria-label="Verified" />}
          </h3>
          <p className="flex flex-wrap items-center gap-1.5 text-xs text-muted-foreground">
            {profile.badge || "New on Jobira"}
            <CleanerCode code={profile.public_code} />
          </p>
          {place && (
            <p className="mt-0.5 flex items-center gap-1 text-xs text-muted-foreground">
              <MapPin className="h-3 w-3" aria-hidden="true" /> {place}
            </p>
          )}
        </div>
      </div>

      {profile.bio && <p className="mt-3 line-clamp-3 text-sm text-muted-foreground">{profile.bio}</p>}

      {services.length > 0 && (
        <ul className="mt-3 flex flex-wrap gap-1.5" aria-label="Services">
          {services.slice(0, 4).map((s) => (
            <li key={s} className="rounded-md border border-border bg-muted/60 px-2 py-0.5 text-xs text-muted-foreground">
              {s}
            </li>
          ))}
        </ul>
      )}

      <dl className="mt-4 grid grid-cols-3 gap-2 border-t border-border pt-3 text-center text-xs">
        <div>
          <dt className="text-muted-foreground">Rate</dt>
          <dd className="font-semibold">{profile.hourly_rate > 0 ? `£${profile.hourly_rate}/hr` : "Ask"}</dd>
        </div>
        <div>
          <dt className="text-muted-foreground">Jobs done</dt>
          <dd className="font-semibold">{profile.jobs_completed}</dd>
        </div>
        <div>
          <dt className="text-muted-foreground">Experience</dt>
          <dd className="font-semibold">{profile.years_experience > 0 ? `${profile.years_experience} yrs` : "—"}</dd>
        </div>
      </dl>

      <Button asChild size="sm" variant="outline" className="mt-4">
        <Link to="/professionals/$cleanerId" params={{ cleanerId: String(profile.user_id) }}>
          View profile
        </Link>
      </Button>
    </li>
  );
}

import { useState, type ReactNode } from "react";
import { createFileRoute } from "@tanstack/react-router";
import { useQuery, useMutation, useQueryClient, type UseQueryResult } from "@tanstack/react-query";
import { CheckCircle2, Circle, Clock3, Loader2, Save, ShieldCheck, Sparkles, UserCheck } from "lucide-react";
import { useAuth } from "@/lib/auth-context";
import {
  AVAILABILITY_STATUSES,
  profilesApi,
  type AvailabilityStatus,
  type CleanerProfile,
  type ProfileRequest,
  type ProfileStrength,
} from "@/lib/api";
import { errorMessage, isApiErrorStatus } from "@/lib/api-errors";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { NumberInput } from "@/components/ui/number-input";
import { Textarea } from "@/components/ui/textarea";
import { cn } from "@/lib/utils";
import { CleanerCode, MyJobiraId } from "@/components/jobira/cleaner-name";

export const Route = createFileRoute("/cleaner/profile")({
  head: () => ({
    meta: [
      { title: "Profile & Rates | Jobira" },
      { name: "description", content: "Customize your professional cleaning profile, hourly rates, and services." },
    ],
  }),
  component: CleanerProfilePage,
});

const serviceOptions = [
  "General Domestic Clean",
  "Deep Clean",
  "End of Tenancy",
  "Commercial Office",
  "Oven & Appliance Cleaning",
  "Carpet & Upholstery",
  "Window Cleaning",
  "Airbnb Turnover",
  // Jobira isn't only for cleaners.
  "Housekeeping",
  "Laundry & Ironing",
  "Estate & Letting Agent",
  "Property Management",
  "Handyman & Repairs",
  "Gardening",
  "Home Help & Care",
  "Childcare & Nanny",
];

const availabilityLabels: Record<AvailabilityStatus, string> = {
  available_immediately: "Available immediately",
  full_time: "Full time",
  "part-time": "Part time",
  weekdays_only: "Weekdays only",
  weekends_only: "Weekends only",
  evening_only: "Evenings only",
  not_available: "Not available",
};

const verificationLabels: Record<string, { label: string; tone: string }> = {
  verified: { label: "Verified", tone: "bg-soft-green text-brand-leaf" },
  pending: { label: "Pending review", tone: "bg-warning/15 text-warning" },
  rejected: { label: "Not verified", tone: "bg-destructive/10 text-destructive" },
};

// The backend fills these in when a field is left blank on update.
const serverPlaceholders = new Set(["unknown"]);

function fromServer(value: string | undefined): string {
  return value && !serverPlaceholders.has(value) ? value : "";
}

function parseServices(value: string | undefined): string[] {
  return (value ?? "")
    .split(",")
    .map((s) => s.trim())
    .filter(Boolean);
}

function isAvailabilityStatus(value: string | undefined): value is AvailabilityStatus {
  return (AVAILABILITY_STATUSES as readonly string[]).includes(value ?? "");
}

function CleanerProfilePage() {
  const profileQuery = useQuery({
    queryKey: ["cleaner-profile-me"],
    queryFn: () => profilesApi.getMine(),
    retry: (count, error) => !isApiErrorStatus(error, 404) && count < 2,
  });

  const hasNoProfile = isApiErrorStatus(profileQuery.error, 404);

  if (profileQuery.isLoading) {
    return (
      <div className="p-4 sm:p-6 lg:p-8">
        <StatePanel kind="loading" title="Loading your profile…" />
      </div>
    );
  }

  if (profileQuery.isError && !hasNoProfile) {
    return (
      <div className="p-4 sm:p-6 lg:p-8">
        <ErrorState error={profileQuery.error} onRetry={() => void profileQuery.refetch()} />
      </div>
    );
  }

  const profile = hasNoProfile ? undefined : profileQuery.data;

  return (
    <div className="space-y-6 p-4 sm:p-6 lg:p-8">
      {/* Remount the form when the profile record changes so its fields reset from the server copy. */}
      <ProfileForm key={profile ? `${profile.id}-${profile.updated_at}` : "new"} profile={profile} />
      {profile && <JobHistory />}
    </div>
  );
}

function ProfileForm({ profile }: { profile?: CleanerProfile }) {
  const { user } = useAuth();
  const queryClient = useQueryClient();
  const isNew = !profile;

  const [bio, setBio] = useState(profile?.bio ?? "");
  const [location, setLocation] = useState(profile?.location ?? "");
  const [city, setCity] = useState(fromServer(profile?.city));
  const [region, setRegion] = useState(fromServer(profile?.region));
  const [postcodeArea, setPostcodeArea] = useState(fromServer(profile?.postcode_area));
  const [country, setCountry] = useState(profile?.country || "UK");
  const [hourlyRate, setHourlyRate] = useState(profile?.hourly_rate ?? 0);
  const [travelRadius, setTravelRadius] = useState(profile?.travel_radius_miles || 10);
  const [experienceYears, setExperienceYears] = useState(profile?.years_experience ?? 0);
  const [services, setServices] = useState<string[]>(parseServices(profile?.services_offered));
  const [formError, setFormError] = useState<string | null>(null);
  const [saveSuccess, setSaveSuccess] = useState<string | null>(null);

  const availabilityStatus: AvailabilityStatus = isAvailabilityStatus(profile?.availability_status)
    ? profile.availability_status
    : "available_immediately";

  const strengthQuery = useQuery({
    queryKey: ["cleaner-profile-strength"],
    queryFn: () => profilesApi.getStrength(),
    enabled: !isNew,
  });

  const saveMutation = useMutation({
    mutationFn: (data: ProfileRequest) => (isNew ? profilesApi.create(data) : profilesApi.update(data)),
    onMutate: () => {
      setFormError(null);
      setSaveSuccess(null);
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["cleaner-profile-me"] });
      void queryClient.invalidateQueries({ queryKey: ["cleaner-profile-strength"] });
      setSaveSuccess(isNew ? "Profile created." : "Profile saved.");
    },
    onError: (err) => setFormError(errorMessage(err, "Could not save your profile.")),
  });

  const availabilityMutation = useMutation({
    mutationFn: (status: AvailabilityStatus) => profilesApi.updateAvailabilityStatus(status),
    onSuccess: (updated) => {
      queryClient.setQueryData(["cleaner-profile-me"], updated);
      void queryClient.invalidateQueries({ queryKey: ["cleaner-profile-strength"] });
    },
    onError: (err) => setFormError(errorMessage(err, "Could not update availability.")),
  });

  const toggleService = (service: string) => {
    setServices((prev) => (prev.includes(service) ? prev.filter((s) => s !== service) : [...prev, service]));
  };

  const handleSave = () => {
    if (!bio.trim() || !location.trim() || services.length === 0) {
      setFormError("Bio, base location and at least one service are required.");
      return;
    }

    saveMutation.mutate({
      bio: bio.trim(),
      location: location.trim(),
      country: country.trim(),
      city: city.trim(),
      region: region.trim(),
      postcode_area: postcodeArea.trim().toUpperCase(),
      availability_status: availabilityStatus,
      travel_radius_miles: travelRadius,
      years_experience: Math.max(0, Math.round(experienceYears)),
      hourly_rate: Math.max(0, Math.round(hourlyRate)),
      services_offered: services.join(", "),
    });
  };

  // Keep services the cleaner saved earlier even if they're not in today's option list.
  const allServiceOptions = [...serviceOptions, ...services.filter((s) => !serviceOptions.includes(s))];
  const verification = verificationLabels[profile?.verification_status ?? ""] ?? verificationLabels.pending;

  return (
    <>
      <div className="flex flex-col gap-4 rounded-xl border border-border bg-card p-6 shadow-sm md:flex-row md:items-center md:justify-between">
        <div>
          <div className="flex items-center gap-2">
            <h1 className="font-display text-2xl font-bold tracking-tight text-foreground sm:text-3xl">Profile & Rates</h1>
            <span className="inline-flex items-center gap-1 rounded-full bg-primary/10 px-2.5 py-0.5 text-xs font-semibold text-primary">
              <UserCheck className="h-3.5 w-3.5" />
              Public Pro Card
            </span>
          </div>
          <p className="mt-1 text-sm text-muted-foreground">
            {isNew
              ? "Create your profile so clients can find you and you can apply for jobs."
              : "Control what clients see when browsing professionals or viewing your proposals."}
          </p>
          {user && (
            <p className="mt-1 text-xs text-muted-foreground">
              Your Jobira user ID is <strong className="text-foreground">{user.id}</strong>. A cleaning company needs it to add you to its team.
            </p>
          )}
        </div>

        <Button onClick={handleSave} disabled={saveMutation.isPending}>
          {saveMutation.isPending ? <Loader2 className="h-4 w-4 animate-spin" /> : <Save className="h-4 w-4" />}
          {isNew ? "Create profile" : "Save changes"}
        </Button>
      </div>

      {saveSuccess && (
        <div role="status" className="flex items-center gap-2 rounded-lg border border-primary/20 bg-primary/10 p-4 text-sm font-medium text-primary">
          <CheckCircle2 className="h-4 w-4 shrink-0" />
          <span>{saveSuccess}</span>
        </div>
      )}

      {formError && (
        <div role="alert" className="rounded-lg border border-destructive/30 bg-destructive/10 p-4 text-sm font-medium text-destructive">
          {formError}
        </div>
      )}

      {!isNew && <StrengthChecklist query={strengthQuery} />}

      <div className="grid gap-6 lg:grid-cols-3">
        <div className="space-y-6 lg:col-span-2">
          <section className="rounded-xl border border-border bg-card p-6 shadow-sm" aria-labelledby="profile-overview">
            <h2 id="profile-overview" className="font-display text-base font-semibold">Public overview</h2>

            <div className="mt-4 space-y-4">
              <Field label="Full name" htmlFor="profile-name" hint="Change your name in account settings.">
                <Input id="profile-name" className="bg-muted/40" value={user?.full_name ?? ""} disabled />
              </Field>

              {user?.public_code && <MyJobiraId code={user.public_code} />}

              <Field label="Bio" htmlFor="profile-bio" required>
                <Textarea
                  id="profile-bio"
                  className="min-h-[120px] text-xs leading-relaxed"
                  value={bio}
                  onChange={(e) => setBio(e.target.value)}
                  placeholder="Introduce yourself to prospective clients…"
                />
              </Field>

              <Field label="Years of experience" htmlFor="profile-experience">
                <NumberInput
                  id="profile-experience"
                  min={0}
                  max={60}
                  className="text-xs"
                  value={experienceYears}
                  onValueChange={setExperienceYears}
                />
              </Field>
            </div>
          </section>

          <section className="rounded-xl border border-border bg-card p-6 shadow-sm" aria-labelledby="profile-location">
            <h2 id="profile-location" className="font-display text-base font-semibold">Location & coverage</h2>
            <p className="text-xs text-muted-foreground">
              Your postcode area is used to work out distance to jobs. Without it, you won't appear in radius matching.
            </p>

            <div className="mt-4 grid gap-4 sm:grid-cols-2">
              <Field label="Base location" htmlFor="profile-location-input" required>
                <Input
                  id="profile-location-input"
                  className="text-xs"
                  value={location}
                  onChange={(e) => setLocation(e.target.value)}
                  placeholder="e.g. Islington, London"
                />
              </Field>
              <Field label="Postcode area" htmlFor="profile-postcode" hint="Outward code or full postcode, e.g. N1 or N1 9GU.">
                <Input
                  id="profile-postcode"
                  className="text-xs uppercase"
                  value={postcodeArea}
                  onChange={(e) => setPostcodeArea(e.target.value)}
                  placeholder="e.g. N1"
                />
              </Field>
              <Field label="City" htmlFor="profile-city">
                <Input id="profile-city" className="text-xs" value={city} onChange={(e) => setCity(e.target.value)} />
              </Field>
              <Field label="Region" htmlFor="profile-region">
                <Input
                  id="profile-region"
                  className="text-xs"
                  value={region}
                  onChange={(e) => setRegion(e.target.value)}
                  placeholder="e.g. Greater London"
                />
              </Field>
              <Field label="Country" htmlFor="profile-country">
                <Input id="profile-country" className="text-xs" value={country} onChange={(e) => setCountry(e.target.value)} />
              </Field>
              <Field label="Travel radius" htmlFor="profile-radius">
                <select
                  id="profile-radius"
                  className="h-10 w-full rounded-md border border-input bg-background px-3 text-xs outline-none focus:ring-2 focus:ring-ring"
                  value={travelRadius}
                  onChange={(e) => setTravelRadius(Number(e.target.value))}
                >
                  {[5, 10, 15, 25, 50].map((miles) => (
                    <option key={miles} value={miles}>
                      {miles} miles
                    </option>
                  ))}
                </select>
              </Field>
            </div>
          </section>

          <section className="rounded-xl border border-border bg-card p-6 shadow-sm" aria-labelledby="profile-rates">
            <h2 id="profile-rates" className="font-display text-base font-semibold">Rates</h2>
            <div className="mt-4 max-w-xs">
              <Field label="Hourly rate (£, whole pounds)" htmlFor="profile-rate">
                <div className="relative">
                  <span className="absolute left-3 top-2.5 text-xs font-bold text-muted-foreground">£</span>
                  <NumberInput
                    id="profile-rate"
                    min={0}
                    step={1}
                    className="pl-7 text-xs font-bold"
                    value={hourlyRate}
                    onValueChange={setHourlyRate}
                  />
                </div>
              </Field>
            </div>
          </section>

          <section className="rounded-xl border border-border bg-card p-6 shadow-sm" aria-labelledby="profile-services">
            <h2 id="profile-services" className="font-display text-base font-semibold">
              Services <span className="text-destructive">*</span>
            </h2>
            <p className="text-xs text-muted-foreground">Select every service you provide. Clients use these to filter.</p>

            <div className="mt-4 flex flex-wrap gap-2" role="group" aria-labelledby="profile-services">
              {allServiceOptions.map((service) => {
                const isSelected = services.includes(service);
                return (
                  <button
                    key={service}
                    type="button"
                    aria-pressed={isSelected}
                    onClick={() => toggleService(service)}
                    className={cn(
                      "rounded-lg border px-3 py-2 text-xs font-semibold transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                      isSelected
                        ? "border-primary bg-primary text-primary-foreground"
                        : "border-border bg-card text-muted-foreground hover:bg-secondary hover:text-foreground",
                    )}
                  >
                    {isSelected ? "✓ " : "+ "}
                    {service}
                  </button>
                );
              })}
            </div>
          </section>
        </div>

        <div className="space-y-6">
          {!isNew && (
            <section className="rounded-xl border border-border bg-card p-6 shadow-sm" aria-labelledby="profile-availability">
              <h2 id="profile-availability" className="font-display text-base font-semibold">Availability status</h2>
              <p className="text-xs text-muted-foreground">Saved immediately. Shown to clients on your profile.</p>
              <div className="mt-4 flex items-center gap-2">
                <select
                  aria-labelledby="profile-availability"
                  className="h-10 w-full rounded-md border border-input bg-background px-3 text-xs outline-none focus:ring-2 focus:ring-ring"
                  value={availabilityStatus}
                  disabled={availabilityMutation.isPending}
                  onChange={(e) => availabilityMutation.mutate(e.target.value as AvailabilityStatus)}
                >
                  {AVAILABILITY_STATUSES.map((status) => (
                    <option key={status} value={status}>
                      {availabilityLabels[status]}
                    </option>
                  ))}
                </select>
                {availabilityMutation.isPending && <Loader2 className="h-4 w-4 animate-spin text-muted-foreground" />}
              </div>
            </section>
          )}

          {!isNew && (
            <section className="rounded-xl border border-border bg-card p-6 shadow-sm" aria-labelledby="profile-verification">
              <h2 id="profile-verification" className="font-display text-base font-semibold">Verification</h2>
              <div className="mt-4 flex items-start justify-between gap-3 rounded-xl border border-border p-4">
                <div className="flex items-start gap-3">
                  <div className="rounded-lg bg-primary/10 p-2 text-primary">
                    <ShieldCheck className="h-5 w-5" />
                  </div>
                  <div>
                    <p className="text-xs font-bold text-foreground">Profile verification</p>
                    <p className="text-[11px] text-muted-foreground">Reviewed by the Jobira team.</p>
                  </div>
                </div>
                <span className={cn("rounded-full px-2 py-0.5 text-[10px] font-bold uppercase", verification.tone)}>
                  {verification.label}
                </span>
              </div>
            </section>
          )}

          <section className="rounded-xl border border-border bg-card p-6 shadow-sm" aria-labelledby="profile-preview">
            <h2 id="profile-preview" className="font-display text-base font-semibold">Preview</h2>
            <p className="text-xs text-muted-foreground">How clients see your listing</p>

            <div className="mt-4 rounded-xl border border-border p-4 shadow-sm">
              <div className="flex items-center gap-3">
                <div className="flex h-11 w-11 items-center justify-center rounded-full bg-secondary font-display text-sm font-bold text-foreground">
                  {(user?.full_name ?? "").slice(0, 2).toUpperCase()}
                </div>
                <div className="min-w-0">
                  <p className="flex items-center gap-1.5 text-sm font-bold">
                    <span className="truncate">{user?.full_name}</span>
                    <CleanerCode code={user?.public_code} />
                  </p>
                  <p className="truncate text-[11px] text-muted-foreground">{location || "Location not set"}</p>
                </div>
              </div>
              {services.length > 0 && (
                <p className="mt-3 text-[11px] text-muted-foreground">{services.join(" · ")}</p>
              )}
              <div className="mt-3 flex items-center justify-between border-t border-border pt-3">
                <span className="text-xs text-muted-foreground">Rate</span>
                <span className="font-display text-base font-bold text-primary">
                  {hourlyRate > 0 ? `£${Math.round(hourlyRate)}/hr` : "Not set"}
                </span>
              </div>
            </div>
          </section>
        </div>
      </div>
    </>
  );
}

function Field({
  label,
  htmlFor,
  hint,
  required,
  children,
}: {
  label: string;
  htmlFor: string;
  hint?: string;
  required?: boolean;
  children: ReactNode;
}) {
  return (
    <div>
      <label htmlFor={htmlFor} className="text-xs font-semibold text-muted-foreground">
        {label}
        {required && <span className="text-destructive"> *</span>}
      </label>
      <div className="mt-1.5">{children}</div>
      {hint && <p className="mt-1 text-[11px] text-muted-foreground">{hint}</p>}
    </div>
  );
}

function StrengthChecklist({ query }: { query: UseQueryResult<ProfileStrength> }) {
  if (query.isLoading) return <StatePanel kind="loading" compact title="Checking profile strength…" />;
  if (query.isError) return <ErrorState compact error={query.error} onRetry={() => void query.refetch()} />;

  const strength = query.data;
  if (!strength) return null;

  return (
    <section className="rounded-xl border border-primary/20 bg-gradient-to-r from-primary/5 via-card to-background p-6 shadow-sm" aria-labelledby="profile-strength">
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-2">
          <Sparkles className="h-4 w-4 text-primary" />
          <h2 id="profile-strength" className="text-sm font-bold uppercase tracking-wider text-foreground">
            Profile strength
          </h2>
        </div>
        <span className="font-display text-base font-bold text-primary">{strength.percentage}%</span>
      </div>

      <div
        className="mt-3 h-2.5 w-full overflow-hidden rounded-full bg-secondary"
        role="progressbar"
        aria-valuenow={strength.percentage}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-labelledby="profile-strength"
      >
        <div className="h-full bg-gradient-to-r from-primary to-emerald-500 transition-all duration-700" style={{ width: `${strength.percentage}%` }} />
      </div>

      <p className="mt-2 text-xs text-muted-foreground">
        {strength.completed_items} of {strength.total_items} complete
        {!strength.is_complete && strength.next_action && <> · Next: {strength.next_action}</>}
      </p>

      {strength.items.length > 0 && (
        <ul className="mt-4 grid gap-2 border-t border-border pt-3 sm:grid-cols-2">
          {strength.items.map((item) => (
            <li key={item.code} className="flex items-center gap-2 text-xs">
              {item.completed ? (
                <CheckCircle2 className="h-4 w-4 shrink-0 text-brand-leaf" aria-hidden="true" />
              ) : (
                <Circle className="h-4 w-4 shrink-0 text-muted-foreground" aria-hidden="true" />
              )}
              <span className={item.completed ? "text-foreground" : "text-muted-foreground"}>{item.label}</span>
              <span className="sr-only">{item.completed ? "(done)" : "(to do)"}</span>
              <span className="ml-auto text-[10px] font-semibold text-muted-foreground">+{item.points}</span>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

const historyFilters = [
  { value: "all", label: "All" },
  { value: "completed", label: "Completed" },
  { value: "cancelled", label: "Cancelled" },
] as const;

function JobHistory() {
  const [filter, setFilter] = useState<(typeof historyFilters)[number]["value"]>("all");

  const historyQuery = useQuery({
    queryKey: ["cleaner-profile-history", filter],
    queryFn: () => profilesApi.getHistory(filter),
  });

  return (
    <section className="rounded-xl border border-border bg-card p-6 shadow-sm" aria-labelledby="profile-history">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <h2 id="profile-history" className="font-display text-base font-semibold">Job history</h2>
        <div className="flex gap-1" role="tablist" aria-label="Filter job history">
          {historyFilters.map((option) => (
            <button
              key={option.value}
              type="button"
              role="tab"
              aria-selected={filter === option.value}
              onClick={() => setFilter(option.value)}
              className={cn(
                "rounded-md px-3 py-1.5 text-xs font-semibold transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                filter === option.value ? "bg-secondary text-foreground" : "text-muted-foreground hover:text-foreground",
              )}
            >
              {option.label}
            </button>
          ))}
        </div>
      </div>

      <div className="mt-4">
        {historyQuery.isLoading ? (
          <StatePanel kind="loading" compact />
        ) : historyQuery.isError ? (
          <ErrorState compact error={historyQuery.error} onRetry={() => void historyQuery.refetch()} />
        ) : !historyQuery.data?.length ? (
          <StatePanel kind="empty" compact title="No jobs yet" message="Jobs you apply for will show up here." />
        ) : (
          <ul className="divide-y divide-border">
            {historyQuery.data.map((item) => (
              <li key={item.application_id} className="flex flex-col gap-1 py-3 sm:flex-row sm:items-center sm:justify-between">
                <div className="min-w-0">
                  <p className="truncate text-sm font-semibold">{item.job_title || `Job #${item.job_id}`}</p>
                  <p className="text-[11px] text-muted-foreground">
                    {item.location} · <Clock3 className="inline h-3 w-3" aria-hidden="true" />{" "}
                    {new Date(item.created_at).toLocaleDateString("en-GB")}
                  </p>
                </div>
                <span className="w-fit rounded-full bg-secondary px-2 py-0.5 text-[10px] font-bold uppercase text-muted-foreground">
                  {item.status.replaceAll("_", " ")}
                </span>
              </li>
            ))}
          </ul>
        )}
      </div>
    </section>
  );
}

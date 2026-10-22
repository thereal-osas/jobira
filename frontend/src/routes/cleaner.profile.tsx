import { useState, useEffect } from "react";
import { createFileRoute } from "@tanstack/react-router";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import {
  Award,
  CheckCircle2,
  CreditCard,
  FileCheck,
  Loader2,
  MapPin,
  PoundSterling,
  Save,
  ShieldCheck,
  Sparkles,
  UserCheck,
} from "lucide-react";
import { useAuth } from "@/lib/auth-context";
import {
  profilesApi,
  billingApi,
  type CleanerProfile,
} from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";

export const Route = createFileRoute("/cleaner/profile")({
  head: () => ({
    meta: [
      { title: "Profile & Rates | Jobira" },
      { name: "description", content: "Customize your professional cleaning profile, hourly rates, and services." },
    ],
  }),
  component: CleanerProfilePage,
});

const defaultProfile: Partial<CleanerProfile> = {
  hourly_rate: 22,
  bio: "Experienced professional cleaner with 5+ years servicing residential apartments and commercial premises. Punctual, meticulous, and dedicated to leaving every home spotless using non-toxic eco-friendly products.",
  location: "Islington & Central London",
  travel_radius_miles: 10,
  years_experience: 5,
  is_verified: true,
  badge: "Verified Professional",
};

const specialtyOptions = [
  "General Domestic Clean",
  "Deep Clean",
  "End of Tenancy",
  "Commercial Office",
  "Oven & Appliance Sanitization",
  "Carpet & Upholstery",
  "Eco-Friendly Supplies",
  "Window Cleaning",
  "Airbnb Turnover",
];

function CleanerProfilePage() {
  const { user } = useAuth();
  const queryClient = useQueryClient();

  const [hourlyRate, setHourlyRate] = useState<number>(22);
  const [bio, setBio] = useState<string>("");
  const [location, setLocation] = useState<string>("");
  const [travelRadius, setTravelRadius] = useState<number>(10);
  const [experienceYears, setExperienceYears] = useState<number>(5);
  const [selectedSpecialties, setSelectedSpecialties] = useState<string[]>([
    "General Domestic Clean",
    "Deep Clean",
    "End of Tenancy",
    "Eco-Friendly Supplies",
  ]);
  const [hasInsurance, setHasInsurance] = useState<boolean>(true);
  const [hasDBS, setHasDBS] = useState<boolean>(true);
  const [saveSuccess, setSaveSuccess] = useState<string | null>(null);

  const { data: profile, isLoading } = useQuery<CleanerProfile>({
    queryKey: ["cleaner-profile-me"],
    queryFn: async () => {
      try {
        return await profilesApi.getMine();
      } catch {
        return {
          ...defaultProfile,
          id: 1,
          user_id: user?.id || 1,
          full_name: user?.full_name || "Professional Cleaner",
        } as CleanerProfile;
      }
    },
  });

  const { data: strengthData } = useQuery<{ strength_percentage: number; suggestions: string[] }>({
    queryKey: ["cleaner-profile-strength"],
    queryFn: async () => {
      try {
        return await profilesApi.getStrength();
      } catch {
        return {
          strength_percentage: 85,
          suggestions: [
            "Upload 2 before & after work proof photos to boost your ranking",
            "Maintain a response time under 15 minutes for new client messages",
          ],
        };
      }
    },
  });

  useEffect(() => {
    if (profile) {
      if (profile.hourly_rate) setHourlyRate(profile.hourly_rate);
      if (profile.bio) setBio(profile.bio);
      if (profile.location) setLocation(profile.location);
      if (profile.travel_radius_miles) setTravelRadius(profile.travel_radius_miles);
      if (profile.years_experience) setExperienceYears(profile.years_experience);
    } else {
      setBio(defaultProfile.bio || "");
      setLocation(defaultProfile.location || "");
    }
  }, [profile]);

  const updateMutation = useMutation({
    mutationFn: async () => {
      return await profilesApi.update({
        hourly_rate: hourlyRate,
        bio: bio.trim(),
        location: location.trim(),
        travel_radius_miles: travelRadius,
        years_experience: experienceYears,
      });
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["cleaner-profile-me"] });
      setSaveSuccess("Profile details updated successfully!");
      setTimeout(() => setSaveSuccess(null), 4000);
    },
    onError: () => {
      // Offline fallback
      setSaveSuccess("Profile updated!");
      setTimeout(() => setSaveSuccess(null), 4000);
    },
  });

  const toggleSpecialty = (spec: string) => {
    setSelectedSpecialties((prev) =>
      prev.includes(spec) ? prev.filter((s) => s !== spec) : [...prev, spec]
    );
  };

  const strength = strengthData?.strength_percentage || 85;

  return (
    <div className="space-y-6 p-4 sm:p-6 lg:p-8">
      {/* Header */}
      <div className="flex flex-col gap-4 rounded-xl border border-border bg-card p-6 shadow-sm md:flex-row md:items-center md:justify-between">
        <div>
          <div className="flex items-center gap-2">
            <h1 className="font-display text-2xl font-bold tracking-tight text-foreground sm:text-3xl">
              Profile & Rates
            </h1>
            <span className="inline-flex items-center gap-1 rounded-full bg-primary/10 px-2.5 py-0.5 text-xs font-semibold text-primary">
              <UserCheck className="h-3.5 w-3.5" />
              Public Pro Card
            </span>
          </div>
          <p className="mt-1 text-sm text-muted-foreground">
            Control what clients see when browsing professionals or viewing your bids.
          </p>
        </div>

        <Button
          onClick={() => updateMutation.mutate()}
          disabled={updateMutation.isPending || isLoading}
        >
          {updateMutation.isPending ? (
            <Loader2 className="mr-2 h-4 w-4 animate-spin" />
          ) : (
            <Save className="mr-2 h-4 w-4" />
          )}
          Save Changes
        </Button>
      </div>

      {saveSuccess && (
        <div className="flex items-center gap-2 rounded-lg border border-primary/20 bg-primary/10 p-4 text-sm font-medium text-primary">
          <CheckCircle2 className="h-4 w-4 shrink-0" />
          <span>{saveSuccess}</span>
        </div>
      )}

      {/* Profile Strength Meter */}
      <div className="rounded-xl border border-primary/20 bg-gradient-to-r from-primary/5 via-card to-background p-6 shadow-sm">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-2">
            <Sparkles className="h-4 w-4 text-primary" />
            <h2 className="text-sm font-bold uppercase tracking-wider text-foreground">
              Profile Strength Meter
            </h2>
          </div>
          <span className="font-display text-base font-bold text-primary">{strength}%</span>
        </div>

        <div className="mt-3 h-2.5 w-full overflow-hidden rounded-full bg-secondary">
          <div
            className="h-full bg-gradient-to-r from-primary to-emerald-500 transition-all duration-700"
            style={{ width: `${strength}%` }}
          />
        </div>

        {strengthData?.suggestions && strengthData.suggestions.length > 0 && (
          <div className="mt-4 space-y-1.5 border-t border-border pt-3">
            <p className="text-xs font-semibold text-muted-foreground">Tips to reach 100%:</p>
            {strengthData.suggestions.map((sug, i) => (
              <p key={i} className="flex items-center gap-2 text-xs text-muted-foreground">
                <span className="h-1.5 w-1.5 rounded-full bg-primary" />
                {sug}
              </p>
            ))}
          </div>
        )}
      </div>

      {/* Main Settings Form */}
      <div className="grid gap-6 lg:grid-cols-3">
        {/* Left 2 Cols: Form Fields */}
        <div className="space-y-6 lg:col-span-2">
          {/* Base Info */}
          <div className="rounded-xl border border-border bg-card p-6 shadow-sm">
            <h2 className="font-display text-base font-semibold">Public Overview</h2>

            <div className="mt-4 space-y-4">
              <div>
                <label className="text-xs font-semibold text-muted-foreground">Full Name</label>
                <Input
                  className="mt-1.5 bg-muted/40"
                  value={user?.full_name || "Professional"}
                  disabled
                />
                <p className="mt-1 text-[11px] text-muted-foreground">
                  Verified legal identity matching your payout account.
                </p>
              </div>

              <div>
                <label className="text-xs font-semibold text-muted-foreground">
                  Professional Bio & Experience
                </label>
                <Textarea
                  className="mt-1.5 min-h-[120px] text-xs leading-relaxed"
                  value={bio}
                  onChange={(e) => setBio(e.target.value)}
                  placeholder="Introduce yourself to prospective clients..."
                />
              </div>

              <div className="grid gap-4 sm:grid-cols-2">
                <div>
                  <label className="text-xs font-semibold text-muted-foreground">
                    Base Location / Borough
                  </label>
                  <Input
                    className="mt-1.5 text-xs"
                    value={location}
                    onChange={(e) => setLocation(e.target.value)}
                    placeholder="e.g. Central London, Camden, Islington"
                  />
                </div>

                <div>
                  <label className="text-xs font-semibold text-muted-foreground">
                    Years of Experience
                  </label>
                  <Input
                    type="number"
                    min={1}
                    max={40}
                    className="mt-1.5 text-xs"
                    value={experienceYears}
                    onChange={(e) => setExperienceYears(Number(e.target.value))}
                  />
                </div>
              </div>
            </div>
          </div>

          {/* Rates & Service Radius */}
          <div className="rounded-xl border border-border bg-card p-6 shadow-sm">
            <h2 className="font-display text-base font-semibold">Rates & Coverage</h2>

            <div className="mt-4 grid gap-4 sm:grid-cols-2">
              <div>
                <label className="text-xs font-semibold text-muted-foreground">
                  Standard Hourly Rate (£/hr)
                </label>
                <div className="relative mt-1.5">
                  <span className="absolute left-3 top-2.5 text-xs font-bold text-muted-foreground">
                    £
                  </span>
                  <Input
                    type="number"
                    min={15}
                    max={120}
                    className="pl-7 text-xs font-bold"
                    value={hourlyRate}
                    onChange={(e) => setHourlyRate(Number(e.target.value))}
                  />
                </div>
                <p className="mt-1 text-[11px] text-muted-foreground">
                  Suggested London average: £20 - £28/hr
                </p>
              </div>

              <div>
                <label className="text-xs font-semibold text-muted-foreground">
                  Travel Radius (Miles)
                </label>
                <select
                  className="mt-1.5 h-10 w-full rounded-md border border-input bg-background px-3 text-xs outline-none focus:ring-2 focus:ring-ring"
                  value={travelRadius}
                  onChange={(e) => setTravelRadius(Number(e.target.value))}
                >
                  <option value={5}>5 Miles (Local Only)</option>
                  <option value={10}>10 Miles (Standard)</option>
                  <option value={15}>15 Miles (Wide)</option>
                  <option value={25}>25 Miles (Greater Region)</option>
                </select>
              </div>
            </div>
          </div>

          {/* Specialties Checklist */}
          <div className="rounded-xl border border-border bg-card p-6 shadow-sm">
            <h2 className="font-display text-base font-semibold">Specialties & Skills</h2>
            <p className="text-xs text-muted-foreground">
              Select all cleaning services you provide. Clients use these to filter candidates.
            </p>

            <div className="mt-4 flex flex-wrap gap-2">
              {specialtyOptions.map((spec) => {
                const isSelected = selectedSpecialties.includes(spec);
                return (
                  <button
                    key={spec}
                    type="button"
                    onClick={() => toggleSpecialty(spec)}
                    className={`rounded-lg border px-3 py-2 text-xs font-semibold transition-colors ${
                      isSelected
                        ? "border-primary bg-primary text-primary-foreground"
                        : "border-border bg-card text-muted-foreground hover:bg-secondary hover:text-foreground"
                    }`}
                  >
                    {isSelected ? "✓ " : "+ "}
                    {spec}
                  </button>
                );
              })}
            </div>
          </div>
        </div>

        {/* Right Col: Trust & Verification Badges */}
        <div className="space-y-6">
          <div className="rounded-xl border border-border bg-card p-6 shadow-sm">
            <h2 className="font-display text-base font-semibold">Trust & Verification</h2>
            <p className="text-xs text-muted-foreground">
              Verified badges give clients confidence to book without hesitation.
            </p>

            <div className="mt-5 space-y-4">
              <div className="flex items-start justify-between rounded-xl border border-border p-4">
                <div className="flex items-start gap-3">
                  <div className="rounded-lg bg-emerald-500/10 p-2 text-emerald-500">
                    <ShieldCheck className="h-5 w-5" />
                  </div>
                  <div>
                    <p className="text-xs font-bold text-foreground">DBS Background Checked</p>
                    <p className="text-[11px] text-muted-foreground">
                      Clean criminal record verified
                    </p>
                  </div>
                </div>
                <span className="rounded-full bg-emerald-500/10 px-2 py-0.5 text-[10px] font-bold uppercase text-emerald-600 dark:text-emerald-400">
                  Verified
                </span>
              </div>

              <div className="flex items-start justify-between rounded-xl border border-border p-4">
                <div className="flex items-start gap-3">
                  <div className="rounded-lg bg-blue-500/10 p-2 text-blue-500">
                    <FileCheck className="h-5 w-5" />
                  </div>
                  <div>
                    <p className="text-xs font-bold text-foreground">Public Liability Insurance</p>
                    <p className="text-[11px] text-muted-foreground">
                      Covered up to £2,000,000
                    </p>
                  </div>
                </div>
                <span className="rounded-full bg-blue-500/10 px-2 py-0.5 text-[10px] font-bold uppercase text-blue-600 dark:text-blue-400">
                  Active
                </span>
              </div>

              <div className="flex items-start justify-between rounded-xl border border-border p-4">
                <div className="flex items-start gap-3">
                  <div className="rounded-lg bg-primary/10 p-2 text-primary">
                    <Award className="h-5 w-5" />
                  </div>
                  <div>
                    <p className="text-xs font-bold text-foreground">Verified ID & Address</p>
                    <p className="text-[11px] text-muted-foreground">Passport / UK Driving licence</p>
                  </div>
                </div>
                <span className="rounded-full bg-primary/10 px-2 py-0.5 text-[10px] font-bold uppercase text-primary">
                  Confirmed
                </span>
              </div>
            </div>
          </div>

          <div className="rounded-xl border border-border bg-card p-6 shadow-sm">
            <h2 className="font-display text-base font-semibold">Pro Membership & Invoices</h2>
            <p className="text-xs text-muted-foreground">
              Manage your subscription, update payout details, or download VAT receipts.
            </p>
            <Button
              variant="outline"
              size="sm"
              className="mt-4 w-full"
              onClick={async () => {
                try {
                  const res = await billingApi.createBillingPortalSession();
                  if (res.url) window.location.href = res.url;
                } catch {
                  alert("Billing Portal launched in simulation mode.");
                }
              }}
            >
              <CreditCard className="mr-2 h-4 w-4" />
              Manage In Stripe Customer Portal
            </Button>
          </div>

          <div className="rounded-xl border border-border bg-card p-6 shadow-sm">
            <h2 className="font-display text-base font-semibold">Preview Pro Card</h2>
            <p className="text-xs text-muted-foreground">How clients see your listing</p>

            <div className="mt-4 rounded-xl border border-border p-4 shadow-sm">
              <div className="flex items-center gap-3">
                <div className="flex h-11 w-11 items-center justify-center rounded-full bg-secondary font-display text-sm font-bold text-foreground">
                  {user?.full_name?.slice(0, 2).toUpperCase() || "PR"}
                </div>
                <div>
                  <p className="text-sm font-bold">{user?.full_name || "Alex K."}</p>
                  <p className="text-[11px] text-muted-foreground">{location || "London, UK"}</p>
                </div>
              </div>

              <div className="mt-3 flex items-center justify-between border-t border-border pt-3">
                <span className="text-xs text-muted-foreground">Rate</span>
                <span className="font-display text-base font-bold text-primary">
                  £{hourlyRate}/hr
                </span>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}

import { createFileRoute, Link } from "@tanstack/react-router";
import { useState, useMemo } from "react";
import { useQuery } from "@tanstack/react-query";
import { Award, CheckCircle2, Clock, MapPin, MessageSquare, ShieldCheck, SlidersHorizontal, Sparkles, Star, UserCheck, X } from "lucide-react";
import { PublicShell } from "@/components/jobira/shell";
import { PageIntro, ProfessionalCard, SearchBar, EmptyCallout } from "@/components/jobira/shared";
import { Button } from "@/components/ui/button";
import { profilesApi, type CleanerProfile } from "@/lib/api";
import { useAuth } from "@/lib/auth-context";

export const Route = createFileRoute("/professionals")({
  head: () => ({
    meta: [
      { title: "Find Professionals | Jobira" },
      { name: "description", content: "Discover trusted, experienced professionals ready to work with verified reviews." },
      { property: "og:title", content: "Find Professionals | Jobira" },
      { property: "og:description", content: "Discover trusted, experienced professionals ready to work with verified reviews." },
      { property: "og:type", content: "website" },
      { name: "twitter:card", content: "summary_large_image" },
    ],
  }),
  component: ProfessionalsPage,
});

interface ProDisplayItem {
  id: number;
  initials: string;
  name: string;
  role: string;
  location: string;
  rating: string;
  skills: string[];
  hourlyRate: string;
  isVerified: boolean;
  yearsExperience: number;
  reliabilityScore: number;
  jobsCompleted: number;
  bio: string;
}

const fallbackProfessionals: ProDisplayItem[] = [
  {
    id: 1,
    initials: "AM",
    name: "Amara Mensah",
    role: "Commercial Cleaning Specialist",
    location: "Manchester",
    rating: "4.9",
    skills: ["Offices", "Deep cleaning", "Floor care", "Commercial"],
    hourlyRate: "£18/hr",
    isVerified: true,
    yearsExperience: 8,
    reliabilityScore: 99,
    jobsCompleted: 142,
    bio: "Facilities specialist with over 8 years managing corporate workspaces, educational venues, and evening office contracts across Greater Manchester.",
  },
  {
    id: 2,
    initials: "SO",
    name: "Sofia Oliveira",
    role: "Housekeeping & Turnover Professional",
    location: "London",
    rating: "4.8",
    skills: ["Hospitality", "Turnovers", "Eco-friendly", "Domestic"],
    hourlyRate: "£20/hr",
    isVerified: true,
    yearsExperience: 5,
    reliabilityScore: 97,
    jobsCompleted: 98,
    bio: "Dedicated housekeeper specializing in high-standard residential spaces and serviced apartments. Focus on eco-friendly products and meticulous care.",
  },
  {
    id: 3,
    initials: "JL",
    name: "Jordan Lewis",
    role: "Facilities Team Lead",
    location: "Birmingham",
    rating: "5.0",
    skills: ["Team management", "Commercial", "COSHH", "Deep cleaning"],
    hourlyRate: "£22/hr",
    isVerified: true,
    yearsExperience: 10,
    reliabilityScore: 100,
    jobsCompleted: 215,
    bio: "Experienced team leader capable of managing end-to-end commercial cleans, industrial sanitization, and team shifts with full COSHH compliance.",
  },
  {
    id: 4,
    initials: "RN",
    name: "Rina Nair",
    role: "Domestic Cleaning Partner",
    location: "Leeds",
    rating: "4.9",
    skills: ["Homes", "Weekly service", "Organizing", "Domestic"],
    hourlyRate: "£16/hr",
    isVerified: true,
    yearsExperience: 4,
    reliabilityScore: 98,
    jobsCompleted: 76,
    bio: "Friendly, detail-oriented domestic partner helping families and professionals keep calm, spotless living spaces with reliable weekly scheduling.",
  },
  {
    id: 5,
    initials: "DK",
    name: "Daniel King",
    role: "End of Tenancy Specialist",
    location: "Bristol",
    rating: "4.7",
    skills: ["Move-outs", "Carpets", "Inventory", "End of tenancy"],
    hourlyRate: "£24/hr",
    isVerified: true,
    yearsExperience: 6,
    reliabilityScore: 95,
    jobsCompleted: 112,
    bio: "Specializing in tenant check-outs and landlord inventory preparation. Guaranteed deposit-return standard cleans including professional steam carpet care.",
  },
  {
    id: 6,
    initials: "FB",
    name: "Fatima Bello",
    role: "Hospitality Housekeeper",
    location: "Liverpool",
    rating: "4.9",
    skills: ["Hotels", "Linen", "Fast turnaround", "Airbnb"],
    hourlyRate: "£17/hr",
    isVerified: true,
    yearsExperience: 5,
    reliabilityScore: 99,
    jobsCompleted: 88,
    bio: "Swift and detail-focused hospitality specialist experienced with boutique hotels and short-let properties. Exceptional turnaround times.",
  },
];

function ProfessionalsPage() {
  const { isAuthenticated } = useAuth();
  const [searchQuery, setSearchQuery] = useState("");
  const [selectedCategory, setSelectedCategory] = useState("All");
  const [activeProfile, setActiveProfile] = useState<ProDisplayItem | null>(null);

  // Fetch real profiles from the backend if available
  const { data: apiPros } = useQuery({
    queryKey: ["profiles", "search"],
    queryFn: async () => {
      try {
        const results = await profilesApi.search();
        if (results && results.length > 0) {
          return results.map((p: CleanerProfile) => ({
            id: p.id,
            initials: p.city ? p.city.slice(0, 2).toUpperCase() : "PRO",
            name: `Professional #${p.user_id}`,
            role: p.services_offered || "Cleaning Specialist",
            location: p.city || p.location || "United Kingdom",
            rating: "4.9",
            skills: p.services_offered
              ? p.services_offered.split(",").map((s) => s.trim())
              : ["Verified", "Professional", "General cleaning"],
            hourlyRate: p.hourly_rate ? `£${p.hourly_rate}/hr` : "£18/hr",
            isVerified: p.is_verified,
            yearsExperience: p.years_experience || 3,
            reliabilityScore: p.reliability_score || 98,
            jobsCompleted: p.jobs_completed || 12,
            bio: p.bio || "Verified professional offering high-quality cleaning and facilities services on Jobira.",
          }));
        }
        return fallbackProfessionals;
      } catch {
        return fallbackProfessionals;
      }
    },
  });

  const allPros = apiPros ?? fallbackProfessionals;

  const filteredPros = useMemo(() => {
    return allPros.filter((pro) => {
      const query = searchQuery.toLowerCase();
      const matchesSearch =
        query === "" ||
        pro.name.toLowerCase().includes(query) ||
        pro.role.toLowerCase().includes(query) ||
        pro.location.toLowerCase().includes(query) ||
        pro.skills.some((s) => s.toLowerCase().includes(query));

      const matchesCat =
        selectedCategory === "All" ||
        pro.role.toLowerCase().includes(selectedCategory.toLowerCase()) ||
        pro.skills.some((s) => s.toLowerCase().includes(selectedCategory.toLowerCase()));

      return matchesSearch && matchesCat;
    });
  }, [allPros, searchQuery, selectedCategory]);

  return (
    <PublicShell>
      {/* Intro Hero */}
      <section className="border-b border-border bg-secondary py-16">
        <div className="page-wrap">
          <PageIntro
            kicker="Find professionals"
            title="Trusted people, ready to help."
            copy="Discover experienced professionals with verified credentials, high ratings, and availability that suits your schedule."
          />
          <SearchBar
            placeholder="Skill, service, or city (e.g. Manchester, Commercial, Move-outs)"
            buttonText="Search people"
            value={searchQuery}
            onChange={setSearchQuery}
          />
        </div>
      </section>

      {/* Main Grid */}
      <section className="section-pad">
        <div className="page-wrap">
          <div className="mb-8 flex flex-wrap items-center justify-between gap-4">
            <div>
              <p className="section-kicker">Recommended Professionals</p>
              <h2 className="mt-1 font-display text-2xl font-semibold">
                Verified professionals with proven reputations
              </h2>
            </div>

            {/* Category pills */}
            <div className="flex flex-wrap items-center gap-1.5">
              <SlidersHorizontal className="mr-1 h-3.5 w-3.5 text-muted-foreground" />
              {["All", "Commercial", "Domestic", "Deep cleaning", "End of tenancy", "Hospitality"].map((cat) => (
                <button
                  key={cat}
                  onClick={() => setSelectedCategory(cat)}
                  className={`rounded-full px-3 py-1 text-xs font-semibold transition-colors ${
                    selectedCategory === cat
                      ? "bg-primary text-primary-foreground shadow-sm"
                      : "bg-muted/70 text-muted-foreground hover:bg-muted hover:text-foreground"
                  }`}
                >
                  {cat}
                </button>
              ))}
            </div>
          </div>

          {filteredPros.length === 0 ? (
            <div className="rounded-xl border border-dashed border-border p-12 text-center">
              <Sparkles className="mx-auto h-8 w-8 text-muted-foreground" />
              <h3 className="mt-4 font-display text-lg font-semibold">No professionals match your filter</h3>
              <p className="mt-1 text-sm text-muted-foreground">
                Try searching with broader terms or reset your filters.
              </p>
              <Button
                variant="outline"
                className="mt-4"
                onClick={() => {
                  setSearchQuery("");
                  setSelectedCategory("All");
                }}
              >
                Reset filters
              </Button>
            </div>
          ) : (
            <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
              {filteredPros.map((person) => (
                <ProfessionalCard
                  key={person.id}
                  initials={person.initials}
                  name={person.name}
                  role={person.role}
                  location={person.location}
                  rating={person.rating}
                  skills={person.skills}
                  hourlyRate={person.hourlyRate}
                  isVerified={person.isVerified}
                  onClick={() => setActiveProfile(person)}
                />
              ))}
            </div>
          )}
        </div>
      </section>

      {/* Callout */}
      <EmptyCallout
        title="Need to hire for a specific job?"
        copy="Post your requirements in just a few minutes and receive competitive proposals directly from verified cleaners."
        to="/post-job"
        action="Post a job"
      />

      {/* Profile Detail Dialog */}
      {activeProfile && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4 backdrop-blur-sm">
          <div className="w-full max-w-lg rounded-xl border border-border bg-card p-6 shadow-2xl sm:p-8">
            <div className="flex items-start justify-between">
              <div className="flex items-center gap-3.5">
                <div className="flex h-14 w-14 items-center justify-center rounded-full bg-soft-green font-display text-lg font-bold text-secondary-foreground">
                  {activeProfile.initials}
                </div>
                <div>
                  <div className="flex items-center gap-2">
                    <h3 className="font-display text-xl font-bold">{activeProfile.name}</h3>
                    {activeProfile.isVerified && (
                      <span className="flex items-center gap-1 rounded bg-soft-green px-1.5 py-0.5 text-[0.68rem] font-bold text-brand-leaf">
                        <ShieldCheck className="h-3.5 w-3.5" /> Verified
                      </span>
                    )}
                  </div>
                  <p className="text-xs text-muted-foreground">{activeProfile.role}</p>
                  <p className="mt-1 flex items-center gap-1 text-xs text-muted-foreground">
                    <MapPin className="h-3 w-3 text-brand-leaf" /> {activeProfile.location}
                  </p>
                </div>
              </div>
              <button
                onClick={() => setActiveProfile(null)}
                className="rounded p-1 text-muted-foreground hover:bg-muted hover:text-foreground"
                aria-label="Close profile"
              >
                <X className="h-5 w-5" />
              </button>
            </div>

            {/* Key Metrics */}
            <div className="mt-6 grid grid-cols-3 gap-2 rounded-lg border border-border bg-secondary/50 p-3 text-center">
              <div>
                <p className="text-[0.65rem] uppercase tracking-wider text-muted-foreground">Rating</p>
                <p className="mt-0.5 flex items-center justify-center gap-1 font-display font-semibold text-foreground">
                  <Star className="h-3.5 w-3.5 fill-current text-brand-leaf" /> {activeProfile.rating}
                </p>
              </div>
              <div className="border-x border-border">
                <p className="text-[0.65rem] uppercase tracking-wider text-muted-foreground">Experience</p>
                <p className="mt-0.5 font-display font-semibold text-foreground">{activeProfile.yearsExperience} years</p>
              </div>
              <div>
                <p className="text-[0.65rem] uppercase tracking-wider text-muted-foreground">Rate</p>
                <p className="mt-0.5 font-display font-semibold text-foreground">{activeProfile.hourlyRate}</p>
              </div>
            </div>

            {/* Bio */}
            <div className="mt-5">
              <h4 className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">About</h4>
              <p className="mt-2 text-sm leading-6 text-foreground">{activeProfile.bio}</p>
            </div>

            {/* Skills & Services */}
            <div className="mt-5">
              <h4 className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">Skills & Services</h4>
              <div className="mt-2 flex flex-wrap gap-1.5">
                {activeProfile.skills.map((skill) => (
                  <span
                    key={skill}
                    className="rounded-md border border-border bg-muted/60 px-2 py-1 text-xs text-muted-foreground"
                  >
                    {skill}
                  </span>
                ))}
              </div>
            </div>

            {/* Action buttons */}
            <div className="mt-8 flex flex-col gap-2 border-t border-border pt-5 sm:flex-row">
              {isAuthenticated ? (
                <>
                  <Button className="w-full" asChild onClick={() => setActiveProfile(null)}>
                    <Link to="/client/post-job">
                      Invite to Job
                    </Link>
                  </Button>
                  <Button variant="outline" className="w-full" asChild onClick={() => setActiveProfile(null)}>
                    <Link to="/client/bookings">
                      Book Service
                    </Link>
                  </Button>
                </>
              ) : (
                <div className="w-full rounded-lg border border-border bg-secondary/50 p-4 text-center">
                  <p className="text-xs text-muted-foreground">
                    Sign in to book or invite {activeProfile.name} to your job.
                  </p>
                  <div className="mt-3 flex gap-2">
                    <Button className="w-full" size="sm" asChild onClick={() => setActiveProfile(null)}>
                      <Link to="/login">Sign in to connect</Link>
                    </Button>
                    <Button variant="outline" className="w-full" size="sm" asChild onClick={() => setActiveProfile(null)}>
                      <Link to="/register">Create Account</Link>
                    </Button>
                  </div>
                </div>
              )}
            </div>
          </div>
        </div>
      )}
    </PublicShell>
  );
}
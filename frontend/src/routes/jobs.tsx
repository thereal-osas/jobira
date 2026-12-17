import { createFileRoute, Link } from "@tanstack/react-router";
import { useState, useMemo } from "react";
import { useInfiniteQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { Activity, CheckCircle2, Clock, Loader2, MapPin, SlidersHorizontal, Sparkles, X } from "lucide-react";
import { PublicShell } from "@/components/jobira/shell";
import { JobCard, PageIntro, SearchBar } from "@/components/jobira/shared";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { jobsApi, applicationsApi, ApiError } from "@/lib/api";
import { useAuth } from "@/lib/auth-context";
import { jobCategory } from "@/lib/job-pulse";
import { JobPulseCard, SaveJobButton } from "@/components/jobira/engagement";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";

export const Route = createFileRoute("/jobs")({
  head: () => ({
    meta: [
      { title: "Find Work | Jobira" },
      { name: "description", content: "Browse trusted jobs and flexible work opportunities on Jobira." },
      { property: "og:title", content: "Find Work | Jobira" },
      { property: "og:description", content: "Browse trusted jobs and flexible work opportunities on Jobira." },
      { property: "og:type", content: "website" },
      { name: "twitter:card", content: "summary_large_image" },
    ],
  }),
  component: JobsPage,
});

const PAGE_SIZE = 50;

function JobsPage() {
  const { isAuthenticated, user } = useAuth();
  const queryClient = useQueryClient();

  const [searchQuery, setSearchQuery] = useState("");
  const [selectedType, setSelectedType] = useState<string>("All");
  const [selectedIdx, setSelectedIdx] = useState(0);

  // Application Modal state
  const [isApplying, setIsApplying] = useState(false);
  const [proposedRate, setProposedRate] = useState<number | string>("");
  const [coverMessage, setCoverMessage] = useState("");
  const [applyError, setApplyError] = useState<string | null>(null);
  const [applySuccess, setApplySuccess] = useState(false);

  // Open jobs, newest first, 50 at a time (GET /jobs is paged).
  const jobsQuery = useInfiniteQuery({
    queryKey: ["jobs", "public-list"],
    queryFn: ({ pageParam }) => jobsApi.list(undefined, { limit: PAGE_SIZE, offset: pageParam }),
    initialPageParam: 0,
    getNextPageParam: (lastPage, pages) => (lastPage.length < PAGE_SIZE ? undefined : pages.length * PAGE_SIZE),
  });
  const isLoading = jobsQuery.isLoading;

  const jobsList = useMemo(() => jobsQuery.data?.pages.flat() ?? [], [jobsQuery.data]);

  // Filtered jobs
  const filteredJobs = useMemo(() => {
    return jobsList.filter((item) => {
      const matchesSearch =
        searchQuery === "" ||
        item.title.toLowerCase().includes(searchQuery.toLowerCase()) ||
        item.location.toLowerCase().includes(searchQuery.toLowerCase()) ||
        item.description.toLowerCase().includes(searchQuery.toLowerCase());

      const matchesType =
        selectedType === "All" ||
        item.job_type.toLowerCase() === selectedType.toLowerCase() ||
        item.listing_type.toLowerCase() === selectedType.toLowerCase();

      return matchesSearch && matchesType;
    });
  }, [jobsList, searchQuery, selectedType]);

  const activeJob = filteredJobs[selectedIdx] ?? filteredJobs[0] ?? jobsList[0];

  // Mutation to apply for job
  const applyMutation = useMutation({
    mutationFn: async () => {
      if (!activeJob) return;
      return applicationsApi.apply(activeJob.id, {
        cover_message: coverMessage.trim(),
        proposed_rate: Number(proposedRate) || activeJob.budget,
      });
    },
    onSuccess: () => {
      setApplySuccess(true);
      void queryClient.invalidateQueries({ queryKey: ["applications"] });
    },
    onError: (err: unknown) => {
      if (err instanceof ApiError) {
        setApplyError(err.message || "Failed to submit application.");
      } else if (err instanceof Error) {
        setApplyError(err.message);
      } else {
        setApplyError("Could not submit application. Please try again.");
      }
    },
  });

  const handleOpenApply = () => {
    setApplyError(null);
    setApplySuccess(false);
    setCoverMessage("");
    setProposedRate(activeJob?.budget ?? "");
    setIsApplying(true);
  };

  const handleSubmitApplication = (e: React.FormEvent) => {
    e.preventDefault();
    setApplyError(null);
    if (!coverMessage.trim()) {
      setApplyError("Please write a short message introducing yourself.");
      return;
    }
    applyMutation.mutate();
  };

  const formatPay = (budget: number) => {
    if (budget <= 30) {
      return `£${budget} / hour`;
    }
    return `£${budget} / job`;
  };

  return (
    <PublicShell>
      {/* Intro section */}
      <section className="border-b border-border bg-secondary py-16">
        <div className="page-wrap">
          <PageIntro
            kicker="Find work"
            title="Good work starts with a fair opportunity."
            copy="Explore flexible, trusted roles from verified clients and businesses that value your skills."
          />
          <SearchBar
            placeholder="Job title, skill, or location (e.g. Manchester)"
            buttonText="Find jobs"
            value={searchQuery}
            onChange={setSearchQuery}
          />
        </div>
      </section>

      {/* Main listing section */}
      <section className="py-10">
        <div className="page-wrap">
          <div className="mb-6 flex flex-wrap items-center justify-between gap-4">
            <div className="flex items-center gap-2">
              <span className="text-sm font-semibold">
                {isLoading ? "Searching..." : `${filteredJobs.length} ${filteredJobs.length === 1 ? "opportunity" : "opportunities"} available`}
              </span>
              <Link to="/job-pulse" className="inline-flex items-center gap-1 text-xs font-semibold text-brand-leaf underline-offset-2 hover:underline">
                <Activity className="h-3.5 w-3.5" aria-hidden="true" /> See where demand is
              </Link>
              {searchQuery && (
                <button
                  onClick={() => setSearchQuery("")}
                  className="inline-flex items-center gap-1 rounded bg-muted px-2 py-0.5 text-xs text-muted-foreground hover:text-foreground"
                >
                  Clear search <X className="h-3 w-3" />
                </button>
              )}
            </div>

            {/* Filter pills */}
            <div className="flex flex-wrap items-center gap-1.5">
              <SlidersHorizontal className="mr-1 h-3.5 w-3.5 text-muted-foreground" />
              {["All", "Commercial", "Domestic", "Contract", "Flexible"].map((type) => (
                <button
                  key={type}
                  onClick={() => {
                    setSelectedType(type);
                    setSelectedIdx(0);
                  }}
                  className={`rounded-full px-3 py-1 text-xs font-semibold transition-colors ${
                    selectedType === type
                      ? "bg-primary text-primary-foreground shadow-sm"
                      : "bg-muted/70 text-muted-foreground hover:bg-muted hover:text-foreground"
                  }`}
                >
                  {type}
                </button>
              ))}
            </div>
          </div>

          {jobsQuery.isLoading ? (
            <StatePanel kind="loading" title="Loading jobs…" />
          ) : jobsQuery.isError ? (
            <ErrorState error={jobsQuery.error} onRetry={() => void jobsQuery.refetch()} />
          ) : jobsList.length === 0 ? (
            <StatePanel kind="empty" title="No open jobs right now" message="New jobs are posted every day. Set up a job alert from your dashboard to hear about them first." />
          ) : filteredJobs.length === 0 ? (
            <div className="rounded-xl border border-dashed border-border p-12 text-center">
              <Sparkles className="mx-auto h-8 w-8 text-muted-foreground" />
              <h3 className="mt-4 font-display text-lg font-semibold">No jobs match your search</h3>
              <p className="mt-1 text-sm text-muted-foreground">
                Try searching with different keywords or reset your filters.
              </p>
              <Button
                variant="outline"
                className="mt-4"
                onClick={() => {
                  setSearchQuery("");
                  setSelectedType("All");
                }}
              >
                Reset all filters
              </Button>
            </div>
          ) : (
            <div className="grid gap-6 lg:grid-cols-[minmax(0,0.9fr)_minmax(360px,1.1fr)]">
              {/* Job Cards column */}
              <div className="space-y-3">
                {filteredJobs.map((item, index) => (
                  <JobCard
                    key={`${item.id}-${index}`}
                    title={item.title}
                    company={"Jobira client"}
                    location={item.location}
                    pay={formatPay(item.budget)}
                    selected={selectedIdx === index}
                    onClick={() => setSelectedIdx(index)}
                  />
                ))}
                {jobsQuery.hasNextPage && (
                  <Button variant="outline" className="w-full" onClick={() => void jobsQuery.fetchNextPage()} disabled={jobsQuery.isFetchingNextPage}>
                    {jobsQuery.isFetchingNextPage && <Loader2 className="h-4 w-4 animate-spin" />}
                    Load more jobs
                  </Button>
                )}
              </div>

              {/* Job Details Sidebar */}
              {activeJob && (
                <aside className="h-fit rounded-xl border border-primary/20 bg-soft-green/60 p-6 shadow-sm lg:sticky lg:top-24">
                  <div className="flex items-center justify-between">
                    <p className="section-kicker">Opportunity Details</p>
                    <span className="rounded-sm bg-card px-2 py-0.5 text-[0.68rem] font-bold uppercase tracking-wider text-brand-leaf">
                      {activeJob.status || "Active"}
                    </span>
                  </div>

                  <h2 className="mt-4 font-display text-2xl font-semibold leading-snug">
                    {activeJob.title}
                  </h2>
                  <p className="mt-2 text-sm text-muted-foreground">
                    Jobira client
                  </p>

                  <div className="mt-6 flex flex-wrap gap-5 border-y border-border py-4 text-sm">
                    <span className="flex items-center gap-2">
                      <MapPin className="h-4 w-4 text-brand-leaf" />
                      {activeJob.location}
                    </span>
                    <span className="flex items-center gap-2">
                      <Clock className="h-4 w-4 text-brand-leaf" />
                      {jobCategory(activeJob.job_type)}
                    </span>
                    <strong className="text-foreground">
                      {formatPay(activeJob.budget)}
                    </strong>
                  </div>

                  {user?.role === "cleaner" && (
                    <div className="mt-4 flex justify-end">
                      <SaveJobButton jobId={activeJob.id} />
                    </div>
                  )}
                  <div className="mt-4">
                    <JobPulseCard jobId={activeJob.id} />
                  </div>

                  {activeJob.job_type === "recruitment" && (activeJob.vacancy_count ?? 0) > 0 && (
                    <p className="mt-4 text-sm font-semibold">
                      {activeJob.vacancy_count === 1 ? "1 vacancy" : `${activeJob.vacancy_count} vacancies`}
                    </p>
                  )}

                  <h3 className="mt-6 font-display font-semibold">About the role</h3>
                  <p className="mt-3 text-sm leading-7 text-muted-foreground">
                    {activeJob.description}
                  </p>

                  <h3 className="mt-6 font-display font-semibold">Requirements</h3>
                  <ul className="mt-3 space-y-2 text-sm text-muted-foreground">
                    <li>• Reliable, professional, and friendly attitude</li>
                    <li>• Relevant experience for the work described</li>
                    <li>• {activeJob.requires_right_to_work ? "An approved right to work check on Jobira" : "Eligibility to work in the UK"}</li>
                  </ul>

                  {/* Apply action */}
                  <div className="mt-8 border-t border-border pt-6">
                    {isAuthenticated ? (
                      <Button className="w-full" size="lg" onClick={handleOpenApply}>
                        Apply for this role
                      </Button>
                    ) : (
                      <div className="rounded-lg border border-border bg-card p-4 text-center">
                        <p className="text-xs text-muted-foreground">
                          Sign in to submit your proposal for this opportunity.
                        </p>
                        <div className="mt-3 flex gap-2">
                          <Button className="w-full" size="sm" asChild>
                            <Link to="/login">Log In to Apply</Link>
                          </Button>
                          <Button variant="outline" className="w-full" size="sm" asChild>
                            <Link to="/register">Sign Up</Link>
                          </Button>
                        </div>
                      </div>
                    )}
                  </div>
                </aside>
              )}
            </div>
          )}
        </div>
      </section>

      {/* Application Dialog Modal */}
      {isApplying && activeJob && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4 backdrop-blur-sm">
          <div className="w-full max-w-lg rounded-xl border border-border bg-card p-6 shadow-2xl sm:p-8">
            <div className="flex items-start justify-between">
              <div>
                <p className="section-kicker">Submit Proposal</p>
                <h3 className="mt-1 font-display text-xl font-semibold">
                  Apply for {activeJob.title}
                </h3>
                <p className="text-xs text-muted-foreground">
                  Location: {activeJob.location} · Client budget: £{activeJob.budget}
                </p>
              </div>
              <button
                onClick={() => setIsApplying(false)}
                className="rounded p-1 text-muted-foreground hover:bg-muted hover:text-foreground"
                aria-label="Close apply dialog"
              >
                <X className="h-5 w-5" />
              </button>
            </div>

            {applySuccess ? (
              <div className="my-6 rounded-lg border border-primary/40 bg-soft-green/30 p-6 text-center">
                <CheckCircle2 className="mx-auto h-12 w-12 text-brand-leaf" />
                <h4 className="mt-3 font-display text-lg font-semibold">Application Submitted!</h4>
                <p className="mt-2 text-xs leading-5 text-muted-foreground">
                  Your proposal has been delivered to the client. You can track this application in your portal.
                </p>
                <Button className="mt-6" onClick={() => setIsApplying(false)}>
                  Done
                </Button>
              </div>
            ) : (
              <form onSubmit={handleSubmitApplication} className="mt-6 space-y-4">
                {applyError && (
                  <div className="rounded-md border border-destructive/30 bg-destructive/10 p-3 text-xs text-destructive">
                    {applyError}
                  </div>
                )}

                <div>
                  <Label htmlFor="proposed-rate" className="text-xs font-semibold">
                    Your Proposed Rate (£)
                  </Label>
                  <Input
                    id="proposed-rate"
                    type="number"
                    min="1"
                    required
                    value={proposedRate}
                    onChange={(e) => setProposedRate(e.target.value)}
                    placeholder={`e.g. ${activeJob.budget}`}
                    className="mt-1.5"
                  />
                  <p className="mt-1 text-[0.68rem] text-muted-foreground">
                    State your fee for this job. Client suggested budget is £{activeJob.budget}.
                  </p>
                </div>

                <div>
                  <Label htmlFor="cover-message" className="text-xs font-semibold">
                    Cover Message / Introduction
                  </Label>
                  <Textarea
                    id="cover-message"
                    required
                    rows={4}
                    value={coverMessage}
                    onChange={(e) => setCoverMessage(e.target.value)}
                    placeholder="Hello, I have 4 years of experience and can start on Wednesday with all supplies..."
                    className="mt-1.5"
                  />
                </div>

                <div className="mt-6 flex justify-end gap-3 border-t border-border pt-4">
                  <Button
                    type="button"
                    variant="outline"
                    onClick={() => setIsApplying(false)}
                    disabled={applyMutation.isPending}
                  >
                    Cancel
                  </Button>
                  <Button type="submit" disabled={applyMutation.isPending}>
                    {applyMutation.isPending ? (
                      <>
                        <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                        Submitting...
                      </>
                    ) : (
                      "Send Application"
                    )}
                  </Button>
                </div>
              </form>
            )}
          </div>
        </div>
      )}
    </PublicShell>
  );
}
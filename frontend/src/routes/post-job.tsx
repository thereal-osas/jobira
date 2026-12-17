import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { useState } from "react";
import { ArrowLeft, ArrowRight, Check, Loader2, MapPin, PoundSterling } from "lucide-react";
import { DashboardShell } from "@/components/jobira/shell";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { Label } from "@/components/ui/label";
import { jobsApi, type Job } from "@/lib/api";
import { useAuth } from "@/lib/auth-context";
import { jobCategory } from "@/lib/job-pulse";
import { jobClassification, postableJobTypes, type PostableJobType } from "@/lib/job-posting";
import { PaygCheckoutPanel, PostingLimitNotice } from "@/components/jobira/billing";

const steps = ["Role", "Details", "Requirements", "Preview"];

export const Route = createFileRoute("/post-job")({
  head: () => ({
    meta: [
      { title: "Post a Job | Jobira" },
      { name: "description", content: "Create a clear Jobira opportunity and connect with suitable professionals." },
      { property: "og:title", content: "Post a Job | Jobira" },
      { property: "og:description", content: "Create a clear Jobira opportunity and connect with suitable professionals." },
      { property: "og:type", content: "website" },
      { name: "twitter:card", content: "summary_large_image" },
    ],
  }),
  component: PostJobPage,
});

function PostJobPage() {
  const navigate = useNavigate();
  const { isAuthenticated, user } = useAuth();

  const [step, setStep] = useState(0);
  const [published, setPublished] = useState<Job | null>(null);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [submitError, setSubmitError] = useState<unknown>(null);

  const [form, setForm] = useState({
    title: "Weekly home clean",
    location: "",
    type: postableJobTypes(user)[0].value as PostableJobType,
    pay: "18",
    description: "We’re looking for a reliable professional to clean a two-bedroom home once a week.",
    requirements: "Home cleaning experience\nStrong attention to detail\nEligible to work in the UK",
  });

  const update = (key: keyof typeof form, value: string) =>
    setForm((current) => ({ ...current, [key]: value }));

  const handlePublish = async () => {
    setError(null);
    setSubmitError(null);

    if (!isAuthenticated) {
      void navigate({ to: "/login" });
      return;
    }

    if (!form.title.trim() || !form.location.trim() || !form.description.trim()) {
      setError("Please fill out all required fields before publishing.");
      return;
    }

    setIsSubmitting(true);
    try {
      const fullDescription = form.requirements.trim()
        ? `${form.description.trim()}\n\nRequirements:\n${form.requirements.trim()}`
        : form.description.trim();

      const job = await jobsApi.create({
        title: form.title.trim(),
        description: fullDescription,
        location: form.location.trim(),
        ...jobClassification(form.type),
        budget: Number(form.pay) || 15,
      });

      setPublished(job);
    } catch (err: unknown) {
      setSubmitError(err);
    } finally {
      setIsSubmitting(false);
    }
  };

  if (published?.status === "pending_payment") {
    return (
      <DashboardShell title="One step left." description="Your job is saved but not yet published.">
        <section className="mx-auto mt-16 max-w-xl border border-border bg-card p-6 shadow-lg sm:p-8">
          <PaygCheckoutPanel job={published} />
        </section>
      </DashboardShell>
    );
  }

  if (published) {
    return (
      <DashboardShell
        title="Your job is live."
        description="Professionals can now discover and apply to your opportunity."
      >
        <section className="mx-auto mt-16 max-w-xl border border-border bg-card p-8 text-center shadow-lg">
          <div className="mx-auto flex h-14 w-14 items-center justify-center rounded-full bg-soft-green">
            <Check className="h-6 w-6 text-brand-leaf" />
          </div>
          <h2 className="mt-5 font-display text-2xl font-semibold">Opportunity published</h2>
          <p className="mt-3 text-sm leading-6 text-muted-foreground">
            We’ll let you know as soon as verified professionals submit their proposals.
          </p>
          <div className="mt-7 flex flex-wrap justify-center gap-3">
            <Button variant="outline" asChild>
              <Link to="/jobs">View in marketplace</Link>
            </Button>
            <Button asChild>
              <Link to="/client/jobs">Manage in client area</Link>
            </Button>
            <Button
              variant="ghost"
              onClick={() => {
                setPublished(null);
                setStep(0);
              }}
            >
              Post another
            </Button>
          </div>
        </section>
      </DashboardShell>
    );
  }

  return (
    <DashboardShell
      title="Post a job"
      description="Create a clear opportunity in four short steps."
    >
      <div className="mx-auto max-w-4xl">
        <ol className="grid grid-cols-4 border-b border-border">
          {steps.map((label, index) => (
            <li
              key={label}
              className={`relative pb-4 text-center text-xs font-bold uppercase tracking-wider ${
                index <= step ? "text-foreground" : "text-muted-foreground"
              }`}
            >
              <span className="block sm:hidden">{index + 1}</span>
              <span className="hidden sm:block">
                {index + 1}. {label}
              </span>
              {index <= step && <span className="absolute inset-x-0 bottom-0 h-0.5 bg-primary" />}
            </li>
          ))}
        </ol>

        <section className="mt-8 border border-border bg-card p-6 sm:p-8">
          {error && (
            <div className="mb-6 rounded-md border border-destructive/30 bg-destructive/10 p-3 text-sm text-destructive">
              {error}
            </div>
          )}
          {submitError != null && (
            <div className="mb-6">
              <PostingLimitNotice error={submitError} />
            </div>
          )}

          {!isAuthenticated && (
            <div className="mb-6 flex flex-col items-center justify-between gap-3 rounded-lg border border-primary/30 bg-secondary/60 p-4 sm:flex-row">
              <p className="text-xs text-muted-foreground">
                You are currently posting as a guest. Please log in or create an account to activate your job.
              </p>
              <Button size="sm" asChild>
                <Link to="/login">Sign in to save</Link>
              </Button>
            </div>
          )}

          {step === 0 && (
            <div>
              <p className="section-kicker">Step one</p>
              <h2 className="mt-2 font-display text-2xl font-semibold">What role are you hiring for?</h2>
              <div className="mt-8 space-y-6">
                <div>
                  <Label htmlFor="title">Job title</Label>
                  <Input
                    id="title"
                    className="mt-2 h-11"
                    value={form.title}
                    onChange={(event) => update("title", event.target.value)}
                  />
                </div>
                <div className="grid gap-5 sm:grid-cols-2">
                  <div>
                    <Label htmlFor="location">Location</Label>
                    <div className="relative mt-2">
                      <MapPin className="absolute left-3 top-3 h-4 w-4 text-muted-foreground" />
                      <Input
                        id="location"
                        className="h-11 pl-9"
                        value={form.location}
                        onChange={(event) => update("location", event.target.value)}
                        placeholder="e.g. Flat 2, 10 High Street, M1 1AE"
                        aria-describedby="location-hint"
                      />
                    </div>
                    <p id="location-hint" className="mt-1 text-[11px] text-muted-foreground">
                      Include the UK postcode so nearby professionals can be matched by distance.
                    </p>
                  </div>
                  <div>
                    <Label htmlFor="type">Work category</Label>
                    <select
                      id="type"
                      className="mt-2 h-11 w-full rounded-md border border-input bg-background px-3 text-sm"
                      value={form.type}
                      onChange={(event) => update("type", event.target.value)}
                    >
                      {postableJobTypes(user).map((type) => (
                        <option key={type.value} value={type.value}>
                          {type.label}
                        </option>
                      ))}
                    </select>
                  </div>
                </div>
              </div>
            </div>
          )}

          {step === 1 && (
            <div>
              <p className="section-kicker">Step two</p>
              <h2 className="mt-2 font-display text-2xl font-semibold">Describe the opportunity.</h2>
              <div className="mt-8 space-y-6">
                <div>
                  <Label htmlFor="pay">Estimated Budget (£)</Label>
                  <div className="relative mt-2 max-w-xs">
                    <PoundSterling className="absolute left-3 top-3 h-4 w-4 text-muted-foreground" />
                    <Input
                      id="pay"
                      type="number"
                      className="h-11 pl-9"
                      value={form.pay}
                      onChange={(event) => update("pay", event.target.value)}
                    />
                  </div>
                </div>
                <div>
                  <Label htmlFor="description">Job description</Label>
                  <Textarea
                    id="description"
                    className="mt-2 min-h-40"
                    value={form.description}
                    onChange={(event) => update("description", event.target.value)}
                  />
                </div>
              </div>
            </div>
          )}

          {step === 2 && (
            <div>
              <p className="section-kicker">Step three</p>
              <h2 className="mt-2 font-display text-2xl font-semibold">What makes someone a good fit?</h2>
              <div className="mt-8">
                <Label htmlFor="requirements">Requirements</Label>
                <Textarea
                  id="requirements"
                  className="mt-2 min-h-48"
                  value={form.requirements}
                  onChange={(event) => update("requirements", event.target.value)}
                />
                <p className="mt-2 text-xs text-muted-foreground">Put each requirement on a new line.</p>
              </div>
            </div>
          )}

          {step === 3 && (
            <div>
              <p className="section-kicker">Final review</p>
              <h2 className="mt-2 font-display text-2xl font-semibold">Ready to meet the right person?</h2>
              <div className="mt-8 border-y border-border py-6">
                <div className="flex flex-col justify-between gap-4 sm:flex-row">
                  <div>
                    <h3 className="font-display text-xl font-semibold">{form.title || "Untitled role"}</h3>
                    <p className="mt-2 text-sm text-muted-foreground">
                      {form.location} · {jobCategory(form.type)}
                    </p>
                  </div>
                  <strong className="text-lg">£{form.pay || "0"} total budget</strong>
                </div>
                <p className="mt-6 text-sm leading-7 text-muted-foreground">{form.description}</p>
                <h4 className="mt-6 font-semibold">Requirements</h4>
                <ul className="mt-3 space-y-2 text-sm text-muted-foreground">
                  {form.requirements
                    .split("\n")
                    .filter(Boolean)
                    .map((item) => (
                      <li key={item} className="flex gap-2">
                        <Check className="h-4 w-4 text-brand-leaf" />
                        {item}
                      </li>
                    ))}
                </ul>
              </div>
            </div>
          )}

          <div className="mt-9 flex justify-between border-t border-border pt-6">
            <Button
              variant="ghost"
              disabled={step === 0 || isSubmitting}
              onClick={() => setStep((current) => Math.max(0, current - 1))}
            >
              <ArrowLeft />
              Back
            </Button>
            {step < 3 ? (
              <Button onClick={() => setStep((current) => Math.min(3, current + 1))}>
                Continue
                <ArrowRight />
              </Button>
            ) : (
              <Button onClick={handlePublish} disabled={isSubmitting}>
                {isSubmitting ? (
                  <>
                    <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                    Publishing...
                  </>
                ) : (
                  <>
                    Publish job
                    <Check />
                  </>
                )}
              </Button>
            )}
          </div>
        </section>
      </div>
    </DashboardShell>
  );
}
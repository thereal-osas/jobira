import { useId, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { LucideIcon } from "lucide-react";
import {
  ArrowLeft,
  ArrowRight,
  Bed,
  Building2,
  Check,
  CheckCircle2,
  FileText,
  Home,
  Info,
  KeyRound,
  Lightbulb,
  Loader2,
  MapPin,
  PoundSterling,
  Sparkles,
  UserPlus,
} from "lucide-react";
import { PortalTitle } from "./portal-shell";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { PaygCheckoutPanel, PostingLimitNotice } from "./billing";
import { selectClassName } from "./dialog";
import { clientDashboardApi, companiesApi, jobsApi, type Job } from "@/lib/api";
import { useAuth } from "@/lib/auth-context";
import { jobCategory } from "@/lib/job-pulse";
import { jobClassification, postableJobTypes, type PostableJobType } from "@/lib/job-posting";
import { cn } from "@/lib/utils";

const steps = [
  { title: "Job details", hint: "What do you need?" },
  { title: "Location & schedule", hint: "Where and when?" },
  { title: "Review & post", hint: "Check and publish" },
];

const serviceTiles: Record<PostableJobType, { label: string; icon: LucideIcon }> = {
  domestic: { label: "Housekeeping & home clean", icon: Home },
  deep_clean: { label: "Deep clean", icon: Sparkles },
  end_of_tenancy: { label: "End of tenancy", icon: KeyRound },
  airbnb: { label: "Airbnb / short-let", icon: Bed },
  commercial: { label: "Office & commercial", icon: Building2 },
  recruitment: { label: "Hire staff", icon: UserPlus },
};

const timeSlots = ["Morning", "Afternoon", "Evening", "Flexible"] as const;
const MAX_DESCRIPTION = 1000;

function inDays(days: number) {
  const date = new Date();
  date.setDate(date.getDate() + days);
  return date.toISOString().slice(0, 10);
}

export function ClientPostJobPage() {
  const queryClient = useQueryClient();
  const { user } = useAuth();
  const ids = { title: useId(), description: useId(), location: useId(), date: useId(), budget: useId(), postAs: useId(), vacancies: useId(), rightToWork: useId() };
  const [step, setStep] = useState(0);
  const [published, setPublished] = useState<Job | null>(null);
  const [form, setForm] = useState({
    title: "",
    description: "",
    service: postableJobTypes(user)[0].value as PostableJobType,
    location: "",
    date: inDays(3),
    time: "Flexible" as (typeof timeSlots)[number],
    budget: "",
    postAs: "",
    vacancies: "1",
    rightToWork: false,
  });
  const recruiting = form.service === "recruitment";
  const update = <K extends keyof typeof form>(key: K, value: (typeof form)[K]) => setForm((current) => ({ ...current, [key]: value }));

  // Owners and admins of a company can post on the company's behalf.
  const companiesQuery = useQuery({ queryKey: ["companies", "mine"], queryFn: companiesApi.listMine });
  const postableCompanies = (companiesQuery.data ?? []).filter((m) => m.status === "active" && (m.role === "owner" || m.role === "admin"));

  // Posting for a company is chosen in step two, so anyone who can do that sees
  // the business types as well.
  const jobTypes = postableJobTypes(user, postableCompanies.length > 0);

  const publish = useMutation({
    mutationFn: () =>
      jobsApi.create({
        company_id: form.postAs ? Number(form.postAs) : null,
        title: form.title.trim(),
        // There are no date or time fields on a job yet, so they go in the description.
        description: [
          form.description.trim(),
          ...(recruiting ? [`Start date: ${form.date}`] : [`Preferred date: ${form.date}`, `Preferred time: ${form.time}`]),
        ]
          .filter(Boolean)
          .join("\n"),
        location: form.location.trim(),
        ...jobClassification(form.service),
        budget: Number(form.budget),
        ...(recruiting ? { vacancy_count: Number(form.vacancies) } : {}),
        requires_right_to_work: form.rightToWork,
      }),
    onSuccess: (job) => {
      setPublished(job);
      void queryClient.invalidateQueries({ queryKey: ["client"] });
      void queryClient.invalidateQueries({ queryKey: ["subscription-access"] });
    },
  });

  // The business types need a company unless the account itself is a business.
  const canPostType = postableJobTypes(user, form.postAs !== "").some((type) => type.value === form.service);

  const stepErrors = [
    !form.title.trim() ? "Add a job title." : !form.description.trim() ? "Describe the job." : recruiting && !(Number.isInteger(Number(form.vacancies)) && Number(form.vacancies) > 0) ? "Say how many people you need." : null,
    !form.location.trim() ? "Add the location, including the postcode." : !(Number(form.budget) > 0) ? (recruiting ? "Add the pay." : "Add a budget.") : !canPostType ? "Choose your company under “Post as” for this type of work." : null,
    null,
  ];
  const [showErrors, setShowErrors] = useState(false);
  const next = () => {
    if (stepErrors[step]) {
      setShowErrors(true);
      return;
    }
    setShowErrors(false);
    setStep((s) => Math.min(steps.length - 1, s + 1));
  };

  const reset = () => {
    setPublished(null);
    setStep(0);
    publish.reset();
  };

  if (published?.status === "pending_payment") {
    return (
      <section className="dashboard-card mx-auto max-w-xl p-6 sm:p-8">
        <p className="section-kicker">Payment pending</p>
        <h1 className="mt-2 font-display text-2xl font-semibold">One step left to publish</h1>
        <div className="mt-4">
          <PaygCheckoutPanel job={published} />
        </div>
        <Button variant="ghost" className="mt-4" onClick={reset}>
          Post another job
        </Button>
      </section>
    );
  }

  if (published) {
    return (
      <section className="dashboard-card mx-auto max-w-xl p-8 text-center">
        <span className="mx-auto flex h-14 w-14 items-center justify-center rounded-full bg-soft-green">
          <Check className="text-brand-leaf" />
        </span>
        <h1 className="mt-5 font-display text-2xl font-semibold">Your job is live</h1>
        <p className="mt-2 text-sm text-muted-foreground">Trusted professionals can now apply. We'll let you know when they do.</p>
        <div className="mt-6 flex justify-center gap-2">
          <Button asChild variant="outline">
            <Link to="/client/jobs">See my jobs</Link>
          </Button>
          <Button onClick={reset}>Post another job</Button>
        </div>
      </section>
    );
  }

  return (
    <>
      <PortalTitle title="Post a job" description="Tell us what you need and receive applications from trusted local professionals." />

      <ol className="dashboard-card mb-5 grid gap-3 p-4 sm:grid-cols-3" aria-label="Steps">
        {steps.map((s, index) => (
          <li key={s.title} className="flex items-center gap-3" aria-current={index === step ? "step" : undefined}>
            <span
              className={cn(
                "flex h-9 w-9 shrink-0 items-center justify-center rounded-full text-sm font-bold",
                index < step ? "bg-brand-leaf text-primary-foreground" : index === step ? "bg-brand-blue text-white" : "bg-muted text-muted-foreground",
              )}
            >
              {index < step ? <Check className="h-4 w-4" aria-hidden="true" /> : index + 1}
            </span>
            <span>
              <span className={cn("block text-sm font-semibold", index > step && "text-muted-foreground")}>{s.title}</span>
              <span className="block text-xs text-muted-foreground">{s.hint}</span>
            </span>
          </li>
        ))}
      </ol>

      <div className="grid gap-5 lg:grid-cols-[minmax(0,1fr)_20rem]">
        <section className="dashboard-card min-w-0 p-5 sm:p-6">
          {publish.isError && (
            <div className="mb-5">
              <PostingLimitNotice error={publish.error} />
            </div>
          )}

          {step === 0 && (
            <div className="space-y-5">
              <div>
                <h2 className="font-display text-xl font-semibold">Job details</h2>
                <p className="text-sm text-muted-foreground">Tell professionals what the job involves.</p>
              </div>
              <div>
                <label htmlFor={ids.title} className="text-sm font-semibold">
                  Job title
                </label>
                <Input id={ids.title} className="mt-1.5" value={form.title} onChange={(e) => update("title", e.target.value)} placeholder={recruiting ? "e.g. Full-time housekeeper" : "e.g. Weekly clean for a two-bedroom flat"} maxLength={120} />
              </div>
              <div>
                <label htmlFor={ids.description} className="text-sm font-semibold">
                  Job description
                </label>
                <Textarea
                  id={ids.description}
                  className="mt-1.5 min-h-32"
                  value={form.description}
                  onChange={(e) => update("description", e.target.value.slice(0, MAX_DESCRIPTION))}
                  placeholder={recruiting ? "The role, the hours, how pay works and the experience you're looking for." : "What needs doing, how big the space is, anything to bring or know before arriving."}
                />
                <p className="mt-1 text-right text-xs text-muted-foreground">
                  {form.description.length}/{MAX_DESCRIPTION}
                </p>
              </div>
              <fieldset>
                <legend className="text-sm font-semibold">Type of work</legend>
                <div className="mt-2 grid grid-cols-2 gap-2 sm:grid-cols-3 xl:grid-cols-4">
                  {jobTypes.map((type) => {
                    const tile = serviceTiles[type.value];
                    const selected = form.service === type.value;
                    return (
                      <label
                        key={type.value}
                        className={cn(
                          "relative flex cursor-pointer items-center gap-2 rounded-lg border p-3 text-sm transition-colors focus-within:ring-2 focus-within:ring-ring",
                          selected ? "border-primary bg-primary/5 font-semibold" : "border-border hover:border-primary/40",
                        )}
                      >
                        <input
                          type="radio"
                          name="service"
                          className="sr-only"
                          checked={selected}
                          onChange={() => update("service", type.value)}
                        />
                        <tile.icon className={cn("h-4 w-4 shrink-0", selected ? "text-brand-leaf" : "text-muted-foreground")} aria-hidden="true" />
                        {tile.label}
                        {selected && <CheckCircle2 className="absolute right-1.5 top-1.5 h-3.5 w-3.5 text-brand-leaf" aria-hidden="true" />}
                      </label>
                    );
                  })}
                </div>
                {user?.account_family === "household" && jobTypes.length === 3 && (
                  <p className="mt-2 text-xs text-muted-foreground">Airbnb and commercial cleaning can be posted from business and company accounts.</p>
                )}
              </fieldset>
              {recruiting && (
                <div className="max-w-xs">
                  <label htmlFor={ids.vacancies} className="text-sm font-semibold">
                    Number of vacancies
                  </label>
                  <Input id={ids.vacancies} type="number" min={1} step={1} inputMode="numeric" className="mt-1.5" value={form.vacancies} onChange={(e) => update("vacancies", e.target.value)} />
                </div>
              )}
              <label htmlFor={ids.rightToWork} className="flex items-start gap-2 text-sm">
                <input id={ids.rightToWork} type="checkbox" className="mt-1" checked={form.rightToWork} onChange={(e) => update("rightToWork", e.target.checked)} />
                <span>
                  <span className="font-semibold">Only people with a right to work check can apply</span>
                  <span className="block text-xs text-muted-foreground">They need an approved right to work document on Jobira. Leave this off to reach more people.</span>
                </span>
              </label>
            </div>
          )}

          {step === 1 && (
            <div className="space-y-5">
              <div>
                <h2 className="font-display text-xl font-semibold">Location & schedule</h2>
                <p className="text-sm text-muted-foreground">Where the work is, when you'd like it and what you'd like to pay.</p>
              </div>
              <div>
                <label htmlFor={ids.location} className="text-sm font-semibold">
                  Location
                </label>
                <div className="relative mt-1.5">
                  <MapPin className="absolute left-3 top-2.5 h-4 w-4 text-muted-foreground" aria-hidden="true" />
                  <Input id={ids.location} className="pl-9" value={form.location} onChange={(e) => update("location", e.target.value)} placeholder="e.g. Flat 2, 10 High Street, M1 1AE" aria-describedby={`${ids.location}-hint`} />
                </div>
                <p id={`${ids.location}-hint`} className="mt-1 text-xs text-muted-foreground">
                  Include the UK postcode so nearby professionals can be matched. Only the area (like M1) is shown publicly; the full address goes to the person you book.
                </p>
              </div>
              <div className="grid gap-5 sm:grid-cols-2">
                <div>
                  <label htmlFor={ids.date} className="text-sm font-semibold">
                    {recruiting ? "Start date" : "Preferred date"}
                  </label>
                  <Input id={ids.date} type="date" className="mt-1.5" min={inDays(0)} value={form.date} onChange={(e) => update("date", e.target.value)} />
                </div>
                {!recruiting && <fieldset>
                  <legend className="text-sm font-semibold">Preferred time</legend>
                  <div className="mt-1.5 flex flex-wrap gap-1.5">
                    {timeSlots.map((slot) => (
                      <label
                        key={slot}
                        className={cn(
                          "cursor-pointer rounded-full border px-3 py-1.5 text-xs font-semibold focus-within:ring-2 focus-within:ring-ring",
                          form.time === slot ? "border-primary bg-primary/10" : "border-border text-muted-foreground hover:text-foreground",
                        )}
                      >
                        <input type="radio" name="time" className="sr-only" checked={form.time === slot} onChange={() => update("time", slot)} />
                        {slot}
                      </label>
                    ))}
                  </div>
                </fieldset>}
              </div>
              <div className="grid gap-5 sm:grid-cols-2">
                <div>
                  <label htmlFor={ids.budget} className="text-sm font-semibold">
                    {recruiting ? "Pay" : "Budget"}
                  </label>
                  <div className="relative mt-1.5">
                    <PoundSterling className="absolute left-3 top-2.5 h-4 w-4 text-muted-foreground" aria-hidden="true" />
                    <Input id={ids.budget} type="number" min={1} inputMode="numeric" className="pl-9" value={form.budget} onChange={(e) => update("budget", e.target.value)} placeholder="e.g. 60" />
                  </div>
                </div>
                <p className="flex items-start gap-2 self-end rounded-lg bg-accent/5 p-3 text-xs text-muted-foreground">
                  <Info className="mt-0.5 h-4 w-4 shrink-0 text-accent" aria-hidden="true" />
                  {recruiting ? "Say in the description whether this is per hour, week, month or year." : "A fair budget attracts more applications. Professionals can propose their own rate."}
                </p>
              </div>
              {postableCompanies.length > 0 && (
                <div className="max-w-sm">
                  <label htmlFor={ids.postAs} className="text-sm font-semibold">
                    Post as
                  </label>
                  <select id={ids.postAs} className={cn(selectClassName, "mt-1.5")} value={form.postAs} onChange={(e) => update("postAs", e.target.value)}>
                    <option value="">Myself</option>
                    {postableCompanies.map((m) => (
                      <option key={m.company.id} value={m.company.id}>
                        {m.company.name}
                      </option>
                    ))}
                  </select>
                </div>
              )}
            </div>
          )}

          {step === 2 && (
            <div>
              <h2 className="font-display text-xl font-semibold">Ready to find the right professional?</h2>
              <p className="text-sm text-muted-foreground">Check the details, then publish your job.</p>
              <Summary form={form} className="mt-5" />
              <p className="mt-4 flex items-start gap-2 rounded-lg border border-warning/30 bg-warning/5 p-3 text-xs">
                <Info className="mt-0.5 h-4 w-4 shrink-0 text-warning" aria-hidden="true" />
                Jobira doesn't handle payment for the work. You agree payment directly with the professional you book.
              </p>
            </div>
          )}

          {showErrors && stepErrors[step] && (
            <p role="alert" className="mt-4 text-sm font-semibold text-destructive">
              {stepErrors[step]}
            </p>
          )}

          <div className="mt-6 flex justify-between border-t border-border pt-5">
            <Button variant="outline" disabled={step === 0 || publish.isPending} onClick={() => setStep((s) => Math.max(0, s - 1))}>
              <ArrowLeft /> Back
            </Button>
            {step < steps.length - 1 ? (
              <Button onClick={next}>
                Next step <ArrowRight />
              </Button>
            ) : (
              <Button onClick={() => publish.mutate()} disabled={publish.isPending}>
                {publish.isPending ? <Loader2 className="h-4 w-4 animate-spin" /> : <Check />}
                {publish.isPending ? "Publishing…" : "Publish job"}
              </Button>
            )}
          </div>
        </section>

        <aside className="space-y-5">
          <PostingAllowance />
          {step < 2 && (
            <section className="dashboard-card p-5">
              <h2 className="font-display font-semibold">Posting summary</h2>
              <Summary form={form} className="mt-3" compact />
            </section>
          )}
          <section className="dashboard-card p-5">
            <h2 className="flex items-center gap-2 font-display font-semibold">
              <Lightbulb className="h-4 w-4 text-warning" aria-hidden="true" /> Tips for a great job post
            </h2>
            <ul className="mt-3 space-y-2 text-sm">
              {["Be clear and detailed about the tasks", "Include the postcode and any access details", "Set a fair budget", "Say when you'd like it done", "Mention anything special (equipment, pets, DBS)"].map((tip) => (
                <li key={tip} className="flex items-start gap-2">
                  <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0 text-brand-leaf" aria-hidden="true" />
                  {tip}
                </li>
              ))}
            </ul>
          </section>
        </aside>
      </div>
    </>
  );
}

function Summary({ form, className, compact = false }: { form: { title: string; service: string; location: string; date: string; time: string; budget: string; vacancies: string }; className?: string; compact?: boolean }) {
  const recruiting = form.service === "recruitment";
  const rows: [string, string][] = [
    ["Job", form.title || "—"],
    ["Type of work", jobCategory(form.service)],
    ...(recruiting ? ([["Vacancies", form.vacancies || "—"]] as [string, string][]) : []),
    ["Location", form.location || "—"],
    [recruiting ? "Starts" : "When", `${form.date ? new Date(form.date).toLocaleDateString("en-GB", { day: "numeric", month: "short", year: "numeric" }) : "—"}${recruiting ? "" : ` · ${form.time}`}`],
    [recruiting ? "Pay" : "Budget", Number(form.budget) > 0 ? `£${form.budget}` : "—"],
  ];
  return (
    <dl className={cn("divide-y divide-border text-sm", !compact && "rounded-lg border border-border px-4", className)}>
      {rows.map(([label, value]) => (
        <div key={label} className="flex justify-between gap-4 py-2.5">
          <dt className="text-muted-foreground">{label}</dt>
          <dd className="text-right font-semibold [overflow-wrap:anywhere]">{value}</dd>
        </div>
      ))}
    </dl>
  );
}

function PostingAllowance() {
  const dashboard = useQuery({ queryKey: ["client", "dashboard"], queryFn: () => clientDashboardApi.getMine() });
  const d = dashboard.data;
  if (!d) return null;

  if (d.premium) {
    return (
      <section className="dashboard-card p-5">
        <h2 className="font-display font-semibold">Your posting allowance</h2>
        <p className="mt-2 flex items-center gap-2 text-sm">
          <CheckCircle2 className="h-4 w-4 text-brand-leaf" aria-hidden="true" />
          Your plan includes job posting.
        </p>
      </section>
    );
  }

  const left = Math.max(0, d.free_job_post_limit - d.job_post_count);
  const used = d.free_job_post_limit > 0 ? Math.min(100, Math.round((d.job_post_count / d.free_job_post_limit) * 100)) : 100;

  return (
    <section className="dashboard-card p-5">
      <div className="flex items-center justify-between">
        <h2 className="font-display font-semibold">Your posting allowance</h2>
        <Link to="/pricing" className="text-xs font-semibold text-brand-blue hover:underline">
          View plans
        </Link>
      </div>
      <div className="mt-3 flex items-center gap-3">
        <span className="flex h-12 w-12 shrink-0 items-center justify-center rounded-full bg-soft-green text-brand-leaf">
          <FileText className="h-5 w-5" aria-hidden="true" />
        </span>
        <div className="min-w-0 flex-1">
          <p className="font-semibold">
            {left} free {left === 1 ? "post" : "posts"} remaining
          </p>
          <p className="text-xs text-muted-foreground">
            You've used {d.job_post_count} of {d.free_job_post_limit} · {d.jobs_posted_today} of {d.daily_job_post_limit} today
          </p>
          <div className="mt-2 h-1.5 overflow-hidden rounded-full bg-muted" role="progressbar" aria-label="Free job posts used" aria-valuenow={d.job_post_count} aria-valuemin={0} aria-valuemax={d.free_job_post_limit}>
            <div className="h-full rounded-full bg-brand-leaf" style={{ width: `${used}%` }} />
          </div>
        </div>
      </div>
      {!d.can_post_job && <p className="mt-3 text-xs text-muted-foreground">{d.upgrade_message || "You've used your free posts. Choose a plan to post more."}</p>}
    </section>
  );
}

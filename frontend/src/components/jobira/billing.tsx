import { useId, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery } from "@tanstack/react-query";
import { AlertTriangle, CheckCircle2, Clock3, CreditCard, ExternalLink, Loader2, Receipt, Sparkles, XCircle } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  billingApi,
  jobsApi,
  paygApi,
  subscriptionAccessApi,
  subscriptionsApi,
  type CleanerAccessStatus,
  type ClientAccessStatus,
  type Job,
  type PaygJobType,
  type UserRole,
} from "@/lib/api";
import { classifyApiError, errorMessage, isApiErrorStatus } from "@/lib/api-errors";
import {
  formatPence,
  paygJobTypeFor,
  paygJobTypes,
  planTypeLabels,
  rememberPendingPaygJob,
  subscriptionState,
  type SubscriptionState,
} from "@/lib/billing";
import { formatDateTime } from "@/lib/bookings";
import { jobCategory } from "@/lib/job-pulse";
import { cn } from "@/lib/utils";
import { Dialog, FormError, FormField, selectClassName } from "./dialog";
import { PortalTitle } from "./portal-shell";
import { ErrorState, StatePanel } from "./state-panel";

function formatDate(value: string | null | undefined): string {
  if (!value) return "";
  return new Date(value).toLocaleDateString("en-GB", { day: "numeric", month: "long", year: "numeric" });
}

const stateCopy: Record<SubscriptionState["kind"], { label: string; tone: string; icon: typeof CheckCircle2 }> = {
  none: { label: "No plan", tone: "bg-secondary text-muted-foreground", icon: Sparkles },
  trial: { label: "Trial", tone: "bg-accent/10 text-accent", icon: Clock3 },
  active: { label: "Active", tone: "bg-soft-green text-brand-leaf", icon: CheckCircle2 },
  cancelling: { label: "Cancels at period end", tone: "bg-warning/15 text-warning", icon: Clock3 },
  past_due: { label: "Payment failed", tone: "bg-destructive/10 text-destructive", icon: AlertTriangle },
  cancelled: { label: "Cancelled", tone: "bg-secondary text-muted-foreground", icon: XCircle },
  expired: { label: "Expired", tone: "bg-secondary text-muted-foreground", icon: XCircle },
  pending: { label: "Payment pending", tone: "bg-warning/15 text-warning", icon: Clock3 },
};

export function SubscriptionStatusBadge({ state }: { state: SubscriptionState }) {
  const { label, tone, icon: Icon } = stateCopy[state.kind];
  return (
    <span className={cn("inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-xs font-semibold", tone)}>
      <Icon className="h-3.5 w-3.5" aria-hidden="true" />
      {label}
    </span>
  );
}

function stateDetail(state: SubscriptionState): string {
  switch (state.kind) {
    case "none":
      return "You're on the free tier. Choose a plan to unlock more.";
    case "trial":
      return state.endsAt ? `Your trial ends on ${formatDate(state.endsAt)}.` : "You're on a trial.";
    case "active":
      return state.renewsAt ? `Renews on ${formatDate(state.renewsAt)}.` : "Your plan is active.";
    case "cancelling":
      return `Your plan stays active until ${formatDate(state.cancelAt)}, then it ends. You can resume it from the billing portal before then.`;
    case "past_due":
      return "Your last payment didn't go through. Update your card in the billing portal to keep your plan.";
    case "cancelled":
      return "Your plan has been cancelled. Choose a plan to subscribe again.";
    case "expired":
      return "Your plan has expired. Choose a plan to subscribe again.";
    case "pending":
      return `Stripe reports the status "${state.status}". This usually settles within a few minutes.`;
  }
}

// Opens Stripe's billing portal. A 404 means no Stripe customer exists yet,
// which happens before the first checkout.
export function BillingPortalButton({ variant = "outline" }: { variant?: "outline" | "default" }) {
  const portal = useMutation({
    mutationFn: billingApi.createBillingPortalSession,
    onSuccess: (res) => window.location.assign(res.url),
  });

  return (
    <div className="space-y-2">
      <Button variant={variant} onClick={() => portal.mutate()} disabled={portal.isPending}>
        {portal.isPending ? <Loader2 className="h-4 w-4 animate-spin" /> : <ExternalLink className="h-4 w-4" />}
        Manage billing
      </Button>
      {portal.isError && (
        <FormError>
          {isApiErrorStatus(portal.error, 404)
            ? "You don't have a billing account yet. It's created when you first subscribe."
            : errorMessage(portal.error, "Could not open the billing portal.")}
        </FormError>
      )}
    </div>
  );
}

export function SubscriptionSummary() {
  const subscription = useQuery({ queryKey: ["subscriptions", "me"], queryFn: subscriptionsApi.getMine });
  const plans = useQuery({ queryKey: ["subscriptions", "plans"], queryFn: subscriptionsApi.listPlans });

  if (subscription.isLoading) return <StatePanel kind="loading" title="Loading your plan…" compact />;
  if (subscription.isError) return <ErrorState error={subscription.error} onRetry={() => void subscription.refetch()} compact />;

  const current = subscription.data;
  const state = subscriptionState(current);
  const plan = current?.plan_id ? plans.data?.find((p) => p.id === current.plan_id) : undefined;
  const showPortal = state.kind !== "none";

  return (
    <section className="dashboard-card p-5 sm:p-6" aria-labelledby="current-plan-heading">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="min-w-0">
          <p className="section-kicker">Current plan</p>
          <h2 id="current-plan-heading" className="mt-1 font-display text-xl font-semibold">
            {plan ? plan.name : current?.plan_id ? `Plan #${current.plan_id}` : "Free"}
          </h2>
          {plan && (
            <p className="mt-1 text-sm text-muted-foreground">
              {planTypeLabels[plan.plan_type] ?? plan.plan_type} · {formatPence(plan.price_pence)} / {plan.billing_interval === "annual" ? "year" : "month"}
            </p>
          )}
          <div className="mt-3">
            <SubscriptionStatusBadge state={state} />
          </div>
          <p className="mt-2 max-w-xl text-sm text-muted-foreground">{stateDetail(state)}</p>
        </div>
        <div className="flex flex-col items-start gap-2 sm:items-end">
          {showPortal && <BillingPortalButton />}
          <Button asChild variant={showPortal ? "ghost" : "default"}>
            <Link to="/pricing">{state.kind === "none" ? "See plans" : "Change plan"}</Link>
          </Button>
        </div>
      </div>
    </section>
  );
}

function UsageRow({ label, used, limit }: { label: string; used: number; limit: number }) {
  return (
    <div className="flex items-center justify-between gap-3 py-2 text-sm">
      <span className="text-muted-foreground">{label}</span>
      <span className="font-semibold">{limit > 0 ? `${used} of ${limit}` : used}</span>
    </div>
  );
}

export function AccessSummary({ role }: { role: UserRole }) {
  const isCleaner = role === "cleaner";
  const access = useQuery<CleanerAccessStatus | ClientAccessStatus>({
    queryKey: ["subscription-access", isCleaner ? "cleaner" : "client"],
    queryFn: () => (isCleaner ? subscriptionAccessApi.cleanerMe() : subscriptionAccessApi.clientMe()),
    enabled: role !== "admin",
  });

  if (role === "admin") return null;
  if (access.isLoading) return <StatePanel kind="loading" title="Loading usage…" compact />;
  if (access.isError) return <ErrorState error={access.error} onRetry={() => void access.refetch()} compact />;
  const data = access.data;
  if (!data) return null;

  return (
    <section className="dashboard-card p-5 sm:p-6" aria-labelledby="usage-heading">
      <p className="section-kicker">Usage</p>
      <h2 id="usage-heading" className="mt-1 font-display text-lg font-semibold">What your account can do</h2>
      <div className="mt-3 divide-y divide-border">
        {"can_apply" in data ? (
          <>
            <UsageRow label="Applications today" used={data.applications_today} limit={data.daily_application_limit} />
            <UsageRow label="Applications in total" used={data.application_count} limit={data.free_application_limit} />
            <UsageRow label="Can apply now" used={data.can_apply ? 1 : 0} limit={0} />
          </>
        ) : (
          <>
            <UsageRow label="Jobs posted today" used={data.jobs_posted_today} limit={data.daily_job_post_limit} />
            <UsageRow label="Jobs posted in total" used={data.job_post_count} limit={data.free_job_post_limit} />
          </>
        )}
      </div>
      {"can_apply" in data ? (
        !data.can_apply && <p className="mt-3 text-sm text-warning">{data.upgrade_message || "You can't apply to more jobs right now."}</p>
      ) : (
        !data.can_post_job && (
          <p className="mt-3 text-sm text-warning">
            {data.upgrade_message || "You've used your free job posts."} New jobs will need a posting fee or a plan.
          </p>
        )
      )}
    </section>
  );
}

const paymentStatusTone: Record<string, string> = {
  paid: "bg-soft-green text-brand-leaf",
  pending: "bg-warning/15 text-warning",
  failed: "bg-destructive/10 text-destructive",
  cancelled: "bg-secondary text-muted-foreground",
  expired: "bg-secondary text-muted-foreground",
};

export function PaygReceipts() {
  const payments = useQuery({ queryKey: ["payg", "payments"], queryFn: paygApi.listMine });

  return (
    <section className="dashboard-card p-5 sm:p-6" aria-labelledby="receipts-heading">
      <p className="section-kicker">Pay as you go</p>
      <h2 id="receipts-heading" className="mt-1 font-display text-lg font-semibold">Job posting payments</h2>
      <p className="mt-1 text-xs text-muted-foreground">
        Fees for publishing jobs on Jobira. Payments for cleaning work are arranged directly with your cleaner and never go through Jobira.
      </p>
      <div className="mt-4">
        {payments.isLoading ? (
          <StatePanel kind="loading" title="Loading payments…" compact />
        ) : payments.isError ? (
          <ErrorState error={payments.error} onRetry={() => void payments.refetch()} compact />
        ) : (payments.data ?? []).length === 0 ? (
          <StatePanel kind="empty" title="No posting payments yet" compact />
        ) : (
          <ul className="divide-y divide-border">
            {payments.data!.map((payment) => (
              <li key={payment.id} className="flex flex-wrap items-center justify-between gap-3 py-3 text-sm">
                <div className="flex items-center gap-3">
                  <Receipt className="h-4 w-4 text-muted-foreground" aria-hidden="true" />
                  <div>
                    <p className="font-semibold">
                      Job #{payment.job_id} · {paygJobTypes.find((t) => t.value === payment.job_type)?.label ?? payment.job_type}
                    </p>
                    <p className="text-xs text-muted-foreground">{formatDateTime(payment.created_at)}</p>
                  </div>
                </div>
                <div className="flex items-center gap-3">
                  <span className={cn("rounded-full px-2 py-0.5 text-xs font-semibold capitalize", paymentStatusTone[payment.status] ?? "bg-secondary")}>
                    {payment.status}
                  </span>
                  <strong>{formatPence(payment.amount_pence, payment.currency)}</strong>
                </div>
              </li>
            ))}
          </ul>
        )}
      </div>
    </section>
  );
}

// Pays the posting fee for a job that came back pending_payment, then
// sends the client to Stripe. The job is published by the Stripe webhook,
// so the return page refetches it rather than trusting the redirect.
export function PaygCheckoutPanel({ job }: { job: Job }) {
  const selectId = useId();
  // Only older jobs with a free-text type need the client to choose.
  const known = paygJobTypeFor(job.job_type);
  const [jobType, setJobType] = useState<PaygJobType | "">(known ?? "");

  const fee = useQuery({
    queryKey: ["payg", "fee", jobType],
    queryFn: () => paygApi.getFee(jobType as PaygJobType),
    enabled: jobType !== "",
  });

  const checkout = useMutation({
    mutationFn: async () => {
      if (!jobType) throw new Error("Choose a posting category first.");
      const payment = await paygApi.createPayment({ job_id: job.id, job_type: jobType });
      const session = await paygApi.createCheckout({ payment_id: payment.id, job_id: job.id, job_type: jobType });
      return session;
    },
    onSuccess: (session) => {
      rememberPendingPaygJob(job.id);
      window.location.assign(session.url);
    },
  });

  return (
    <div className="space-y-4">
      <p className="text-sm text-muted-foreground">
        "{job.title}" is saved but not published. Pay the one-off posting fee to publish it, or choose a plan that includes posting.
      </p>
      <FormField id={selectId} label="Posting category" hint="The fee depends on the kind of job.">
        <select disabled={known !== null} id={selectId} className={selectClassName} value={jobType} onChange={(e) => setJobType(e.target.value as PaygJobType | "")}>
          <option value="">Choose a category</option>
          {paygJobTypes.map((type) => (
            <option key={type.value} value={type.value}>
              {type.label}
            </option>
          ))}
        </select>
      </FormField>

      {jobType !== "" && (
        <div className="rounded-lg border border-border bg-secondary/40 p-4 text-sm">
          {fee.isLoading ? (
            <span className="flex items-center gap-2 text-muted-foreground">
              <Loader2 className="h-4 w-4 animate-spin" /> Checking the fee…
            </span>
          ) : fee.isError ? (
            <span className="text-destructive">{errorMessage(fee.error, "Could not load the posting fee.")}</span>
          ) : fee.data ? (
            <span>
              Posting fee: <strong>{formatPence(fee.data.amount_price, fee.data.currency)}</strong>, paid once to Jobira.
            </span>
          ) : null}
        </div>
      )}

      {checkout.isError && <FormError>{errorMessage(checkout.error, "Could not start the payment.")}</FormError>}

      <div className="flex flex-wrap gap-2">
        <Button onClick={() => checkout.mutate()} disabled={!fee.data || checkout.isPending}>
          {checkout.isPending ? <Loader2 className="h-4 w-4 animate-spin" /> : <CreditCard className="h-4 w-4" />}
          {fee.data ? `Pay ${formatPence(fee.data.amount_price, fee.data.currency)} and publish` : "Pay and publish"}
        </Button>
        <Button variant="outline" asChild>
          <Link to="/pricing">See plans</Link>
        </Button>
      </div>
    </div>
  );
}

export function PaygCheckoutDialog({ job, onClose }: { job: Job; onClose: () => void }) {
  return (
    <Dialog title="Publish your job" kicker="Posting fee" onClose={onClose} size="md">
      <PaygCheckoutPanel job={job} />
    </Dialog>
  );
}

// Shown when creating a job hits a free-tier limit.
export function PostingLimitNotice({ error }: { error: unknown }) {
  if (classifyApiError(error) !== "limit") return <FormError>{errorMessage(error, "Could not post the job.")}</FormError>;

  return (
    <StatePanel
      kind="limit"
      title="You've reached your free job posts"
      message={`${errorMessage(error)}. Choose a plan that includes posting to keep publishing jobs.`}
      action={
        <Button asChild size="sm">
          <Link to="/pricing">See plans</Link>
        </Button>
      }
      compact
    />
  );
}

function PendingPaymentJobs() {
  const [paying, setPaying] = useState<Job | null>(null);
  const jobs = useQuery({ queryKey: ["client", "jobs"], queryFn: jobsApi.listMine });
  const pending = (jobs.data ?? []).filter((job) => job.status === "pending_payment");

  if (jobs.isLoading || jobs.isError || pending.length === 0) return null;

  return (
    <section className="dashboard-card p-5 sm:p-6" aria-labelledby="pending-jobs-heading">
      <p className="section-kicker">Payment pending</p>
      <h2 id="pending-jobs-heading" className="mt-1 font-display text-lg font-semibold">Jobs waiting to be published</h2>
      <ul className="mt-3 divide-y divide-border">
        {pending.map((job) => (
          <li key={job.id} className="flex flex-wrap items-center justify-between gap-3 py-3 text-sm">
            <div>
              <p className="font-semibold">{job.title}</p>
              <p className="text-xs text-muted-foreground">
                {job.location} · {jobCategory(job.job_type)}
              </p>
            </div>
            <Button size="sm" onClick={() => setPaying(job)}>
              <CreditCard className="h-4 w-4" />
              Pay to publish
            </Button>
          </li>
        ))}
      </ul>
      {paying && <PaygCheckoutDialog job={paying} onClose={() => setPaying(null)} />}
    </section>
  );
}

export function PlanAndBillingPage({ role }: { role: UserRole }) {
  return (
    <>
      <PortalTitle
        title="Plan and billing"
        description="Your Jobira plan, usage and payments to Jobira. Payments for cleaning work are agreed directly between clients and cleaners."
      />
      <div className="grid gap-4 lg:grid-cols-[1.4fr_1fr]">
        <div className="space-y-4">
          <SubscriptionSummary />
          {role !== "cleaner" && <PendingPaymentJobs />}
          <PaygReceipts />
        </div>
        <AccessSummary role={role} />
      </div>
    </>
  );
}

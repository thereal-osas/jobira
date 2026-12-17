import { useEffect, useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { CheckCircle2, Clock3, Loader2, XCircle } from "lucide-react";
import { Button } from "@/components/ui/button";
import { jobsApi, subscriptionsApi } from "@/lib/api";
import { useAuth } from "@/lib/auth-context";
import { subscriptionState, takePendingPaygJob } from "@/lib/billing";
import { portalPathForRole } from "@/lib/route-guards";
import { PublicShell } from "./shell";
import { ErrorState } from "./state-panel";
import { SubscriptionStatusBadge } from "./billing";

// Stripe confirms payments through the webhook, which can land a few
// seconds after the redirect, so the return page polls for a short while.
const pollIntervalMs = 3000;
const pollWindowMs = 45000;

function useStillPolling(): boolean {
  const [polling, setPolling] = useState(true);
  useEffect(() => {
    const timer = window.setTimeout(() => setPolling(false), pollWindowMs);
    return () => window.clearTimeout(timer);
  }, []);
  return polling;
}

function ReturnCard({ icon, title, children }: { icon: ReactNode; title: string; children: ReactNode }) {
  return (
    <PublicShell>
      <section className="page-wrap py-16">
        <div className="dashboard-card mx-auto max-w-xl p-8 text-center">
          <span className="mx-auto flex h-14 w-14 items-center justify-center rounded-full bg-secondary">{icon}</span>
          <h1 className="mt-5 font-display text-2xl font-semibold">{title}</h1>
          <div className="mt-3 space-y-4 text-sm text-muted-foreground">{children}</div>
        </div>
      </section>
    </PublicShell>
  );
}

function PaygReturn({ jobId }: { jobId: number }) {
  const polling = useStillPolling();
  const job = useQuery({
    queryKey: ["jobs", jobId],
    queryFn: () => jobsApi.getById(jobId),
    refetchInterval: (query) => (polling && query.state.data?.status === "pending_payment" ? pollIntervalMs : false),
  });

  if (job.isLoading) {
    return <ReturnCard icon={<Loader2 className="h-6 w-6 animate-spin text-primary" />} title="Checking your payment…">{null}</ReturnCard>;
  }

  if (job.isError) {
    return (
      <ReturnCard icon={<XCircle className="h-6 w-6 text-destructive" />} title="We couldn't check your job">
        <ErrorState error={job.error} onRetry={() => void job.refetch()} compact />
      </ReturnCard>
    );
  }

  const published = job.data?.status === "open";

  return (
    <ReturnCard
      icon={published ? <CheckCircle2 className="h-6 w-6 text-brand-leaf" /> : <Clock3 className="h-6 w-6 text-warning" />}
      title={published ? "Your job is live" : "Payment is being confirmed"}
    >
      <p>
        {published
          ? `"${job.data?.title}" is published and cleaners can now apply.`
          : polling
            ? "Stripe hasn't confirmed the payment yet. This page checks again every few seconds."
            : "We haven't had confirmation from Stripe yet. Check My jobs in a few minutes; the job is published as soon as the payment is confirmed."}
      </p>
      {!published && polling && <Loader2 className="mx-auto h-5 w-5 animate-spin text-primary" aria-label="Checking" />}
      <Button asChild>
        <Link to="/client/jobs">Go to My jobs</Link>
      </Button>
    </ReturnCard>
  );
}

function SubscriptionReturn() {
  const { user } = useAuth();
  const polling = useStillPolling();
  const subscription = useQuery({
    queryKey: ["subscriptions", "me"],
    queryFn: subscriptionsApi.getMine,
    refetchInterval: (query) => {
      const kind = subscriptionState(query.state.data).kind;
      return polling && kind !== "active" && kind !== "trial" ? pollIntervalMs : false;
    },
  });

  const billingPath = user?.role === "cleaner" ? "/cleaner/billing" : portalPathForRole(user?.role) === "/client" ? "/client/payments" : portalPathForRole(user?.role);

  if (subscription.isLoading) {
    return <ReturnCard icon={<Loader2 className="h-6 w-6 animate-spin text-primary" />} title="Checking your subscription…">{null}</ReturnCard>;
  }

  if (subscription.isError) {
    return (
      <ReturnCard icon={<XCircle className="h-6 w-6 text-destructive" />} title="We couldn't check your subscription">
        <ErrorState error={subscription.error} onRetry={() => void subscription.refetch()} compact />
      </ReturnCard>
    );
  }

  const state = subscriptionState(subscription.data);
  const confirmed = state.kind === "active" || state.kind === "trial";

  return (
    <ReturnCard
      icon={confirmed ? <CheckCircle2 className="h-6 w-6 text-brand-leaf" /> : <Clock3 className="h-6 w-6 text-warning" />}
      title={confirmed ? "Your plan is active" : "Payment is being confirmed"}
    >
      <div className="flex justify-center">
        <SubscriptionStatusBadge state={state} />
      </div>
      <p>
        {confirmed
          ? "Thanks for subscribing. Your new features are ready to use."
          : polling
            ? "Stripe hasn't confirmed the payment yet. This page checks again every few seconds."
            : "We haven't had confirmation from Stripe yet. Your plan will update on the billing page once the payment is confirmed."}
      </p>
      {!confirmed && polling && <Loader2 className="mx-auto h-5 w-5 animate-spin text-primary" aria-label="Checking" />}
      <Button asChild>
        <Link to={billingPath}>Go to plan and billing</Link>
      </Button>
    </ReturnCard>
  );
}

export function BillingSuccessPage() {
  const queryClient = useQueryClient();
  const [paygJobId] = useState(takePendingPaygJob);

  useEffect(() => {
    void queryClient.invalidateQueries({ queryKey: ["subscriptions"] });
    void queryClient.invalidateQueries({ queryKey: ["subscription-access"] });
    void queryClient.invalidateQueries({ queryKey: ["payg"] });
    void queryClient.invalidateQueries({ queryKey: ["client", "jobs"] });
  }, [queryClient]);

  return paygJobId ? <PaygReturn jobId={paygJobId} /> : <SubscriptionReturn />;
}

export function BillingCancelPage() {
  const [paygJobId] = useState(takePendingPaygJob);

  return (
    <ReturnCard icon={<XCircle className="h-6 w-6 text-muted-foreground" />} title="Checkout cancelled">
      <p>
        {paygJobId
          ? "You haven't been charged and your job is still waiting to be published. You can pay the posting fee from My jobs whenever you're ready."
          : "You haven't been charged and your plan hasn't changed."}
      </p>
      <Button asChild>
        <Link to={paygJobId ? "/client/jobs" : "/pricing"}>{paygJobId ? "Go to My jobs" : "Back to plans"}</Link>
      </Button>
    </ReturnCard>
  );
}

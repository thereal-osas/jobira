import { useId, useState } from "react";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery } from "@tanstack/react-query";
import { ArrowRight, BarChart3, BriefcaseBusiness, Building2, CheckCircle2, Loader2, ShieldCheck, Tag, Users, XCircle } from "lucide-react";
import { PublicShell } from "@/components/jobira/shell";
import { PricingCard } from "@/components/jobira/shared";
import { SubscriptionStatusBadge } from "@/components/jobira/billing";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { Accordion, AccordionContent, AccordionItem, AccordionTrigger } from "@/components/ui/accordion";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useAuth } from "@/lib/auth-context";
import { billingApi, subscriptionsApi, type SubscriptionPlan, type UserPayload, type UserRole } from "@/lib/api";
import { errorMessage } from "@/lib/api-errors";
import { formatPence, planAudiences, planFeatures, planTypeLabels, subscriptionState } from "@/lib/billing";
import { cn } from "@/lib/utils";

export const Route = createFileRoute("/pricing")({
  head: () => ({
    meta: [
      { title: "Pricing | Jobira" },
      { name: "description", content: "Jobira plans for households, professionals, teams, companies and recruiters, billed monthly or annually." },
      { property: "og:title", content: "Pricing | Jobira" },
      { property: "og:type", content: "website" },
    ],
  }),
  component: PricingPage,
});

type Interval = "monthly" | "annual";
type Audience = (typeof planAudiences)[number]["roleType"];

// The API only sells a plan to the account type it was made for. Accounts from
// before sign-up asked for a type are matched by role.
function canChoose(user: UserPayload | null, plan: SubscriptionPlan): boolean {
  if (!user) return true;
  return user.account_family ? plan.plan_type === user.account_family : plan.role_type === user.role;
}

function audienceForRole(role: UserRole | undefined): Audience {
  return planAudiences.find((a) => a.roleType === role)?.roleType ?? "client";
}

const tierLabels = { legacy: "", standard: "Standard", premium: "Premium" };

function annualSaving(plan: SubscriptionPlan, plans: SubscriptionPlan[]): number {
  if (plan.billing_interval !== "annual") return 0;
  const monthly = plans.find((p) => p.plan_type === plan.plan_type && p.role_type === plan.role_type && p.subscription_tier === plan.subscription_tier && p.billing_interval === "monthly");
  return monthly ? monthly.price_pence * 12 - plan.price_pence : 0;
}

function PricingPage() {
  const { user, isAuthenticated } = useAuth();
  const navigate = useNavigate();
  const promoId = useId();

  const [interval, setBillingInterval] = useState<Interval>("monthly");
  const [audience, setAudience] = useState<Audience>(audienceForRole(user?.role));
  const [promoCode, setPromoCode] = useState("");

  const plansQuery = useQuery({ queryKey: ["subscriptions", "plans"], queryFn: subscriptionsApi.listPlans });
  const subscriptionQuery = useQuery({
    queryKey: ["subscriptions", "me"],
    queryFn: subscriptionsApi.getMine,
    enabled: isAuthenticated,
  });

  const promo = useMutation({
    mutationFn: (code: string) => billingApi.validatePromoCode({ code, plan_id: 0 }),
  });

  const checkout = useMutation({
    mutationFn: (plan: SubscriptionPlan) =>
      billingApi.createCheckoutSession({
        plan_id: plan.id,
        ...(promo.data?.valid ? { promo_code: promo.data.code } : {}),
      }),
    onSuccess: (session) => window.location.assign(session.url),
  });

  const plans = plansQuery.data ?? [];
  const audiences = planAudiences.filter((a) => plans.some((p) => p.role_type === a.roleType));
  const visible = plans
    .filter((p) => p.role_type === audience && p.billing_interval === interval)
    .sort((a, b) => a.price_pence - b.price_pence);

  const current = subscriptionQuery.data;
  const currentState = subscriptionState(current);
  const currentLive = currentState.kind === "active" || currentState.kind === "trial" || currentState.kind === "cancelling";
  const currentPlan = current?.plan_id ? plans.find((p) => p.id === current.plan_id) : undefined;

  const choose = (plan: SubscriptionPlan) => {
    if (!isAuthenticated) {
      void navigate({ to: "/login", search: { redirect: "/pricing" } });
      return;
    }
    checkout.mutate(plan);
  };

  return (
    <PublicShell>
      <section className="relative overflow-hidden border-b border-border">
        <svg aria-hidden="true" viewBox="0 0 200 200" className="pointer-events-none absolute -right-6 top-6 hidden h-56 w-56 opacity-90 lg:block">
          <path d="M70 20 C130 45 140 120 75 180 C25 130 25 60 70 20 Z" fill="var(--brand-leaf)" opacity="0.75" />
          <path d="M125 55 C180 75 185 145 125 190 C95 155 95 95 125 55 Z" fill="var(--brand-blue)" opacity="0.7" />
        </svg>
        <div className="page-wrap relative grid gap-8 py-14 lg:grid-cols-[1fr_auto] lg:py-20">
          <div className="max-w-3xl">
            <p className="section-kicker">Pricing</p>
            <h1 className="mt-4 font-display text-4xl font-medium leading-[1.06] sm:text-5xl lg:text-6xl">
              Simple pricing. <em className="font-normal text-brand-leaf">More opportunities.</em>
            </h1>
            <p className="mt-5 max-w-2xl text-base leading-7 text-muted-foreground sm:text-lg">
              Plans cover using Jobira. Professionals keep everything they earn: payment for the work is agreed directly between clients and professionals and never goes through Jobira.
            </p>
            <ul className="mt-6 flex flex-wrap gap-x-6 gap-y-3 text-sm">
              {(audience === "cleaner"
                ? [
                    [BriefcaseBusiness, "Apply for real jobs"],
                    [ShieldCheck, "Build your reputation"],
                    [Users, "Get repeat clients"],
                    [BarChart3, "Keep 100% of what you earn"],
                  ]
                : [
                    [BriefcaseBusiness, "Post jobs in minutes"],
                    [ShieldCheck, "Hire trusted professionals"],
                    [Users, "Rebook the people you like"],
                    [BarChart3, "No commission on the work"],
                  ]
              ).map(([Icon, text]) => {
                const I = Icon as typeof Users;
                return (
                  <li key={text as string} className="flex items-center gap-2">
                    <I className="h-4 w-4 text-brand-leaf" aria-hidden="true" />
                    {text as string}
                  </li>
                );
              })}
            </ul>
          </div>
          <p className="hidden self-start border-l border-border pl-6 text-[0.68rem] font-bold uppercase leading-6 tracking-[0.3em] text-muted-foreground lg:mr-40 lg:block">
            People.
            <br />
            Opportunity.
            <br />
            Growth.
          </p>
        </div>
      </section>

      {isAuthenticated && current && (
        <section className="border-b border-border bg-secondary/40 py-4">
          <div className="page-wrap flex flex-wrap items-center justify-center gap-3 text-sm">
            <span>
              Your plan: <strong>{currentPlan?.name ?? (current.plan_id ? `Plan #${current.plan_id}` : "Free")}</strong>
            </span>
            <SubscriptionStatusBadge state={currentState} />
            <Link
              className="font-semibold text-primary underline-offset-4 hover:underline"
              to={user?.role === "cleaner" ? "/cleaner/billing" : "/client/payments"}
            >
              Manage
            </Link>
          </div>
        </section>
      )}

      <section className="py-10">
        <div className="page-wrap space-y-6">
          <div className="flex flex-col items-center gap-4">
            {audiences.length > 1 && (
              <div className="flex flex-wrap justify-center gap-2" role="tablist" aria-label="Who the plan is for">
                {audiences.map((a) => (
                  <Button
                    key={a.roleType}
                    role="tab"
                    aria-selected={audience === a.roleType}
                    variant={audience === a.roleType ? "secondary" : "ghost"}
                    size="sm"
                    onClick={() => setAudience(a.roleType)}
                  >
                    {a.label}
                  </Button>
                ))}
              </div>
            )}

            <div className="inline-flex rounded-full border border-border bg-card p-1" role="radiogroup" aria-label="Billing interval">
              {(["monthly", "annual"] as const).map((value) => (
                <button
                  key={value}
                  type="button"
                  role="radio"
                  aria-checked={interval === value}
                  onClick={() => setBillingInterval(value)}
                  className={cn(
                    "rounded-full px-4 py-1.5 text-sm font-semibold transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                    interval === value ? "bg-primary text-primary-foreground" : "text-muted-foreground hover:text-foreground",
                  )}
                >
                  {value === "monthly" ? "Monthly" : "Annual"}
                </button>
              ))}
            </div>
          </div>

          {isAuthenticated && (
            <div className="mx-auto max-w-xl">
              <form
                className="flex flex-col gap-3 rounded-xl border border-border bg-card p-4 shadow-sm sm:flex-row sm:items-center"
                onSubmit={(e) => {
                  e.preventDefault();
                  if (promoCode.trim()) promo.mutate(promoCode.trim().toUpperCase());
                }}
              >
                <label htmlFor={promoId} className="flex flex-1 items-center gap-2">
                  <Tag className="h-4 w-4 text-primary" aria-hidden="true" />
                  <span className="sr-only">Promo code</span>
                  <Input
                    id={promoId}
                    placeholder="Have a promo code?"
                    value={promoCode}
                    onChange={(e) => {
                      setPromoCode(e.target.value);
                      promo.reset();
                    }}
                    className="h-9 text-xs font-medium uppercase"
                  />
                </label>
                <Button size="sm" type="submit" disabled={promo.isPending || !promoCode.trim()} className="shrink-0">
                  {promo.isPending ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : "Check code"}
                </Button>
              </form>
              {promo.data?.valid && (
                <p role="status" className="mt-2.5 flex items-center gap-2 text-xs font-semibold text-brand-leaf">
                  <CheckCircle2 className="h-4 w-4 shrink-0" />
                  Code {promo.data.code} is valid{promo.data.description ? `: ${promo.data.description}` : ""}. Enter it on the Stripe payment page to apply it.
                </p>
              )}
              {promo.isError && (
                <p role="alert" className="mt-2.5 flex items-center gap-2 text-xs font-semibold text-destructive">
                  <XCircle className="h-4 w-4 shrink-0" />
                  {errorMessage(promo.error, "That code isn't valid.")}
                </p>
              )}
            </div>
          )}

          {checkout.isError && (
            <div className="mx-auto max-w-xl">
              <ErrorState error={checkout.error} compact />
            </div>
          )}

          {plansQuery.isLoading ? (
            <StatePanel kind="loading" title="Loading plans…" />
          ) : plansQuery.isError ? (
            <ErrorState error={plansQuery.error} onRetry={() => void plansQuery.refetch()} />
          ) : visible.length === 0 ? (
            <StatePanel kind="empty" title="No plans available" message="There are no plans for this choice right now." />
          ) : (
            <div className={cn("grid gap-4 md:grid-cols-2", visible.length >= 4 ? "xl:grid-cols-4" : "xl:grid-cols-3")}>
              {visible.map((plan) => {
                const saving = annualSaving(plan, plans);
                const isCurrent = currentLive && current?.plan_id === plan.id;
                const allowed = canChoose(user, plan);
                const label = [planTypeLabels[plan.plan_type] ?? plan.name, tierLabels[plan.subscription_tier]].filter(Boolean).join(" ");

                return (
                  <PricingCard
                    key={plan.id}
                    name={label}
                    price={formatPence(plan.price_pence)}
                    period={plan.billing_interval === "annual" ? "year" : "month"}
                    note={saving > 0 ? `Save ${formatPence(saving)} a year` : undefined}
                    description={plan.name}
                    features={planFeatures(plan)}
                    badge={isCurrent ? "Your plan" : undefined}
                    loading={checkout.isPending && checkout.variables?.id === plan.id}
                    disabled={isCurrent || !allowed || checkout.isPending}
                    buttonLabel={
                      isCurrent
                        ? "Your current plan"
                        : !allowed
                          ? `For ${label} accounts`
                          : isAuthenticated
                            ? `Choose ${label}`
                            : "Log in to choose"
                    }
                    onSelect={() => choose(plan)}
                  />
                );
              })}
            </div>
          )}

          {audience !== "company" && audiences.some((a) => a.roleType === "company") && (
            <section className="dashboard-card flex flex-col gap-4 p-5 lg:flex-row lg:items-center">
              <span className="flex h-12 w-12 shrink-0 items-center justify-center rounded-full bg-soft-green text-brand-leaf">
                <Building2 className="h-5 w-5" aria-hidden="true" />
              </span>
              <div className="flex-1">
                <p className="font-display text-lg font-semibold">Companies & agencies</p>
                <p className="text-sm text-muted-foreground">Cleaning companies, letting agents and property teams: post as your business and manage your team together.</p>
              </div>
              <ul className="grid gap-1.5 text-sm sm:grid-cols-2">
                {["Post jobs as your company", "Add and manage team members", "Team roles and access", "One plan for the business"].map((item) => (
                  <li key={item} className="flex items-center gap-2">
                    <CheckCircle2 className="h-4 w-4 shrink-0 text-brand-leaf" aria-hidden="true" />
                    {item}
                  </li>
                ))}
              </ul>
              <Button variant="outline" onClick={() => setAudience("company")}>
                View company plans <ArrowRight />
              </Button>
            </section>
          )}

          {!isAuthenticated && (
            <p className="text-center text-sm text-muted-foreground">
              New to Jobira?{" "}
              <Link to="/register" className="font-semibold text-primary underline-offset-4 hover:underline">
                Create a free account
              </Link>{" "}
              first, then choose a plan when you need one.
            </p>
          )}
        </div>
      </section>

      <section className="section-pad border-t border-border">
        <div className="page-wrap grid gap-12 lg:grid-cols-[1fr_0.8fr]">
          <div>
            <p className="section-kicker">Questions, answered</p>
            <h2 className="mt-4 font-display text-3xl font-semibold">How billing works</h2>
          <Accordion type="single" collapsible className="border-t border-border">
            {(
              [
                [
                  "What do I pay Jobira for?",
                  "Only for using the platform: a subscription, or a one-off fee to publish a job if you don't have a plan that includes posting. Jobira never takes payment for the work itself.",
                ],
                [
                  "How are professionals paid?",
                  "Clients and professionals agree payment for the work directly between themselves. It doesn't go through Jobira and Jobira takes no commission on it.",
                ],
                [
                  "Can I cancel?",
                  "Yes. Open Manage billing from your plan and billing page. A cancelled plan stays active until the end of the period you've paid for.",
                ],
                [
                  "How do I pay?",
                  "Payments to Jobira are taken securely by Stripe. Your card details are never stored by Jobira.",
                ],
              ] as [string, string][]
            ).map(([question, answer]) => (
              <AccordionItem key={question} value={question}>
                <AccordionTrigger className="py-6 text-base">{question}</AccordionTrigger>
                <AccordionContent className="pb-6 leading-6 text-muted-foreground">{answer}</AccordionContent>
              </AccordionItem>
            ))}
            </Accordion>
          </div>
          <aside className="relative self-start overflow-hidden rounded-xl border border-border bg-secondary/60 p-6">
            <svg aria-hidden="true" viewBox="0 0 120 120" className="absolute -right-5 -top-5 h-28 w-28 opacity-35">
              <path d="M50 10 C85 30 90 75 50 110 C15 80 15 35 50 10 Z" fill="var(--brand-leaf)" />
              <path d="M78 40 C108 52 110 88 78 112 C60 92 60 60 78 40 Z" fill="var(--brand-blue)" opacity="0.7" />
            </svg>
            <span className="flex h-12 w-12 items-center justify-center rounded-full bg-card text-brand-leaf">
              <ShieldCheck className="h-6 w-6" aria-hidden="true" />
            </span>
            <h2 className="mt-4 font-display text-xl font-semibold">Join with confidence</h2>
            <ul className="relative mt-4 space-y-3 text-sm">
              {[
                ["No commission", "Jobira never takes a cut of what clients pay professionals."],
                ["Cancel any time", "Plans stay active until the end of the period you've paid for."],
                ["Secure payments", "Stripe handles payments to Jobira. We never store your card."],
                ["Fair ranking", "Paid plans give you better tools. They don't buy a better reputation."],
              ].map(([title, copy]) => (
                <li key={title} className="flex items-start gap-2">
                  <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0 text-brand-leaf" aria-hidden="true" />
                  <span>
                    <strong className="block">{title}</strong>
                    <span className="text-muted-foreground">{copy}</span>
                  </span>
                </li>
              ))}
            </ul>
          </aside>
        </div>
      </section>
    </PublicShell>
  );
}

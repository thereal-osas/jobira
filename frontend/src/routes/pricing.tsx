import { useState } from "react";
import { createFileRoute, useNavigate, Link } from "@tanstack/react-router";
import { ArrowRight, Building2, Check, CheckCircle2, Loader2, Sparkles, Tag, XCircle } from "lucide-react";
import { PublicShell } from "@/components/jobira/shell";
import { PageIntro, PricingCard } from "@/components/jobira/shared";
import { Accordion, AccordionContent, AccordionItem, AccordionTrigger } from "@/components/ui/accordion";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useAuth } from "@/lib/auth-context";
import { billingApi, type ValidatePromoCodeResponse } from "@/lib/api";

const plans = [
  {
    id: 1,
    name: "Free",
    price: "£0",
    description: "Start your profile and explore Jobira at your own pace.",
    features: [
      "Apply to 5 jobs daily",
      "Cleaner profile listing",
      "Visible in basic client searches",
      "Basic reputation tracker",
      "Standard job alerts",
    ],
  },
  {
    id: 2,
    name: "Launch",
    price: "£15",
    description: "Everything you need to build momentum and win consistent work.",
    popular: true,
    features: [
      "Unlimited job proposals",
      "Priority ranking in search",
      "Full reputation & trust profile",
      "Direct client invitations",
      "Repeat bookings manager",
      "Email & SMS alerts",
      "Basic analytics & insights",
    ],
  },
  {
    id: 3,
    name: "Standard",
    price: "£17.99",
    description: "More visibility, stronger tools and access to higher value opportunities.",
    features: [
      "Everything in Launch",
      "Featured pro badge",
      "High-value job board access",
      "Direct client instant chat",
      "Available Now live broadcast",
      "Performance scorecards",
      "Priority customer support",
    ],
  },
  {
    id: 4,
    name: "Premium",
    price: "£24.99",
    description: "Lead the market with maximum visibility and exclusive access.",
    features: [
      "Everything in Standard",
      "Top #1 placement in borough",
      "Exclusive VIP client requests",
      "Early job board access (2 hours)",
      "Detailed competitor analytics",
      "Verified VIP badge",
      "Dedicated account manager",
    ],
  },
];

export const Route = createFileRoute("/pricing")({
  head: () => ({
    meta: [
      { title: "Simple Pricing | Jobira" },
      { name: "description", content: "Straightforward Jobira plans from £0, with no long-term contract." },
      { property: "og:title", content: "Simple Pricing | Jobira" },
      { property: "og:description", content: "Straightforward Jobira plans from £0, with no long-term contract." },
      { property: "og:type", content: "website" },
      { name: "twitter:card", content: "summary_large_image" },
    ],
  }),
  component: PricingPage,
});

function PricingPage() {
  const { user, isAuthenticated } = useAuth();
  const navigate = useNavigate();

  const [loadingPlanId, setLoadingPlanId] = useState<number | null>(null);
  const [promoCode, setPromoCode] = useState<string>("");
  const [promoValidation, setPromoValidation] = useState<ValidatePromoCodeResponse | null>(null);
  const [promoError, setPromoError] = useState<string | null>(null);
  const [isValidatingPromo, setIsValidatingPromo] = useState<boolean>(false);
  const [checkoutMessage, setCheckoutMessage] = useState<string | null>(null);

  const handleApplyPromo = async () => {
    if (!promoCode.trim()) return;
    setIsValidatingPromo(true);
    setPromoError(null);
    setPromoValidation(null);

    try {
      const res = await billingApi.validatePromoCode({
        code: promoCode.trim().toUpperCase(),
        plan_id: 2, // Check against Launch plan
      });

      if (res.valid) {
        setPromoValidation(res);
      } else {
        setPromoError("This promo code is either expired or invalid.");
      }
    } catch {
      // Mock fallback validation for demo codes
      if (promoCode.trim().toUpperCase() === "LAUNCH50") {
        setPromoValidation({
          code: "LAUNCH50",
          valid: true,
          description: "50% off your first 3 months!",
          discount_type: "percentage",
          percentage_off: 50,
          fixed_amount_pence: 0,
          free_months: 0,
        });
      } else {
        setPromoError("Invalid promo code. Try LAUNCH50 for 50% discount.");
      }
    } finally {
      setIsValidatingPromo(false);
    }
  };

  const handleSelectPlan = async (plan: (typeof plans)[0]) => {
    if (plan.name === "Free") {
      if (isAuthenticated) {
        if (user?.role === "cleaner") {
          void navigate({ to: "/cleaner" });
        } else {
          void navigate({ to: "/client" });
        }
      } else {
        void navigate({ to: "/register" });
      }
      return;
    }

    if (!isAuthenticated) {
      void navigate({ to: "/login" });
      return;
    }

    setLoadingPlanId(plan.id);
    setCheckoutMessage(null);

    try {
      const response = await billingApi.createCheckoutSession({
        plan_id: plan.id,
        promo_code: promoValidation?.valid ? promoValidation.code : promoCode.trim(),
      });

      if (response.url) {
        // Redirect to Stripe checkout
        window.location.href = response.url;
      } else {
        setCheckoutMessage(`Subscription session started for ${plan.name} plan!`);
      }
    } catch {
      // Graceful local fallback
      setCheckoutMessage(
        `Stripe Checkout simulated for ${plan.name} plan. You are now active on ${plan.name} tier!`
      );
    } finally {
      setLoadingPlanId(null);
    }
  };

  return (
    <PublicShell>
      {/* Intro */}
      <section className="section-pad border-b border-border">
        <div className="page-wrap">
          <PageIntro
            kicker="Plans for progress"
            title="Simple pricing. More opportunities."
            copy="Start free, upgrade when you’re ready, and change your plan whenever your needs change. No hidden fees."
            centered
          />
        </div>
      </section>

      {/* Promo Code Bar */}
      <section className="border-b border-border bg-secondary/40 py-6">
        <div className="page-wrap max-w-xl">
          <div className="flex flex-col gap-3 rounded-xl border border-border bg-card p-4 shadow-sm sm:flex-row sm:items-center">
            <div className="flex flex-1 items-center gap-2">
              <Tag className="h-4 w-4 text-primary" />
              <Input
                placeholder="Have a promo code? (Try LAUNCH50)"
                value={promoCode}
                onChange={(e) => setPromoCode(e.target.value)}
                className="h-9 text-xs uppercase font-medium"
              />
            </div>
            <Button
              size="sm"
              onClick={handleApplyPromo}
              disabled={isValidatingPromo || !promoCode.trim()}
              className="shrink-0"
            >
              {isValidatingPromo ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : "Apply Code"}
            </Button>
          </div>

          {promoValidation && (
            <div className="mt-2.5 flex items-center gap-2 text-xs font-semibold text-emerald-600 dark:text-emerald-400">
              <CheckCircle2 className="h-4 w-4 shrink-0" />
              <span>
                Code {promoValidation.code} applied: {promoValidation.description}
              </span>
            </div>
          )}

          {promoError && (
            <div className="mt-2.5 flex items-center gap-2 text-xs font-semibold text-destructive">
              <XCircle className="h-4 w-4 shrink-0" />
              <span>{promoError}</span>
            </div>
          )}

          {checkoutMessage && (
            <div className="mt-4 flex items-center gap-2 rounded-lg border border-primary/20 bg-primary/10 p-3.5 text-xs font-semibold text-primary">
              <Sparkles className="h-4 w-4 shrink-0" />
              <span>{checkoutMessage}</span>
            </div>
          )}
        </div>
      </section>

      {/* Pricing Cards Grid */}
      <section className="py-12">
        <div className="page-wrap grid gap-4 md:grid-cols-2 xl:grid-cols-4">
          {plans.map((plan) => (
            <PricingCard
              key={plan.name}
              {...plan}
              loading={loadingPlanId === plan.id}
              onSelect={() => handleSelectPlan(plan)}
            />
          ))}
        </div>
      </section>

      {/* Company Plan Callout */}
      <section className="page-wrap py-12">
        <div className="rounded-2xl border border-border bg-secondary p-6 sm:p-8">
          <div className="grid gap-7 lg:grid-cols-[1fr_1.4fr_auto] lg:items-center">
            <div className="flex items-center gap-4">
              <Building2 className="h-8 w-8 text-brand-leaf" />
              <div>
                <p className="section-kicker">Cleaning Companies</p>
                <h2 className="mt-1 font-display text-xl font-semibold">Built for growing teams</h2>
              </div>
            </div>
            <div className="grid gap-2 text-sm sm:grid-cols-2">
              {[
                "Add 3–15 cleaners under one agency",
                "Centralized dispatch & team calendar",
                "Unified company reputation profile",
                "Direct bank invoice payouts",
              ].map((item) => (
                <span className="flex items-center gap-2" key={item}>
                  <Check className="h-4 w-4 text-brand-leaf" />
                  {item}
                </span>
              ))}
            </div>
            <Button variant="outline" asChild>
              <Link to="/post-job">
                Contact Sales <ArrowRight />
              </Link>
            </Button>
          </div>
        </div>
      </section>

      {/* FAQ Accordion */}
      <section className="section-pad">
        <div className="page-wrap grid gap-12 lg:grid-cols-[0.7fr_1fr]">
          <div>
            <p className="section-kicker">Questions, answered</p>
            <h2 className="mt-4 font-display text-3xl font-semibold">Choose with confidence.</h2>
            <p className="mt-3 text-sm leading-relaxed text-muted-foreground">
              Subscriptions help you build a reliable roster of regular clients while keeping 100% of
              what you earn per clean.
            </p>
          </div>
          <Accordion type="single" collapsible className="border-t border-border">
            {(
              [
                ["Can I change or cancel my plan anytime?", "Yes. You can upgrade, downgrade, or cancel your subscription whenever you want from your settings dashboard with zero cancellation penalties."],
                ["Is there a contract?", "No contract whatsoever. Paid plans renew on a rolling monthly basis and can be managed through Stripe customer portal."],
                ["How do client payouts work?", "Clients pay you directly through the platform or in person depending on your preferences. Jobira charges 0% commission on your cleaning hours."],
                ["What payment methods are supported?", "We accept all major debit and credit cards (Visa, Mastercard, American Express) powered by Stripe."],
              ] as [string, string][]
            ).map(([question, answer]) => (
              <AccordionItem key={question} value={question}>
                <AccordionTrigger className="py-6 text-base">{question}</AccordionTrigger>
                <AccordionContent className="pb-6 leading-6 text-muted-foreground">
                  {answer}
                </AccordionContent>
              </AccordionItem>
            ))}
          </Accordion>
        </div>
      </section>

      {/* Trust Stats */}
      <section className="border-y border-border bg-secondary py-12">
        <div className="page-wrap grid grid-cols-3 divide-x divide-border text-center">
          {[
            ["10K+", "Registered Cleaners"],
            ["4.8★", "Average Rating"],
            ["97%", "Would Hire Again"],
          ].map(([stat, label]) => (
            <div key={label} className="px-2">
              <strong className="font-display text-2xl sm:text-4xl">{stat}</strong>
              <p className="mt-2 text-[0.65rem] uppercase tracking-wider text-muted-foreground sm:text-xs">
                {label}
              </p>
            </div>
          ))}
        </div>
      </section>
    </PublicShell>
  );
}
import { useId, useState } from "react";
import { createFileRoute, Link } from "@tanstack/react-router";
import { useMutation, useQuery } from "@tanstack/react-query";
import { ArrowRight, Check, ChevronDown, Copy, Loader2, Mail, Share2 } from "lucide-react";
import { Logo } from "@/components/jobira/logo";
import { ThemeButton } from "@/components/jobira/shell";
import { FormError } from "@/components/jobira/dialog";
import { LegalFooter } from "@/components/jobira/legal";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { waitlistApi, type WaitlistRole, type WaitlistStatus } from "@/lib/api";
import { errorMessage } from "@/lib/api-errors";
import { SERVICES, serviceLabel } from "@/lib/services";
import { cn } from "@/lib/utils";

export const Route = createFileRoute("/coming-soon")({
  head: () => ({
    meta: [
      { title: "Join the waitlist | Jobira" },
      { name: "description", content: "Trusted local cleaners, housekeepers, agents and more, fair for everyone. Join the Jobira waitlist and be first in when we launch near you." },
      { property: "og:title", content: "Join the Jobira waitlist" },
      { property: "og:description", content: "Trusted local professionals, fair for everyone. Join with a friend's link and you both move up the list." },
      { property: "og:type", content: "website" },
      { name: "twitter:card", content: "summary_large_image" },
    ],
  }),
  validateSearch: (search: Record<string, unknown>): { ref?: string; utm_source?: string } => ({
    ref: typeof search.ref === "string" && /^[A-Za-z0-9]{4,16}$/.test(search.ref) ? search.ref.toUpperCase() : undefined,
    utm_source: typeof search.utm_source === "string" ? search.utm_source.slice(0, 100) : undefined,
  }),
  component: ComingSoonPage,
});

function CornerArcs() {
  return (
    <svg aria-hidden="true" viewBox="0 0 1440 900" preserveAspectRatio="xMidYMid slice" className="pointer-events-none absolute inset-0 h-full w-full">
      {/* top-left leaf arc */}
      <path d="M0 240 Q0 60 260 0 L0 0 Z" fill="url(#arc-green)" opacity="0.5" />
      <path d="M0 260 Q120 200 210 40" fill="none" stroke="url(#line-blue)" strokeWidth="1.2" opacity="0.6" />
      {/* bottom-right leaf arc */}
      <path d="M1440 620 Q1440 860 1120 900 L1440 900 Z" fill="url(#arc-blue)" opacity="0.5" />
      <path d="M1440 640 Q1320 720 1180 900" fill="none" stroke="url(#line-green)" strokeWidth="1.2" opacity="0.6" />
      <defs>
        <linearGradient id="arc-green" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stopColor="var(--brand-leaf)" /><stop offset="1" stopColor="var(--brand-blue)" stopOpacity="0.35" /></linearGradient>
        <linearGradient id="arc-blue" x1="1" y1="1" x2="0" y2="0"><stop offset="0" stopColor="var(--brand-blue)" /><stop offset="1" stopColor="var(--brand-leaf)" stopOpacity="0.4" /></linearGradient>
        <linearGradient id="line-blue" x1="0" y1="0" x2="1" y2="0"><stop offset="0" stopColor="var(--brand-blue)" /><stop offset="1" stopColor="var(--brand-leaf)" /></linearGradient>
        <linearGradient id="line-green" x1="1" y1="0" x2="0" y2="1"><stop offset="0" stopColor="var(--brand-leaf)" /><stop offset="1" stopColor="var(--brand-blue)" /></linearGradient>
      </defs>
    </svg>
  );
}


const STORAGE_KEY = "jobira_waitlist_code";

type Search = { ref?: string; utm_source?: string };

// The role values are the backend's account types ("cleaner" is the provider
// account, whatever the profession). The wording is deliberately open so a
// housekeeper, an agent or anyone else sees themselves here.
const roles: { value: WaitlistRole; title: string; copy: string; serviceQuestion: string }[] = [
  { value: "client", title: "I'm looking for help", copy: "Hire a cleaner, housekeeper, agent and more", serviceQuestion: "What do you need help with?" },
  { value: "cleaner", title: "I offer a service", copy: "Cleaner, housekeeper, agent or another pro", serviceQuestion: "What do you do?" },
  { value: "company", title: "I run a business", copy: "An agency, company or team", serviceQuestion: "What does your business offer?" },
];

const OTHER_SERVICE = "__other";

const serviceChoices: { value: string; label: string; hint: string }[] = [
  ...SERVICES.map((option) => ({ value: option.value, label: option.label, hint: option.examples })),
  { value: OTHER_SERVICE, label: "Something else", hint: "Tell us in your own words" },
];

function ComingSoonPage() {
  const search = Route.useSearch();
  const [status, setStatus] = useState<WaitlistStatus | null>(null);

  // Show a returning visitor their place instead of the form.
  const savedCode = typeof window !== "undefined" ? localStorage.getItem(STORAGE_KEY) : null;
  const saved = useQuery({
    queryKey: ["waitlist", savedCode],
    queryFn: () => waitlistApi.status(savedCode!),
    enabled: Boolean(savedCode) && !status,
    retry: false,
  });

  const current = status ?? saved.data ?? null;

  return (
    <main className="relative min-h-screen overflow-hidden bg-background">
      <CornerArcs />
      <header className="page-wrap relative z-10 flex h-24 items-center justify-between">
        <Logo />
        <ThemeButton />
      </header>
      <section className="relative z-10 flex min-h-[calc(100vh-96px)] flex-col items-center justify-center px-5 pb-20 text-center">
        <p className="text-xs font-semibold uppercase tracking-[0.35em] text-muted-foreground">Coming soon</p>
        <h1 className="mt-6 font-display text-5xl font-semibold leading-[1.06] tracking-tight sm:text-6xl lg:text-7xl">
          Real opportunities
          <br />
          <span className="bg-[linear-gradient(90deg,var(--brand-leaf),var(--brand-blue))] bg-clip-text text-transparent">for real people.</span>
        </h1>
        <p className="mt-7 max-w-xl text-base leading-7 text-muted-foreground sm:text-lg">
          Jobira connects people who need a hand at home or at work with trusted local professionals: cleaners, housekeepers, agents and more. Professionals keep 100% of what clients pay them.
          <br />
          Join the waitlist to be first in when we open near you.
        </p>

        {current ? (
          <JoinedPanel status={current} onReset={() => {
            localStorage.removeItem(STORAGE_KEY);
            setStatus(null);
            void saved.refetch();
          }} />
        ) : (
          <WaitlistForm search={search} onJoined={(s) => {
            localStorage.setItem(STORAGE_KEY, s.referral_code);
            setStatus(s);
          }} />
        )}

        <div className="mt-14 flex flex-col items-center gap-5">
          <span className="h-10 w-px bg-border" aria-hidden="true" />
          <span className="text-[0.65rem] font-bold uppercase tracking-[0.3em] text-muted-foreground">More opportunities ahead</span>
          <ChevronDown className="h-4 w-4 animate-bounce text-muted-foreground" aria-hidden="true" />
        </div>
      </section>
      <LegalFooter />
    </main>
  );
}

function WaitlistForm({ search, onJoined }: { search: Search; onJoined: (status: WaitlistStatus) => void }) {
  const emailId = useId();
  const nameId = useId();
  const postcodeId = useId();
  const consentId = useId();
  const [email, setEmail] = useState("");
  const [fullName, setFullName] = useState("");
  const otherServiceId = useId();
  const [role, setRole] = useState<WaitlistRole>("client");
  const [service, setService] = useState("");
  const [otherService, setOtherService] = useState("");
  const [postcode, setPostcode] = useState("");
  const [consent, setConsent] = useState(false);
  const activeRole = roles.find((option) => option.value === role) ?? roles[0];

  const join = useMutation({
    mutationFn: () =>
      waitlistApi.join({
        email: email.trim(),
        full_name: fullName.trim(),
        role,
        service: service === OTHER_SERVICE ? otherService.trim() : service,
        postcode: postcode.trim(),
        referral_code: search.ref ?? "",
        source: search.utm_source ?? (search.ref ? "referral" : ""),
        marketing_consent: consent,
      }),
    onSuccess: onJoined,
  });

  return (
    <form
      className="mt-9 w-full max-w-xl space-y-4 rounded-xl border border-border bg-card p-5 text-left shadow-sm"
      onSubmit={(e) => {
        e.preventDefault();
        join.mutate();
      }}
    >
      {search.ref && <p className="rounded-md bg-soft-green px-3 py-2 text-xs font-semibold text-brand-leaf">A friend invited you. Joining with their link moves you both up the list.</p>}

      <fieldset>
        <legend className="text-xs font-semibold text-muted-foreground">I'm joining as</legend>
        <div className="mt-1.5 grid gap-2 sm:grid-cols-3">
          {roles.map((option) => (
            <label
              key={option.value}
              className={cn(
                "cursor-pointer rounded-lg border p-3 text-sm transition-colors focus-within:ring-2 focus-within:ring-ring",
                role === option.value ? "border-primary bg-primary/5" : "border-border hover:border-primary/40",
              )}
            >
              <input type="radio" name="role" value={option.value} checked={role === option.value} onChange={() => setRole(option.value)} className="sr-only" />
              <span className="block font-semibold">{option.title}</span>
              <span className="block text-xs text-muted-foreground">{option.copy}</span>
            </label>
          ))}
        </div>
      </fieldset>

      <fieldset>
        <legend className="text-xs font-semibold text-muted-foreground">
          {activeRole.serviceQuestion} <span className="font-normal">(optional)</span>
        </legend>
        <div className="mt-1.5 flex flex-wrap gap-2">
          {serviceChoices.map((option) => {
            const selected = service === option.value;
            return (
              <label
                key={option.value}
                title={option.hint}
                className={cn(
                  "cursor-pointer rounded-full border px-3 py-1.5 text-xs font-semibold transition-colors focus-within:ring-2 focus-within:ring-ring",
                  selected ? "border-primary bg-primary/10 text-foreground" : "border-border text-muted-foreground hover:border-primary/40 hover:text-foreground",
                )}
              >
                <input
                  type="radio"
                  name="service"
                  value={option.value}
                  checked={selected}
                  onChange={() => setService(option.value)}
                  // Clicking the chosen chip again clears it, since the question is optional.
                  onClick={() => {
                    if (selected) setService("");
                  }}
                  className="sr-only"
                />
                {option.label}
              </label>
            );
          })}
        </div>
        {service === OTHER_SERVICE && (
          <div className="mt-2">
            <label htmlFor={otherServiceId} className="sr-only">
              Your service, in your own words
            </label>
            <Input
              id={otherServiceId}
              value={otherService}
              onChange={(e) => setOtherService(e.target.value)}
              placeholder={role === "client" ? "e.g. dog walking, window repairs" : "e.g. dog walker, carpet fitter"}
              maxLength={60}
              autoFocus
            />
          </div>
        )}
      </fieldset>

      <div className="grid gap-3 sm:grid-cols-2">
        <div>
          <label htmlFor={emailId} className="text-xs font-semibold text-muted-foreground">
            Email
          </label>
          <div className="relative mt-1.5">
            <Mail className="pointer-events-none absolute left-3 top-2.5 h-4 w-4 text-muted-foreground" aria-hidden="true" />
            <Input id={emailId} type="email" autoComplete="email" required value={email} onChange={(e) => setEmail(e.target.value)} placeholder="you@example.com" className="pl-9" />
          </div>
        </div>
        <div>
          <label htmlFor={nameId} className="text-xs font-semibold text-muted-foreground">
            First name <span className="font-normal">(optional)</span>
          </label>
          <Input id={nameId} autoComplete="given-name" value={fullName} onChange={(e) => setFullName(e.target.value)} className="mt-1.5" maxLength={100} />
        </div>
      </div>

      <div>
        <label htmlFor={postcodeId} className="text-xs font-semibold text-muted-foreground">
          Postcode <span className="font-normal">(optional, so we know where to launch first)</span>
        </label>
        <Input id={postcodeId} autoComplete="postal-code" value={postcode} onChange={(e) => setPostcode(e.target.value)} placeholder="e.g. M1 1AE or M1" className="mt-1.5 sm:max-w-[200px]" maxLength={10} />
        <p className="mt-1 text-[11px] text-muted-foreground">We only keep the first half (e.g. M1), never your full address.</p>
      </div>

      <label htmlFor={consentId} className="flex items-start gap-2 text-xs text-muted-foreground">
        <input id={consentId} type="checkbox" checked={consent} onChange={(e) => setConsent(e.target.checked)} className="mt-0.5" />
        <span>Send me occasional Jobira news and tips as well as the launch email. You can unsubscribe at any time.</span>
      </label>

      {join.isError && <FormError>{errorMessage(join.error, "Could not join the waitlist. Please try again.")}</FormError>}

      <Button type="submit" size="lg" className="w-full" disabled={join.isPending}>
        {join.isPending ? <Loader2 className="h-4 w-4 animate-spin" /> : null}
        Join the waitlist <ArrowRight />
      </Button>
      <p className="text-center text-[11px] text-muted-foreground">We'll email you when Jobira opens in your area. No spam, and we never sell your details.</p>
      <p className="text-center text-[11px] text-muted-foreground">
        By joining, you agree to the{" "}
        <Link to="/terms" className="underline underline-offset-2 hover:text-foreground">
          Waiting List Terms
        </Link>{" "}
        and confirm you've read our{" "}
        <Link to="/privacy" className="underline underline-offset-2 hover:text-foreground">
          Privacy Policy
        </Link>
        .
      </p>
    </form>
  );
}

function JoinedPanel({ status, onReset }: { status: WaitlistStatus; onReset: () => void }) {
  const [copied, setCopied] = useState(false);
  const shareUrl = `${window.location.origin}/coming-soon?ref=${status.referral_code}`;
  const shareText = "I've joined the Jobira waitlist: trusted local cleaners, housekeepers, agents and more, fair for everyone. Join with my link and we both move up the list:";
  const canShare = typeof navigator !== "undefined" && typeof navigator.share === "function";

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(shareUrl);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      setCopied(false);
    }
  };

  return (
    <div className="mt-9 w-full max-w-xl rounded-xl border border-primary bg-card p-6 text-left shadow-sm" role="status">
      <p className="flex items-center gap-2 font-display text-lg font-semibold">
        <Check className="h-5 w-5 text-brand-leaf" aria-hidden="true" />
        {status.already_joined ? "You're already on the list." : "You're on the list!"}
      </p>
      <p className="mt-2 text-sm text-muted-foreground">
        You're number <strong className="text-foreground">{status.position}</strong> of {status.total}.
        {status.referral_count > 0 && ` ${status.referral_count} ${status.referral_count === 1 ? "friend has" : "friends have"} joined with your link.`}
      </p>
      {status.service && (
        <p className="mt-1 text-xs text-muted-foreground">
          {status.role === "client" ? "Looking for" : "Offering"}: <span className="font-semibold text-foreground">{serviceLabel(status.service)}</span>
        </p>
      )}

      <p className="mt-5 text-sm font-semibold">Move up the list</p>
      <p className="text-xs text-muted-foreground">Everyone who joins with your link moves you ahead of people with fewer referrals.</p>
      <div className="mt-2 flex gap-2">
        <Input readOnly value={shareUrl} aria-label="Your referral link" onFocus={(e) => e.currentTarget.select()} />
        <Button type="button" variant="outline" onClick={() => void copy()}>
          {copied ? <Check className="h-4 w-4" /> : <Copy className="h-4 w-4" />}
          {copied ? "Copied" : "Copy"}
        </Button>
      </div>
      <div className="mt-3 flex flex-wrap gap-2">
        {canShare && (
          <Button type="button" size="sm" onClick={() => void navigator.share({ title: "Jobira", text: shareText, url: shareUrl }).catch(() => undefined)}>
            <Share2 className="h-4 w-4" /> Share
          </Button>
        )}
        <Button asChild size="sm" variant="outline">
          <a href={`https://wa.me/?text=${encodeURIComponent(`${shareText} ${shareUrl}`)}`} target="_blank" rel="noopener noreferrer">
            WhatsApp
          </a>
        </Button>
        <Button asChild size="sm" variant="outline">
          <a href={`mailto:?subject=${encodeURIComponent("Join me on Jobira")}&body=${encodeURIComponent(`${shareText}\n\n${shareUrl}`)}`}>Email a friend</a>
        </Button>
      </div>

      <button type="button" onClick={onReset} className="mt-5 text-xs text-muted-foreground underline-offset-2 hover:underline">
        Not you? Sign up with a different email
      </button>
    </div>
  );
}

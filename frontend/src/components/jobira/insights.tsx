import { useId, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import type { LucideIcon } from "lucide-react";
import { ArrowRight, ChevronRight } from "lucide-react";
import heroImage from "@/assets/jobira-hero.jpg";
import { cn } from "@/lib/utils";

// Building blocks for the portal dashboards and analytics pages, so they all
// share one look: a photo banner, icon stat tiles, titled cards and date tiles.

export type Tone = "green" | "blue" | "violet" | "orange" | "rose";

const toneClasses: Record<Tone, string> = {
  green: "bg-soft-green text-brand-leaf",
  blue: "bg-accent/10 text-accent",
  violet: "bg-violet/10 text-violet",
  orange: "bg-warning/15 text-warning",
  rose: "bg-destructive/10 text-destructive",
};

// The welcome banner at the top of a portal page: text on the left, the
// Jobira interior photo fading in on the right, and an optional short line
// in a frosted card.
export function PortalHero({
  kicker,
  title,
  copy,
  actions,
  aside,
  quote,
  image = heroImage,
}: {
  kicker?: string;
  title: ReactNode;
  copy?: ReactNode;
  actions?: ReactNode;
  aside?: ReactNode;
  quote?: string;
  image?: string;
}) {
  return (
    <section className="relative mb-5 overflow-hidden rounded-xl border border-border bg-card">
      <img src={image} alt="" aria-hidden="true" className="absolute inset-y-0 right-0 hidden h-full w-[62%] object-cover object-[64%_center] dark:brightness-[.45] md:block" />
      <div className="absolute inset-0 hidden bg-[linear-gradient(90deg,var(--card)_38%,color-mix(in_oklab,var(--card)_70%,transparent)_55%,transparent_80%)] md:block" />
      <div className="relative grid gap-6 p-6 sm:p-8 md:grid-cols-[minmax(0,1fr)_auto] md:items-center">
        <div className="max-w-xl">
          {kicker && <p className="section-kicker">{kicker}</p>}
          <h1 className="mt-2 font-display text-3xl font-semibold leading-tight sm:text-4xl">{title}</h1>
          {copy && <div className="mt-2 text-sm leading-6 text-muted-foreground sm:text-base">{copy}</div>}
          {actions && <div className="mt-5 flex flex-wrap items-center gap-2">{actions}</div>}
        </div>
        {(quote || aside) && (
          <div className="hidden md:block">
            {aside ?? (
              <p className="max-w-[12rem] rounded-lg border border-white/40 bg-card/70 p-4 font-display text-lg leading-snug backdrop-blur-md">
                {quote}
                <span className="mt-3 block h-px w-10 bg-foreground/40" aria-hidden="true" />
              </p>
            )}
          </div>
        )}
      </div>
    </section>
  );
}

export function StatTile({
  icon: Icon,
  value,
  label,
  note,
  tone = "green",
  to,
}: {
  icon: LucideIcon;
  value: ReactNode;
  label: string;
  note?: ReactNode;
  tone?: Tone;
  to?: string;
}) {
  const body = (
    <>
      <span className={cn("flex h-12 w-12 shrink-0 items-center justify-center rounded-full", toneClasses[tone])}>
        <Icon className="h-5 w-5" aria-hidden="true" />
      </span>
      <span className="min-w-0 flex-1">
        <span className="block font-display text-2xl font-semibold leading-none">{value}</span>
        <span className="mt-1.5 block text-sm">{label}</span>
        {note && <span className="mt-0.5 block text-xs text-muted-foreground">{note}</span>}
      </span>
      {to && <ChevronRight className="h-4 w-4 shrink-0 text-muted-foreground transition-transform group-hover:translate-x-0.5" aria-hidden="true" />}
    </>
  );
  const className = "dashboard-card group flex items-center gap-4 p-4";
  return to ? (
    <Link to={to} className={cn(className, "transition-colors hover:border-primary/50")}>
      {body}
    </Link>
  ) : (
    <div className={className}>{body}</div>
  );
}

export function StatGrid({ children, columns = 4 }: { children: ReactNode; columns?: 3 | 4 | 5 }) {
  return (
    <section className={cn("mb-5 grid gap-3 sm:grid-cols-2", columns === 3 && "xl:grid-cols-3", columns === 4 && "xl:grid-cols-4", columns === 5 && "xl:grid-cols-5")}>
      {children}
    </section>
  );
}

// A titled card. `action` usually holds a "View all" link.
export function InsightCard({ title, description, action, children, className }: { title: string; description?: string; action?: ReactNode; children: ReactNode; className?: string }) {
  const headingId = useId();
  return (
    <section className={cn("dashboard-card min-w-0 p-5", className)} aria-labelledby={headingId}>
      <div className="mb-4 flex flex-wrap items-start justify-between gap-2">
        <div>
          <h2 id={headingId} className="font-display text-lg font-semibold">{title}</h2>
          {description && <p className="text-xs text-muted-foreground">{description}</p>}
        </div>
        {action}
      </div>
      {children}
    </section>
  );
}

export function ViewAll({ to, children = "View all" }: { to: string; children?: ReactNode }) {
  return (
    <Link to={to} className="inline-flex items-center gap-1 text-xs font-semibold text-brand-blue underline-offset-2 hover:underline">
      {children} <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />
    </Link>
  );
}

// "MON / 8 / JUL" tile for a booking date.
export function DateTile({ date, tone = "green" }: { date: Date; tone?: "green" | "rose" }) {
  return (
    <span className={cn("flex h-14 w-12 shrink-0 flex-col items-center justify-center rounded-lg text-center leading-none", tone === "green" ? "bg-soft-green text-secondary-foreground" : "bg-destructive/10 text-destructive")}>
      <span className="text-[10px] font-bold uppercase">{date.toLocaleDateString("en-GB", { weekday: "short" })}</span>
      <span className="my-0.5 font-display text-lg font-semibold">{date.getDate()}</span>
      <span className="text-[10px] font-bold uppercase">{date.toLocaleDateString("en-GB", { month: "short" })}</span>
    </span>
  );
}

// A soft call-to-action band with the leaf mark, used at the foot of pages.
export function LeafBanner({ title, copy, action }: { title: string; copy?: string; action?: ReactNode }) {
  return (
    <section className="relative mt-5 overflow-hidden rounded-xl border border-border bg-secondary/60 p-5 sm:p-6">
      <svg aria-hidden="true" viewBox="0 0 120 120" className="absolute -left-4 -top-6 hidden h-28 w-28 opacity-30 sm:block">
        <path d="M60 10 C95 30 100 75 60 110 C25 80 25 35 60 10 Z" fill="var(--brand-leaf)" />
        <path d="M78 40 C108 52 110 88 78 112 C60 92 60 60 78 40 Z" fill="var(--brand-blue)" opacity="0.7" />
      </svg>
      <div className="relative flex flex-col justify-between gap-4 sm:flex-row sm:items-center sm:pl-16">
        <div>
          <p className="font-display text-lg font-semibold">{title}</p>
          {copy && <p className="text-sm text-muted-foreground">{copy}</p>}
        </div>
        {action}
      </div>
    </section>
  );
}


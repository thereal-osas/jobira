import { ArrowRight, Check, MapPin, Star } from "lucide-react";
import { Link } from "@tanstack/react-router";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

export function PageIntro({ kicker, title, copy, centered = false }: { kicker: string; title: string; copy: string; centered?: boolean }) {
  return <div className={cn("max-w-3xl", centered && "mx-auto text-center")}><p className="section-kicker">{kicker}</p><h1 className="mt-5 font-display text-4xl font-medium leading-[1.08] sm:text-5xl lg:text-6xl">{title}</h1><p className={cn("mt-5 max-w-2xl text-base leading-7 text-muted-foreground sm:text-lg", centered && "mx-auto")}>{copy}</p></div>;
}

export function SearchBar({ placeholder, buttonText = "Search", value, onChange, onSubmit }: { placeholder: string; buttonText?: string; value?: string; onChange?: (val: string) => void; onSubmit?: () => void }) {
  return <form className="mt-8 flex max-w-2xl flex-col gap-2 sm:flex-row" onSubmit={(event) => { event.preventDefault(); onSubmit?.(); }}><label className="sr-only" htmlFor="site-search">Search</label><input id="site-search" value={value} onChange={(e) => onChange?.(e.target.value)} className="h-12 min-w-0 flex-1 rounded-md border border-input bg-card px-4 text-sm outline-none ring-ring focus:ring-2" placeholder={placeholder} /><Button size="lg" type="submit">{buttonText}<ArrowRight /></Button></form>;
}

export function JobCard({ title, company, location, pay, selected, onClick }: { title: string; company: string; location: string; pay: string; selected?: boolean; onClick?: () => void }) {
  return <button onClick={onClick} className={cn("w-full rounded-xl border bg-card p-5 text-left shadow-sm transition-colors hover:border-primary", selected ? "border-primary ring-1 ring-primary/30" : "border-border")}><div className="flex items-start justify-between gap-4"><div><h3 className="font-display text-base font-semibold">{title}</h3><p className="mt-1 text-sm text-muted-foreground">{company}</p></div><span className="rounded-sm bg-accent/10 px-2 py-1 text-[0.67rem] font-bold uppercase tracking-wider text-accent">New</span></div><div className="mt-5 flex flex-wrap gap-4 text-xs text-muted-foreground"><span className="flex items-center gap-1.5"><MapPin className="h-3.5 w-3.5 text-accent" aria-hidden="true" />{location}</span><strong className="text-foreground">{pay}</strong></div></button>;
}

export function ProfessionalCard({ initials, name, role, location, rating, skills, hourlyRate, isVerified, onClick }: { initials: string; name: string; role: string; location: string; rating: string; skills: string[]; hourlyRate?: string; isVerified?: boolean; onClick?: () => void }) {
  return (
    <article className="flex flex-col justify-between rounded-xl border border-border bg-card p-5 shadow-sm transition-all hover:border-primary/60 hover:shadow-md">
      <div>
        <div className="flex items-start justify-between gap-3">
          <div className="flex gap-3.5">
            <div className="flex h-12 w-12 shrink-0 items-center justify-center rounded-full bg-soft-green font-display font-semibold text-secondary-foreground">
              {initials}
            </div>
            <div>
              <div className="flex items-center gap-1.5">
                <h2 className="font-display font-semibold text-foreground">{name}</h2>
                {isVerified && (
                  <span title="Verified Professional" className="inline-flex items-center text-brand-leaf">
                    <Check className="h-3.5 w-3.5 stroke-[3]" />
                  </span>
                )}
              </div>
              <p className="text-xs text-muted-foreground">{role}</p>
              <div className="mt-1.5 flex items-center gap-2 text-xs text-muted-foreground">
                <span className="flex items-center gap-1"><MapPin className="h-3 w-3 text-muted-foreground" />{location}</span>
                <span>•</span>
                <span className="flex items-center gap-1 font-semibold text-foreground"><Star className="h-3.5 w-3.5 fill-current text-brand-leaf" />{rating}</span>
              </div>
            </div>
          </div>
          {hourlyRate && (
            <span className="rounded-md bg-secondary px-2 py-1 text-xs font-bold text-foreground">
              {hourlyRate}
            </span>
          )}
        </div>
        <div className="mt-4 flex flex-wrap gap-1.5">
          {skills.map((skill) => (
            <span key={skill} className="rounded-md border border-border/80 bg-muted/30 px-2 py-0.5 text-xs text-muted-foreground">
              {skill}
            </span>
          ))}
        </div>
      </div>
      <Button variant="outline" className="mt-5 w-full" onClick={onClick}>
        View profile
      </Button>
    </article>
  );
}

export function PricingCard({
  name,
  price,
  description,
  features,
  popular,
  badge,
  onSelect,
  loading,
  buttonLabel,
  period = "month",
  note,
  disabled,
}: {
  name: string;
  price: string;
  description: string;
  features: string[];
  popular?: boolean | undefined;
  // Short label in the corner, e.g. "Your plan". Highlights the card like `popular`.
  badge?: string;
  onSelect?: () => void;
  loading?: boolean;
  buttonLabel?: string;
  period?: string;
  note?: string;
  disabled?: boolean;
}) {
  return (
    <article
      className={cn(
        "relative flex min-h-[460px] flex-col rounded-xl border bg-card p-6 shadow-sm transition-all hover:shadow-md",
        popular || badge ? "border-primary ring-1 ring-primary/30" : "border-border"
      )}
    >
      {(popular || badge) && (
        <span className="absolute right-0 top-0 rounded-bl-lg rounded-tr-xl bg-primary px-3 py-1.5 text-[0.65rem] font-extrabold uppercase tracking-wider text-primary-foreground">
          {badge ?? "Most Popular"}
        </span>
      )}
      <p className="section-kicker">{name}</p>
      <div className="mt-6 flex items-end gap-1">
        <span className="font-display text-4xl font-semibold">{price}</span>
        <span className="pb-1 text-sm text-muted-foreground">/{period}</span>
      </div>
      {note && <p className="mt-1 text-xs font-semibold text-brand-leaf">{note}</p>}
      <p className="mt-4 min-h-12 text-sm leading-6 text-muted-foreground">{description}</p>
      <div className="editorial-rule my-6" />
      <ul className="mb-6 space-y-3">
        {features.map((item) => (
          <li key={item} className="flex gap-2.5 text-sm">
            <Check className="mt-0.5 h-4 w-4 shrink-0 text-brand-leaf" />
            {item}
          </li>
        ))}
      </ul>
      <Button
        className="mt-auto"
        variant={popular ? "default" : "outline"}
        onClick={onSelect}
        disabled={loading || disabled}
      >
        {loading
          ? "Redirecting..."
          : buttonLabel || (name === "Free" ? "Start free" : `Choose ${name}`)}
      </Button>
    </article>
  );
}

export function EmptyCallout({ title, copy, to, action }: { title: string; copy: string; to: "/jobs" | "/post-job" | "/professionals"; action: string }) {
  return <section className="border-y border-border bg-secondary py-16"><div className="page-wrap flex flex-col justify-between gap-6 md:flex-row md:items-center"><div><h2 className="font-display text-2xl font-semibold">{title}</h2><p className="mt-2 text-sm text-muted-foreground">{copy}</p></div><Button asChild><Link to={to}>{action}<ArrowRight /></Link></Button></div></section>;
}
import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { Logo } from "@/components/jobira/logo";
import { ThemeButton } from "@/components/jobira/shell";
import { LEGAL } from "@/lib/legal";

// A detail that hasn't been confirmed yet. It stands out so it isn't missed.
export function Detail({ value, missing }: { value: string | null; missing: string }) {
  if (value) return <>{value}</>;

  return <mark className="rounded bg-amber-100 px-1 text-amber-900 dark:bg-amber-900/40 dark:text-amber-100">[to be confirmed: {missing}]</mark>;
}

export function ContactEmail() {
  return (
    <a href={`mailto:${LEGAL.contactEmail}`} className="font-semibold text-primary underline underline-offset-2">
      {LEGAL.contactEmail}
    </a>
  );
}

export function LegalPage({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="min-h-screen bg-background text-foreground">
      <header className="page-wrap flex h-24 items-center justify-between">
        <Logo />
        <ThemeButton />
      </header>
      <main className="page-wrap pb-16">
        <article
          className="mx-auto max-w-3xl text-sm leading-7 text-muted-foreground sm:text-base
            [&_a]:text-primary [&_a]:underline [&_a]:underline-offset-2
            [&_h2]:mt-10 [&_h2]:font-display [&_h2]:text-xl [&_h2]:font-semibold [&_h2]:text-foreground
            [&_h3]:mt-6 [&_h3]:font-semibold [&_h3]:text-foreground
            [&_li]:mt-2 [&_p]:mt-4 [&_strong]:text-foreground [&_ul]:mt-4 [&_ul]:list-disc [&_ul]:pl-6"
        >
          <h1 className="font-display text-3xl font-semibold tracking-tight text-foreground sm:text-4xl">{title}</h1>
          <p className="text-xs">
            Effective date: <Detail value={LEGAL.effectiveDate} missing="publication date" /> · Version {LEGAL.version}
          </p>
          {children}
        </article>
      </main>
      <LegalFooter />
    </div>
  );
}

export function LegalFooter() {
  return (
    <footer className="relative z-10 border-t border-border py-6 text-xs text-muted-foreground">
      <div className="page-wrap flex flex-col items-center gap-3 sm:flex-row sm:justify-between">
        <nav aria-label="Legal" className="flex flex-wrap justify-center gap-x-4 gap-y-1">
          <Link to="/terms" className="hover:text-foreground">
            Terms and Conditions
          </Link>
          <Link to="/privacy" className="hover:text-foreground">
            Privacy Policy
          </Link>
          <Link to="/cookies" className="hover:text-foreground">
            Cookie Policy
          </Link>
          <a href={`mailto:${LEGAL.contactEmail}`} className="hover:text-foreground">
            Contact us
          </a>
        </nav>
        <p>
          © 2026 Jobira. Contact: {LEGAL.contactEmail}
        </p>
      </div>
    </footer>
  );
}

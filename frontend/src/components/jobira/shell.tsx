import { Link, useRouterState } from "@tanstack/react-router";
import { ArrowRight, Menu, Moon, Sun, X } from "lucide-react";
import { useState, type ReactNode } from "react";
import { Button } from "@/components/ui/button";
import { Logo } from "./logo";
import { useTheme } from "@/lib/theme";
import { cn } from "@/lib/utils";
import { useAuth } from "@/lib/auth-context";

const nav = [
  { label: "Find Work", to: "/jobs" },
  { label: "Job Pulse", to: "/job-pulse" },
  { label: "Find Professionals", to: "/professionals" },
  { label: "For Business", to: "/dashboard" },
  { label: "How It Works", to: "/", hash: "how-it-works" },
  { label: "Pricing", to: "/pricing" },
] as const;

export function ThemeButton() {
  const { theme, followsTime, toggleTheme } = useTheme();
  const other = theme === "light" ? "dark" : "light";
  return (
    <Button
      variant="ghost"
      size="icon"
      onClick={toggleTheme}
      aria-label={`Switch to ${other} mode`}
      title={followsTime ? `Following the time of day. Switch to ${other} mode` : `Switch to ${other} mode until the next sunrise or evening change`}
    >
      {theme === "light" ? <Moon /> : <Sun />}
    </Button>
  );
}

export function Header() {
  const [open, setOpen] = useState(false);
  const path = useRouterState({ select: (state) => state.location.pathname });
  const { user, isAuthenticated, logout } = useAuth();

  const portalPath = user?.role === "admin" ? "/admin" : (user?.role === "cleaner" ? "/cleaner" : "/client");
  const portalLabel = user?.role === "admin" ? "Admin portal" : (user?.role === "cleaner" ? "Pro area" : "Client area");

  return (
    <header className="sticky top-0 z-50 border-b border-border bg-background/95 backdrop-blur-md">
      <div className="page-wrap flex h-[76px] items-center justify-between">
        <Logo />
        <nav className="hidden items-center gap-7 lg:flex" aria-label="Main navigation">
          {nav.map((item) => (
            <Link
              key={item.label}
              to={item.to}
              {...("hash" in item ? { hash: item.hash } : {})}
              className={cn("nav-link", path === item.to && item.to !== "/" && "text-foreground")}
            >
              {item.label}
            </Link>
          ))}
        </nav>
        <div className="hidden items-center gap-2 lg:flex">
          <ThemeButton />
          {isAuthenticated ? (
            <>
              <Button variant="ghost" asChild>
                <Link to={portalPath}>{portalLabel}</Link>
              </Button>
              <Button variant="outline" size="sm" onClick={logout}>
                Log Out
              </Button>
            </>
          ) : (
            <>
              <Button variant="ghost" asChild>
                <Link to="/login">Log In</Link>
              </Button>
              <Button asChild>
                <Link to="/register">
                  Sign Up <ArrowRight />
                </Link>
              </Button>
            </>
          )}
        </div>
        <div className="flex items-center gap-1 lg:hidden">
          <ThemeButton />
          <Button variant="ghost" size="icon" onClick={() => setOpen(!open)} aria-label="Toggle navigation">
            {open ? <X /> : <Menu />}
          </Button>
        </div>
      </div>
      {open && (
        <nav className="border-t border-border bg-background px-5 py-4 lg:hidden" aria-label="Mobile navigation">
          {nav.map((item) => (
            <Link
              key={item.label}
              to={item.to}
              {...("hash" in item ? { hash: item.hash } : {})}
              onClick={() => setOpen(false)}
              className="block border-b border-border py-3 text-sm font-semibold"
            >
              {item.label}
            </Link>
          ))}
          {isAuthenticated ? (
            <div className="mt-4 flex flex-col gap-2">
              <Button asChild onClick={() => setOpen(false)}>
                <Link to={portalPath}>{portalLabel}</Link>
              </Button>
              <Button
                variant="outline"
                onClick={() => {
                  logout();
                  setOpen(false);
                }}
              >
                Log Out
              </Button>
            </div>
          ) : (
            <div className="mt-4 flex flex-col gap-2">
              <Button variant="outline" asChild onClick={() => setOpen(false)}>
                <Link to="/login">Log In</Link>
              </Button>
              <Button asChild onClick={() => setOpen(false)}>
                <Link to="/register">Create account</Link>
              </Button>
            </div>
          )}
        </nav>
      )}
    </header>
  );
}

export function Footer() {
  return (
    <footer className="border-t border-border bg-background py-10">
      <div className="page-wrap flex flex-col gap-7 md:flex-row md:items-end md:justify-between">
        <div><Logo /><p className="mt-4 max-w-sm text-sm text-muted-foreground">A fairer way for people, professionals and businesses to create lasting opportunities.</p></div>
        <div className="flex flex-wrap gap-x-6 gap-y-2 text-sm text-muted-foreground">
          <Link to="/jobs">Find work</Link><Link to="/job-pulse">Job Pulse</Link><Link to="/professionals">Professionals</Link><Link to="/reputation">Reputation</Link><Link to="/pricing">Pricing</Link><Link to="/client">Client area</Link><Link to="/coming-soon">Join the waitlist</Link>
        </div>
        <div className="text-xs text-muted-foreground">
          <p className="flex flex-wrap gap-x-4 gap-y-1"><Link to="/terms">Terms and Conditions</Link><Link to="/privacy">Privacy Policy</Link><Link to="/cookies">Cookie Policy</Link><a href="mailto:hello@jobira.uk">Contact us</a></p>
          <p className="mt-2">© 2026 Jobira. Contact: hello@jobira.uk</p>
        </div>
      </div>
    </footer>
  );
}

// Set VITE_WAITLIST_MODE=true before launch to point visitors at the waitlist.
const waitlistMode = import.meta.env.VITE_WAITLIST_MODE === "true";

function WaitlistBanner() {
  return (
    <div className="bg-primary px-4 py-2 text-center text-xs font-semibold text-primary-foreground">
      Jobira is launching area by area.{" "}
      <Link to="/coming-soon" className="underline underline-offset-2">
        Join the waitlist
      </Link>{" "}
      to be first in near you.
    </div>
  );
}

export function PublicShell({ children }: { children: ReactNode }) {
  return <div className="min-h-screen bg-background text-foreground">{waitlistMode && <WaitlistBanner />}<Header /><main>{children}</main><Footer /></div>;
}

// A page heading inside the public shell, used by the standalone post-job flow.
export function DashboardShell({ children, title, description }: { children: ReactNode; title: string; description: string }) {
  return (
    <PublicShell>
      <div className="page-wrap py-10">
        <h1 className="font-display text-2xl font-semibold sm:text-3xl">{title}</h1>
        <p className="mt-1 text-sm text-muted-foreground">{description}</p>
        <div className="mt-6">{children}</div>
      </div>
    </PublicShell>
  );
}

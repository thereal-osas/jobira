import { Link, useRouterState, useNavigate } from "@tanstack/react-router";
import type { LucideIcon } from "lucide-react";
import { Bell, CheckCheck, LogOut, Menu, MessageSquare, Search, X } from "lucide-react";
import { useEffect, useState, type ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { Button } from "@/components/ui/button";
import { Logo } from "./logo";
import { ThemeButton } from "./shell";
import { ChatModal } from "./chat-modal";
import { NotificationRow } from "./notifications";
import { cn } from "@/lib/utils";
import { useAuth } from "@/lib/auth-context";
import { notificationsApi, chatApi } from "@/lib/api";
import { useNotificationMutations } from "@/lib/notifications";
import { portalPathForRole } from "@/lib/route-guards";

export type PortalNavItem = { label: string; to: string; icon: LucideIcon };

const roleLabels: Record<string, string> = {
  admin: "Administrator",
  cleaner: "Professional",
  client: "Client",
  company: "Cleaning company",
  recruiter: "Recruiter",
};

function initialsFor(fullName: string | undefined): string {
  if (!fullName) return "";
  return fullName
    .split(" ")
    .filter(Boolean)
    .map((part) => part[0])
    .join("")
    .slice(0, 2)
    .toUpperCase();
}

// `inbox={false}` hides messages and notifications, which restricted admins
// can't use.
export function PortalShell({ children, navigation, context, inbox = true }: { children: ReactNode; navigation: PortalNavItem[]; context: string; inbox?: boolean }) {
  const [mobileOpen, setMobileOpen] = useState(false);
  const location = useRouterState({ select: (state) => state.location });
  const path = location.pathname;
  const navigate = useNavigate();
  const { user, logout, isAuthenticated, isLoading } = useAuth();

  // The route guard checks the stored session before render; this catches
  // sessions that end while the portal is open (expired token, logout elsewhere).
  useEffect(() => {
    if (!isLoading && !isAuthenticated) {
      void navigate({ to: "/login", search: { redirect: location.href } });
    }
  }, [isLoading, isAuthenticated, navigate, location.href]);

  const [notificationsOpen, setNotificationsOpen] = useState(false);
  const [chatOpen, setChatOpen] = useState(false);

  const { data: userConversations = [] } = useQuery({
    queryKey: ["chat", "conversations"],
    queryFn: async () => {
      try {
        return await chatApi.listConversations();
      } catch {
        return [];
      }
    },
    enabled: Boolean(user) && inbox,
    refetchInterval: 60000,
  });

  const unreadMessagesCount = userConversations.reduce(
    (acc, c) => acc + (c.unread_count || 0),
    0
  );

  const { data: unreadCount = 0 } = useQuery({
    queryKey: ["notifications", "count"],
    queryFn: notificationsApi.countUnread,
    enabled: Boolean(user) && inbox,
    refetchInterval: 60000,
  });

  const recentQuery = useQuery({
    queryKey: ["notifications", "all"],
    queryFn: notificationsApi.listMine,
    enabled: Boolean(user) && notificationsOpen,
  });
  const recentNotifications = (recentQuery.data ?? []).slice(0, 8);
  const notificationsPath = `${portalPathForRole(user?.role)}/notifications` as const;

  useEffect(() => {
    if (!notificationsOpen) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setNotificationsOpen(false);
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [notificationsOpen]);

  const { markRead: markReadMutation, markAllRead: markAllReadMutation } = useNotificationMutations();

  const displayName = user?.full_name ?? "";
  const displayRole = user ? roleLabels[user.role] ?? user.role : "";
  const displayInitials = initialsFor(user?.full_name);

  const handleLogout = () => {
    logout();
    void navigate({ to: "/login" });
  };

  return <div className="min-h-screen bg-muted/45 text-foreground lg:grid lg:grid-cols-[232px_1fr]">
    <aside className={cn("fixed inset-y-0 left-0 z-50 flex w-[232px] flex-col border-r border-sidebar-border bg-sidebar p-4 transition-transform lg:sticky lg:top-0 lg:h-screen lg:translate-x-0", mobileOpen ? "translate-x-0" : "-translate-x-full")}>
      <div className="flex items-center justify-between"><Logo compact /><Button className="lg:hidden" variant="ghost" size="icon" onClick={() => setMobileOpen(false)} aria-label="Close navigation"><X /></Button></div>
      <p className="mt-7 px-3 text-[0.62rem] font-extrabold uppercase tracking-[0.16em] text-muted-foreground">{context}</p>
      <nav className="-mx-1 mt-3 min-h-0 flex-1 space-y-1 overflow-y-auto px-1" aria-label={`${context} navigation`}>{navigation.map((item, index) => {
        const firstExactMatch = navigation.findIndex((candidate) => candidate.to === path) === index;
        // A portal home link (/admin, /client, /cleaner) only lights up on its own page.
        const isPortalHome = item.to === "/admin" || item.to === "/client" || item.to === "/cleaner";
        const active = firstExactMatch || (!isPortalHome && path.startsWith(item.to));
        return <Link key={`${item.label}-${item.to}`} to={item.to} onClick={() => setMobileOpen(false)} className={cn("flex items-center gap-3 rounded-md px-3 py-2.5 text-sm font-semibold text-muted-foreground transition-colors hover:bg-sidebar-accent hover:text-sidebar-accent-foreground", active && "bg-sidebar-accent text-sidebar-accent-foreground")}><item.icon className="h-4 w-4" />{item.label}</Link>;
      })}</nav>
      <div className="mt-3 shrink-0 rounded-md border border-sidebar-border bg-sidebar-accent/55 p-4 [@media(max-height:800px)]:hidden"><p className="font-display text-sm font-semibold">A fairer future, together.</p><p className="mt-2 text-xs leading-5 text-muted-foreground">Connecting people, creating opportunities, building brighter communities.</p></div>
    </aside>
    {mobileOpen && <button className="fixed inset-0 z-40 bg-foreground/20 lg:hidden" onClick={() => setMobileOpen(false)} aria-label="Close navigation overlay" />}
    <div className="min-w-0">
      <header className="sticky top-0 z-30 flex h-[72px] items-center gap-3 border-b border-border bg-background/95 px-4 backdrop-blur-md sm:px-6">
        <Button className="lg:hidden" variant="ghost" size="icon" onClick={() => setMobileOpen(true)} aria-label="Open navigation"><Menu /></Button>
        <label className="relative hidden min-w-0 max-w-md flex-1 md:block"><span className="sr-only">Search</span><Search className="absolute left-3 top-2.5 h-4 w-4 text-muted-foreground" /><input className="h-10 w-full rounded-md border border-input bg-card pl-10 pr-3 text-sm outline-none focus:ring-2 focus:ring-ring" placeholder="Search Jobira..." /></label>
        <div className="ml-auto flex items-center gap-1 sm:gap-2">
          <ThemeButton />
          
          {inbox && (
          <>
          {/* Messages Button */}
          <Button
            variant="ghost"
            size="icon"
            aria-label="Messages"
            className="relative"
            onClick={() => setChatOpen(true)}
            title="Messages & Chat"
          >
            <MessageSquare className="h-4 w-4" />
            {unreadMessagesCount > 0 && (
              <span className="absolute right-1.5 top-1.5 flex h-4 w-4 items-center justify-center rounded-full bg-primary text-[10px] font-bold text-white">
                {unreadMessagesCount}
              </span>
            )}
          </Button>

          {/* Notifications Dropdown */}
          <div className="relative">
            <Button
              variant="ghost"
              size="icon"
              aria-label={unreadCount > 0 ? `Notifications, ${unreadCount} unread` : "Notifications"}
              aria-expanded={notificationsOpen}
              className="relative"
              onClick={() => setNotificationsOpen(!notificationsOpen)}
            >
              <Bell className="h-4 w-4" />
              {unreadCount > 0 && (
                <span className="absolute right-1 top-1 flex h-4 min-w-4 items-center justify-center rounded-full bg-destructive px-1 text-[10px] font-bold text-white" aria-hidden="true">
                  {unreadCount > 99 ? "99+" : unreadCount}
                </span>
              )}
            </Button>

            {notificationsOpen && (
              <>
                <div
                  className="fixed inset-0 z-40"
                  onClick={() => setNotificationsOpen(false)}
                />
                <div className="fixed inset-x-4 top-[76px] z-50 rounded-xl border border-border bg-card p-4 shadow-xl sm:absolute sm:inset-x-auto sm:right-0 sm:top-12 sm:w-96">
                  <div className="flex items-center justify-between border-b border-border pb-3">
                    <div className="flex items-center gap-2">
                      <h3 className="font-display text-sm font-bold">Notifications</h3>
                      {unreadCount > 0 && (
                        <span className="rounded-full bg-primary/10 px-2 py-0.5 text-[10px] font-bold text-primary">
                          {unreadCount} new
                        </span>
                      )}
                    </div>
                    {unreadCount > 0 && (
                      <button
                        onClick={() => markAllReadMutation.mutate()}
                        className="flex items-center gap-1 text-[11px] font-semibold text-primary hover:underline"
                      >
                        <CheckCheck className="h-3 w-3" />
                        Mark all as read
                      </button>
                    )}
                  </div>

                  <div className="mt-2 max-h-80 overflow-y-auto">
                    {recentQuery.isLoading ? (
                      <p className="py-6 text-center text-xs text-muted-foreground">Loading…</p>
                    ) : recentQuery.isError ? (
                      <p className="py-6 text-center text-xs text-destructive">Couldn't load notifications.</p>
                    ) : recentNotifications.length === 0 ? (
                      <p className="py-6 text-center text-xs text-muted-foreground">You're all caught up.</p>
                    ) : (
                      <ul className="space-y-1">
                        {recentNotifications.map((n) => (
                          <NotificationRow key={n.id} notification={n} compact onRead={(id) => markReadMutation.mutate(id)} />
                        ))}
                      </ul>
                    )}
                  </div>
                  <Link
                    to={notificationsPath}
                    onClick={() => setNotificationsOpen(false)}
                    className="mt-2 block border-t border-border pt-3 text-center text-xs font-semibold text-primary hover:underline"
                  >
                    View all notifications
                  </Link>
                </div>
              </>
            )}
          </div>
          </>
          )}
          <div className="ml-1 flex items-center gap-2 border-l border-border pl-3">
            <div className="flex h-9 w-9 items-center justify-center rounded-full bg-secondary text-xs font-bold">{displayInitials}</div>
            <div className="hidden sm:block">
              <p className="text-xs font-bold">{displayName}</p>
              <p className="text-[0.68rem] text-muted-foreground">{displayRole}</p>
            </div>
            <Button
              variant="ghost"
              size="icon"
              onClick={handleLogout}
              title="Log out"
              aria-label="Log out"
              className="text-muted-foreground hover:text-destructive"
            >
              <LogOut className="h-4 w-4" />
            </Button>
          </div>
        </div>
      </header>
      <main className="p-4 sm:p-6">{children}</main>
      <ChatModal isOpen={chatOpen} onClose={() => setChatOpen(false)} />
    </div>
  </div>;
}

export function PortalTitle({ title, description, action }: { title: string; description: string; action?: ReactNode }) {
  return <div className="mb-5 flex flex-col justify-between gap-4 sm:flex-row sm:items-end"><div><h1 className="font-display text-2xl font-semibold sm:text-3xl">{title}</h1><p className="mt-1 text-sm text-muted-foreground">{description}</p></div>{action}</div>;
}

export function MetricGrid({ items }: { items: { label: string; value: string; note: string; icon: LucideIcon; tone?: "blue" | "green" | "orange" | "violet" }[] }) {
  return <section className="grid gap-3 sm:grid-cols-2 xl:grid-cols-5">{items.map((item) => <article key={item.label} className="dashboard-card p-5"><div className="flex items-center gap-3"><span className={cn("flex h-9 w-9 items-center justify-center rounded-full", item.tone === "blue" && "bg-accent/10 text-accent", item.tone === "orange" && "bg-warning/15 text-warning", item.tone === "violet" && "bg-violet/10 text-violet", (!item.tone || item.tone === "green") && "bg-soft-green text-brand-leaf")}><item.icon className="h-4 w-4" /></span><p className="text-xs font-bold">{item.label}</p></div><div className="mt-4 flex items-end gap-3"><strong className="font-display text-3xl">{item.value}</strong><span className="pb-1 text-xs font-bold text-brand-leaf">{item.note}</span></div></article>)}</section>;
}


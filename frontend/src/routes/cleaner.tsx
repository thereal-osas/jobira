import { createFileRoute, Outlet } from "@tanstack/react-router";
import { Activity, Award, BarChart3, BellRing, Bookmark, BriefcaseBusiness, CalendarDays, Camera, ClipboardList, Clock, CreditCard, Flag, LayoutDashboard, ShieldCheck, Sparkles, UserCheck, Users } from "lucide-react";
import { JobPulseWidget } from "@/components/jobira/job-pulse-widget";
import { PortalShell, type PortalNavItem } from "@/components/jobira/portal-shell";
import { userWorkspaceType, WORKSPACE_WORDS } from "@/lib/account-families";
import { useAuth } from "@/lib/auth-context";
import { requireRole } from "@/lib/route-guards";

const cleanerNavigation: PortalNavItem[] = [
  { label: "Dashboard", to: "/cleaner", icon: LayoutDashboard },
  { label: "Matched jobs", to: "/cleaner/matches", icon: Sparkles },
  { label: "Job Pulse", to: "/job-pulse", icon: Activity },
  { label: "Find jobs", to: "/jobs", icon: BriefcaseBusiness },
  { label: "Saved jobs", to: "/cleaner/saved", icon: Bookmark },
  { label: "Job alerts", to: "/cleaner/alerts", icon: BellRing },
  { label: "Proposals & Invites", to: "/cleaner/applications", icon: ClipboardList },
  { label: "My Bookings", to: "/cleaner/bookings", icon: CalendarDays },
  { label: "Availability", to: "/cleaner/availability", icon: Clock },
  { label: "Analytics", to: "/cleaner/analytics", icon: BarChart3 },
  { label: "Reputation", to: "/cleaner/reputation", icon: Award },
  { label: "Work Proof", to: "/cleaner/portfolio", icon: Camera },
  { label: "Profile & Rates", to: "/cleaner/profile", icon: UserCheck },
  { label: "Verification", to: "/cleaner/verification", icon: ShieldCheck },
  { label: "Plan & billing", to: "/cleaner/billing", icon: CreditCard },
  { label: "Reports", to: "/cleaner/reports", icon: Flag },
];

export const Route = createFileRoute("/cleaner")({
  head: () => ({
    meta: [
      { title: "Professional Portal | Jobira" },
      { name: "description", content: "Manage your Jobira work, bookings, earnings and availability." },
    ],
  }),
  beforeLoad: requireRole("cleaner"),
  component: CleanerLayout,
});

function CleanerLayout() {
  const { user } = useAuth();
  const type = userWorkspaceType(user);
  // Pairs and small teams get a page for the people they work with.
  const navigation = type
    ? [cleanerNavigation[0], { label: WORKSPACE_WORDS[type].nav, to: "/cleaner/team", icon: Users }, ...cleanerNavigation.slice(1)]
    : cleanerNavigation;

  return (
    <PortalShell
      navigation={navigation}
      context="Professional Workspace"
    >
      <Outlet />
      <JobPulseWidget />
    </PortalShell>
  );
}

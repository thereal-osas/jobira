import { createFileRoute, Outlet } from "@tanstack/react-router";
import { Award, BriefcaseBusiness, CalendarDays, Camera, ClipboardList, Clock, LayoutDashboard, Sparkles, UserCheck } from "lucide-react";
import { PortalShell, type PortalNavItem } from "@/components/jobira/portal-shell";
import { requireRole } from "@/lib/route-guards";

const cleanerNavigation: PortalNavItem[] = [
  { label: "Dashboard", to: "/cleaner", icon: LayoutDashboard },
  { label: "Matched jobs", to: "/cleaner/matches", icon: Sparkles },
  { label: "Find jobs", to: "/jobs", icon: BriefcaseBusiness },
  { label: "Proposals & Invites", to: "/cleaner/applications", icon: ClipboardList },
  { label: "My Bookings", to: "/cleaner/bookings", icon: CalendarDays },
  { label: "Availability", to: "/cleaner/availability", icon: Clock },
  { label: "Progression & Badges", to: "/cleaner/reputation", icon: Award },
  { label: "Work Proof", to: "/cleaner/portfolio", icon: Camera },
  { label: "Profile & Rates", to: "/cleaner/profile", icon: UserCheck },
];

export const Route = createFileRoute("/cleaner")({
  head: () => ({
    meta: [
      { title: "Professional Portal | Jobira" },
      { name: "description", content: "Manage your Jobira cleaning business, bookings, earnings, and availability." },
    ],
  }),
  beforeLoad: requireRole("cleaner"),
  component: CleanerLayout,
});

function CleanerLayout() {
  return (
    <PortalShell
      navigation={cleanerNavigation}
      context="Professional Workspace"
    >
      <Outlet />
    </PortalShell>
  );
}

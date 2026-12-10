import { createFileRoute, Outlet } from "@tanstack/react-router";
import { BriefcaseBusiness, CalendarDays, Flag, LayoutDashboard, ListChecks, Settings, ShieldCheck, Star, Users } from "lucide-react";
import { PortalShell, type PortalNavItem } from "@/components/jobira/portal-shell";
import { requireRole } from "@/lib/route-guards";

const adminNavigation: PortalNavItem[] = [
  { label: "Dashboard", to: "/admin", icon: LayoutDashboard },
  { label: "Users", to: "/admin/users", icon: Users },
  { label: "Jobs", to: "/admin/jobs", icon: BriefcaseBusiness },
  { label: "Bookings", to: "/admin/bookings", icon: CalendarDays },
  { label: "Verification", to: "/admin/verification", icon: ShieldCheck },
  { label: "Reports & moderation", to: "/admin/reports", icon: Flag },
  { label: "Reputation", to: "/admin/reputation", icon: Star },
  { label: "Waitlist", to: "/admin/waitlist", icon: ListChecks },
  { label: "Plans & subscriptions", to: "/admin/settings", icon: Settings },
];

export const Route = createFileRoute("/admin")({ beforeLoad: requireRole("admin"), component: AdminLayout });

function AdminLayout() {
  return <PortalShell navigation={adminNavigation} context="Platform control"><Outlet /></PortalShell>;
}

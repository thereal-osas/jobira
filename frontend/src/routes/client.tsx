import { createFileRoute, Outlet } from "@tanstack/react-router";
import { BarChart3, BriefcaseBusiness, Building2, CalendarDays, CreditCard, Heart, Flag, Home, PlusCircle, RotateCcw, Settings, Star, Users } from "lucide-react";
import { PortalShell, type PortalNavItem } from "@/components/jobira/portal-shell";
import { requireRole } from "@/lib/route-guards";

const clientNavigation: PortalNavItem[] = [
  { label: "Home", to: "/client", icon: Home },
  { label: "Post a job", to: "/client/post-job", icon: PlusCircle },
  { label: "My jobs", to: "/client/jobs", icon: BriefcaseBusiness },
  { label: "My bookings", to: "/client/bookings", icon: CalendarDays },
  { label: "Insights", to: "/client/analytics", icon: BarChart3 },
  { label: "Rebook", to: "/client/rebook", icon: RotateCcw },
  { label: "My professionals", to: "/client/team", icon: Users },
  { label: "Favourites", to: "/client/favourites", icon: Heart },
  { label: "Company", to: "/client/company", icon: Building2 },
  { label: "Plan & billing", to: "/client/payments", icon: CreditCard },
  { label: "Reviews", to: "/client/reviews", icon: Star },
  { label: "Reports", to: "/client/reports", icon: Flag },
  { label: "Settings", to: "/client/settings", icon: Settings },
];

export const Route = createFileRoute("/client")({ beforeLoad: requireRole("client"), component: ClientLayout });

function ClientLayout() {
  return <PortalShell navigation={clientNavigation} context="Client workspace"><Outlet /></PortalShell>;
}
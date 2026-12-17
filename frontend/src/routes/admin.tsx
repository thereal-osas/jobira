import { createFileRoute, Navigate, Outlet, useRouterState } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { BriefcaseBusiness, CalendarDays, Flag, LayoutDashboard, ListChecks, Settings, ShieldCheck, Star, UserCog, Users } from "lucide-react";
import { PortalShell, type PortalNavItem } from "@/components/jobira/portal-shell";
import { ErrorState, StatePanel } from "@/components/jobira/state-panel";
import { adminApi, REVIEW_VERIFICATIONS } from "@/lib/api";
import { useAuth } from "@/lib/auth-context";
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
  { label: "Admin team", to: "/admin/team", icon: UserCog },
];

const reviewNavigation = adminNavigation.filter((item) => item.to === "/admin/verification");

export const Route = createFileRoute("/admin")({ beforeLoad: requireRole("admin"), component: AdminLayout });

function AdminLayout() {
  const { user } = useAuth();
  const path = useRouterState({ select: (state) => state.location.pathname });
  const access = useQuery({ queryKey: ["admin", "access", user?.id], queryFn: adminApi.getMyAccess, staleTime: 5 * 60_000 });

  if (!access.data) {
    return (
      <PortalShell navigation={[]} context="Platform control" inbox={false}>
        {access.isError ? <ErrorState error={access.error} onRetry={() => void access.refetch()} /> : <StatePanel kind="loading" title="Loading…" />}
      </PortalShell>
    );
  }

  if (!access.data.restricted) {
    return <PortalShell navigation={adminNavigation} context="Platform control"><Outlet /></PortalShell>;
  }

  // Restricted admins only reach what a super admin allowed. Document review
  // is the one permission with a page so far.
  if (!access.data.permissions?.[REVIEW_VERIFICATIONS]) {
    return (
      <PortalShell navigation={[]} context="Platform control" inbox={false}>
        <StatePanel kind="forbidden" title="Nothing to see here yet" message="A super admin needs to give you access to part of the admin area." />
      </PortalShell>
    );
  }

  return (
    <PortalShell navigation={reviewNavigation} context="Document review" inbox={false}>
      {path.startsWith("/admin/verification") ? <Outlet /> : <Navigate to="/admin/verification" replace />}
    </PortalShell>
  );
}

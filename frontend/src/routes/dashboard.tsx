import { createFileRoute, redirect } from "@tanstack/react-router";
import { getStoredToken, getStoredUser } from "@/lib/api";
import { portalPathForRole } from "@/lib/route-guards";

// Old links to /dashboard land on the signed-in user's own portal.
export const Route = createFileRoute("/dashboard")({
  beforeLoad: ({ location }) => {
    const user = getStoredUser();
    if (!getStoredToken() || !user) {
      throw redirect({ to: "/login", search: { redirect: location.href } });
    }
    throw redirect({ to: portalPathForRole(user.role) });
  },
});

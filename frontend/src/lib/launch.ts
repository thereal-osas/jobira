import type { QueryClient } from "@tanstack/react-query";
import { getStoredToken, request } from "@/lib/api";

// Pre-launch gate. The API decides (LAUNCH_MODE and TEAM_EMAILS there), so
// there's one switch for the whole platform: GET /launch says whether we're
// in waitlist mode and whether the signed-in person (an admin or team
// member) may use everything anyway.
export interface LaunchStatus {
  mode: "live" | "waitlist";
  full_access: boolean;
}

// Pages anyone can open before launch. Sign-up only succeeds for team
// emails; the API turns everyone else away.
const OPEN_BEFORE_LAUNCH = ["/coming-soon", "/login", "/register", "/privacy", "/terms", "/cookies"];

export function isOpenBeforeLaunch(pathname: string): boolean {
  const path = pathname.replace(/\/+$/, "") || "/";
  return OPEN_BEFORE_LAUNCH.includes(path);
}

// Keyed by token, so signing in or out asks again with the new identity.
export function launchStatusQuery() {
  return {
    queryKey: ["launch", getStoredToken() ?? ""] as const,
    queryFn: () => request<LaunchStatus>("/launch", { method: "GET" }),
    staleTime: 60_000,
  };
}

// If the API can't be reached, stay closed: better to show the waitlist
// than to expose unfinished pages. Errors aren't cached, so the next
// navigation tries again.
export async function loadLaunchStatus(queryClient: QueryClient): Promise<LaunchStatus> {
  try {
    return await queryClient.fetchQuery(launchStatusQuery());
  } catch {
    return { mode: "waitlist", full_access: false };
  }
}

import { redirect, type ParsedLocation } from "@tanstack/react-router";
import { getStoredToken, getStoredUser, type UserRole } from "./api";

export function portalPathForRole(role: string | undefined): "/admin" | "/cleaner" | "/client" {
  if (role === "admin") return "/admin";
  if (role === "cleaner") return "/cleaner";
  return "/client";
}

// Only allow same-origin relative paths as post-login redirects.
export function safeRedirectPath(value: unknown): string | undefined {
  if (typeof value !== "string") return undefined;
  if (!value.startsWith("/") || value.startsWith("//")) return undefined;
  return value;
}

export function requireRole(role: UserRole) {
  return ({ location }: { location: ParsedLocation }) => {
    const user = getStoredUser();

    if (!getStoredToken() || !user) {
      throw redirect({ to: "/login", search: { redirect: location.href } });
    }

    // Compare portals rather than raw roles so a stale stored role (e.g. the
    // pre-migration "user") lands on the client portal instead of looping.
    const userPortal = portalPathForRole(user.role);
    if (userPortal !== portalPathForRole(role)) {
      throw redirect({ to: userPortal });
    }
  };
}

export function requireAuth({ location }: { location: ParsedLocation }) {
  if (!getStoredToken() || !getStoredUser()) {
    throw redirect({ to: "/login", search: { redirect: location.href } });
  }
}

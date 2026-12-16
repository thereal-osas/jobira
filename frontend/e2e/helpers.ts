import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import type { Page } from "@playwright/test";

export const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..", "..");
export const apiUrl = (process.env.E2E_API_URL ?? "http://localhost:8080").replace(/\/+$/, "");
export const PASSWORD = "E2e-Password-123!";
export const USERS_FILE = path.join(path.dirname(fileURLToPath(import.meta.url)), ".auth", "users.json");

export type TestUser = { id: number; email: string; name: string };
export type TestUsers = { run: string; client: TestUser; cleaner: TestUser; admin: TestUser };
export type Role = "client" | "cleaner" | "admin";

export function testUsers(): TestUsers {
  return JSON.parse(readFileSync(USERS_FILE, "utf8")) as TestUsers;
}

export async function apiLogin(email: string): Promise<{ token: string; user: unknown }> {
  const response = await fetch(`${apiUrl}/auth/login`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ email, password: PASSWORD }),
  });
  if (!response.ok) throw new Error(`login ${email} failed: ${response.status}`);
  return response.json();
}

/** Adds a checked document upload straight to the database (tests/e2eseed). */
export function seedVerifiedUpload(userId: number): number {
  return Number(execFileSync("go", ["run", "./tests/e2eseed", "-user", String(userId)], { cwd: repoRoot, encoding: "utf8" }).trim());
}

/** Signs in through the API and stores the session the way the app does. */
export async function loginAs(page: Page, role: Role) {
  const user = testUsers()[role];
  const session = await apiLogin(user.email);
  await page.addInitScript(
    ([token, stored]) => {
      localStorage.setItem("jobira_auth_token", token);
      localStorage.setItem("jobira_auth_user", stored);
    },
    [session.token, JSON.stringify(session.user)] as const,
  );
  return user;
}

export async function apiCall<T>(role: Role, endpoint: string, init: RequestInit = {}): Promise<T> {
  const session = await apiLogin(testUsers()[role].email);
  const response = await fetch(`${apiUrl}${endpoint}`, {
    ...init,
    headers: { "Content-Type": "application/json", Authorization: `Bearer ${session.token}` },
  });
  const body = await response.json().catch(() => null);
  if (!response.ok) throw new Error(`${init.method ?? "GET"} ${endpoint} -> ${response.status}: ${JSON.stringify(body)}`);
  return body as T;
}

import { execFileSync } from "node:child_process";
import { mkdirSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { apiUrl, PASSWORD, USERS_FILE, type TestUsers } from "./helpers";

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..", "..");

async function api<T>(endpoint: string, init: RequestInit & { token?: string } = {}): Promise<T> {
  const response = await fetch(`${apiUrl}${endpoint}`, {
    ...init,
    headers: {
      "Content-Type": "application/json",
      ...(init.token ? { Authorization: `Bearer ${init.token}` } : {}),
    },
  });
  const body = await response.json().catch(() => null);
  if (!response.ok) throw new Error(`${init.method ?? "GET"} ${endpoint} -> ${response.status}: ${JSON.stringify(body)}`);
  return body as T;
}

type Auth = { token: string; user: { id: number; full_name: string; email: string } };

// Account families from the commercial-launch backend: household is a client,
// solo is a professional (role "cleaner").
async function register(fullName: string, email: string, family: "household" | "solo"): Promise<Auth> {
  return api<Auth>("/auth/register", { method: "POST", body: JSON.stringify({ full_name: fullName, email, password: PASSWORD, account_family: family }) });
}

// The database won't turn an existing account into an admin, so the admin is
// created directly (cmd/promote-admin -create), then signed in.
function createAdmin(fullName: string, email: string): Promise<Auth> {
  execFileSync("go", ["run", "./cmd/promote-admin", "-create", "-email", email, "-name", fullName], {
    cwd: repoRoot,
    stdio: "inherit",
    env: { ...process.env, ADMIN_PASSWORD: PASSWORD },
  });
  return api<Auth>("/auth/login", { method: "POST", body: JSON.stringify({ email, password: PASSWORD }) });
}

// In waitlist mode (E2E_LAUNCH_MODE=waitlist) sign-up is closed, so only the
// admin is created; the launch spec runs on its own.
const waitlistRun = process.env.E2E_LAUNCH_MODE === "waitlist";

// Creates a fresh client, cleaner (with a profile) and admin for this run.
export default async function globalSetup() {
  try {
    await fetch(`${apiUrl}/health`);
  } catch {
    throw new Error(`The API isn't reachable at ${apiUrl}. Start it first (see TESTING.md) or set E2E_API_URL.`);
  }

  if (!process.env.DATABASE_URL) {
    throw new Error("Set DATABASE_URL to the API's database so the test admin can be created.");
  }

  const run = Date.now().toString(36);
  const admin = await createAdmin("Ada Admin", `e2e-admin-${run}@test.jobira`);

  if (waitlistRun) {
    const users = { run, admin: { id: admin.user.id, email: admin.user.email, name: admin.user.full_name } };
    mkdirSync(path.dirname(USERS_FILE), { recursive: true });
    writeFileSync(USERS_FILE, JSON.stringify(users, null, 2));
    return;
  }

  const client = await register("Erin Client", `e2e-client-${run}@test.jobira`, "household");
  const cleaner = await register("Eli Cleaner", `e2e-cleaner-${run}@test.jobira`, "solo");

  await api("/profiles", {
    method: "POST",
    token: cleaner.token,
    body: JSON.stringify({
      bio: "Friendly, reliable domestic cleaner with five years of experience.",
      location: "Manchester",
      country: "UK",
      city: "Manchester",
      region: "North West",
      postcode_area: "M1",
      availability_status: "available_immediately",
      travel_radius_miles: 10,
      years_experience: 5,
      hourly_rate: 18,
      services_offered: "Domestic, Deep cleaning",
    }),
  });

  const users: TestUsers = {
    run,
    client: { id: client.user.id, email: client.user.email, name: client.user.full_name },
    cleaner: { id: cleaner.user.id, email: cleaner.user.email, name: cleaner.user.full_name },
    admin: { id: admin.user.id, email: admin.user.email, name: admin.user.full_name },
  };

  mkdirSync(path.dirname(USERS_FILE), { recursive: true });
  writeFileSync(USERS_FILE, JSON.stringify(users, null, 2));
}

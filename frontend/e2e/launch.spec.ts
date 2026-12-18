import { expect, test } from "@playwright/test";
import { loginAs } from "./helpers";

// Runs only against an API started with LAUNCH_MODE=waitlist, and with
// E2E_LAUNCH_MODE=waitlist set for Playwright (see playwright.config.ts).
test.describe("pre-launch (waitlist mode)", () => {
  test("visitors only see the waitlist @mobile", async ({ page }) => {
    for (const path of ["/", "/jobs", "/pricing", "/professionals", "/client", "/cleaner/matches", "/admin/waitlist"]) {
      await page.goto(path);
      await expect(page, `${path} should go to the waitlist`).toHaveURL(/\/coming-soon$/);
    }
    await expect(page.getByRole("button", { name: /Join the waitlist/ })).toBeVisible();

    // Sign-in stays reachable for the team.
    await page.goto("/login");
    await expect(page).toHaveURL(/\/login$/);
  });

  test("visitors can read the terms, privacy and cookie policies @mobile", async ({ page }) => {
    await page.goto("/coming-soon");
    const form = page.locator("form");
    await form.getByRole("link", { name: "Privacy Policy" }).click();
    await expect(page).toHaveURL(/\/privacy$/);
    await expect(page.getByRole("heading", { name: "Waiting List Privacy Policy" })).toBeVisible();

    await page.getByRole("navigation", { name: "Legal" }).getByRole("link", { name: "Terms and Conditions" }).click();
    await expect(page.getByRole("heading", { name: "Waiting List Terms" })).toBeVisible();

    await page.getByRole("navigation", { name: "Legal" }).getByRole("link", { name: "Cookie Policy" }).click();
    await expect(page.getByRole("heading", { name: "Cookie Policy" })).toBeVisible();
    await expect(page.getByText("jobira_waitlist_code (local storage)")).toBeVisible();
  });

  test("the API is closed to visitors but the waitlist works", async ({ request }) => {
    const api = process.env.E2E_API_URL ?? "http://localhost:8080";
    expect((await request.get(`${api}/jobs`)).status()).toBe(403);
    expect((await request.post(`${api}/auth/register`, { data: { email: "visitor@example.com", full_name: "V", password: "Password-123" } })).status()).toBe(403);

    const launch = await (await request.get(`${api}/launch`)).json();
    expect(launch).toEqual({ mode: "waitlist", full_access: false });

    const joined = await request.post(`${api}/waitlist`, { data: { email: `e2e-launch-${Date.now()}@test.jobira`, role: "client" } });
    expect(joined.status()).toBe(201);
  });

  test("admins can use the platform, including the waitlist admin", async ({ page }) => {
    await loginAs(page, "admin");
    await page.goto("/admin/waitlist");
    await expect(page).toHaveURL(/\/admin\/waitlist$/);
    await expect(page.getByRole("heading", { name: "Waitlist" })).toBeVisible();

    await page.goto("/jobs");
    await expect(page).toHaveURL(/\/jobs$/);
  });
});

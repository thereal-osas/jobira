import { expect, test } from "@playwright/test";
import { testUsers } from "./helpers";

test.describe("public pages", () => {
  test("waitlist: join, see place, and a referral moves the referrer up @mobile", async ({ page, browser }, testInfo) => {
    // Two browsers and several page loads: allow extra time under load.
    test.slow();
    // Each project (desktop, mobile) signs up its own people.
    const run = `${testUsers().run}-${testInfo.project.name}`;

    await page.goto("/coming-soon?utm_source=e2e");
    await page.getByText("I offer a service").click();
    await expect(page.getByText("What do you do?")).toBeVisible();
    await page.getByText("Housekeeping", { exact: true }).click();
    await page.getByLabel("Email", { exact: true }).fill(`e2e-waitlist-${run}@test.jobira`);
    await page.getByLabel(/First name/).fill("Wendy");
    await page.getByLabel(/Postcode/).fill("m1 1ae");
    await page.getByRole("button", { name: /Join the waitlist/ }).click();

    await expect(page.getByText("You're on the list!")).toBeVisible();
    await expect(page.getByText("Offering:")).toContainText("Housekeeping");
    const link = await page.getByLabel("Your referral link").inputValue();
    expect(link).toMatch(/\/coming-soon\?ref=[A-Z2-9]{8}$/);

    // A friend joins from the link in a separate browser.
    const friendContext = await browser.newContext();
    const friend = await friendContext.newPage();
    await friend.goto(link);
    await expect(friend.getByText("A friend invited you")).toBeVisible();
    // A profession that isn't listed, in the friend's own words.
    await friend.getByText("Something else").click();
    await friend.getByLabel("Your service, in your own words").fill("Dog walking");
    await friend.getByLabel("Email", { exact: true }).fill(`e2e-friend-${run}@test.jobira`);
    await friend.getByRole("button", { name: /Join the waitlist/ }).click();
    await expect(friend.getByText("You're on the list!")).toBeVisible();
    await friendContext.close();

    // Returning to the page shows the saved status with the referral counted.
    await page.reload();
    await expect(page.getByText("1 friend has joined with your link.")).toBeVisible();
  });

  test("waitlist: joining twice returns the existing place", async ({ page }, testInfo) => {
    const run = `${testUsers().run}-${testInfo.project.name}`;
    await page.goto("/coming-soon");
    await page.getByLabel("Email", { exact: true }).fill(`e2e-waitlist-${run}@test.jobira`);
    await page.getByRole("button", { name: /Join the waitlist/ }).click();
    await expect(page.getByText("You're already on the list.")).toBeVisible();
  });

  test("waitlist: rejects a bad postcode", async ({ page }) => {
    await page.goto("/coming-soon");
    await page.getByLabel("Email", { exact: true }).fill(`e2e-bad-${Date.now()}@test.jobira`);
    await page.getByLabel(/Postcode/).fill("London");
    await page.getByRole("button", { name: /Join the waitlist/ }).click();
    await expect(page.getByRole("alert")).toContainText("UK postcode");
  });

  test("professionals: signed-out visitors see the leaderboard and a sign-in prompt", async ({ page }) => {
    await page.goto("/professionals");
    await expect(page.getByRole("heading", { name: "Sign in to browse every professional" })).toBeVisible();
    await expect(page.getByRole("heading", { name: "Top professionals on Jobira" })).toBeVisible();
  });

  test("job pulse: shows live counts from open jobs @mobile", async ({ page }) => {
    await page.goto("/job-pulse");
    await expect(page.getByRole("heading", { name: /See where opportunity/ })).toBeVisible();
    // Either the live card (there are open jobs) or the empty state.
    await expect(page.getByText(/open opportunit(y|ies)|No open jobs yet/).first()).toBeVisible();
  });

  test("theme follows the visitor's local time of day", async ({ browser }) => {
    // Playwright sets the clock; the page's time zone is the browser's.
    for (const [time, dark] of [
      ["2026-06-01T10:00:00", false],
      ["2026-06-01T21:00:00", true],
    ] as const) {
      const context = await browser.newContext({ timezoneId: "Europe/London" });
      const page = await context.newPage();
      await page.clock.setFixedTime(new Date(`${time}+01:00`));
      await page.goto("/coming-soon");
      await expect(page.locator("html")).toHaveClass(dark ? /\bdark\b/ : /^(?!.*\bdark\b)/);
      await context.close();
    }
  });

  test("portal routes send signed-out visitors to login", async ({ page }) => {
    await page.goto("/admin/users");
    await expect(page).toHaveURL(/\/login\?redirect=/);
  });
});

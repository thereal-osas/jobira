import { expect, test } from "@playwright/test";
import { loginAs } from "./helpers";

test.describe("dashboards and insights", () => {
  test("cleaner dashboard, analytics and reputation tabs", async ({ page }) => {
    await loginAs(page, "cleaner");

    await page.goto("/cleaner");
    await expect(page.getByRole("heading", { name: "New opportunities are waiting." })).toBeVisible();
    await expect(page.getByRole("region", { name: "Jobs for you" })).toBeVisible();
    await expect(page.getByRole("switch", { name: /available now/i })).toBeVisible();

    await page.goto("/cleaner/analytics");
    await expect(page.getByRole("region", { name: "Applications vs bookings" })).toBeVisible();
    await expect(page.getByText("Jobs applied for")).toBeVisible();

    await page.goto("/cleaner/reputation");
    await page.getByRole("tab", { name: "Leaderboard" }).click();
    await expect(page.getByRole("region", { name: "Your position" })).toBeVisible();
    await page.getByRole("tab", { name: "Reviews" }).click();
    await expect(page.getByRole("region", { name: "Rating breakdown" })).toBeVisible();
  });

  test("client posts a job with the new form @mobile", async ({ page }) => {
    await loginAs(page, "client");
    await page.goto("/client/post-job");

    // Required fields are checked before moving on.
    await page.getByRole("button", { name: /Next step/ }).click();
    await expect(page.getByRole("alert")).toContainText("job title");

    await page.getByLabel("Job title").fill(`E2E housekeeping ${Date.now()}`);
    await page.getByLabel("Job description").fill("Weekly housekeeping for a two-bedroom flat.");
    await page.getByText("Housekeeping", { exact: true }).click();
    await page.getByRole("button", { name: /Next step/ }).click();

    await page.getByLabel("Location").fill("12 Deansgate, M3 2BW");
    await page.getByText("Morning", { exact: true }).click();
    await page.getByLabel("Budget").fill("45");
    await page.getByRole("button", { name: /Next step/ }).click();

    await expect(page.getByText("Housekeeping").first()).toBeVisible();
    await page.getByRole("button", { name: "Publish job" }).click();
    // Live straight away, or waiting for a one-off posting fee if the free posts are used up.
    await expect(page.getByText(/Your job is live|One step left to publish|free job post|limit/i).first()).toBeVisible();
  });

  test("client insights page", async ({ page }) => {
    await loginAs(page, "client");
    await page.goto("/client/analytics");
    await expect(page.getByRole("heading", { name: "Your insights" })).toBeVisible();
    await expect(page.getByRole("region", { name: "Job activity" })).toBeVisible();
    await expect(page.getByRole("region", { name: "Recent activity" })).toBeVisible();
  });

  test("admin dashboard charts and job tiles", async ({ page }) => {
    await loginAs(page, "admin");
    await page.goto("/admin");
    await expect(page.getByRole("region", { name: "Job activity" })).toBeVisible();
    await expect(page.getByRole("region", { name: "User growth" })).toBeVisible();

    await page.goto("/admin/jobs");
    await expect(page.getByText("Total jobs")).toBeVisible();
    await page.locator("tbody tr").first().getByRole("button").first().click();
    await expect(page.getByRole("complementary", { name: /details/ })).toBeVisible();
  });

  test("public reputation page", async ({ page }) => {
    await page.goto("/reputation");
    await expect(page.getByRole("heading", { name: /Trust you/ })).toBeVisible();
    await page.getByRole("tab", { name: "Highest rated" }).click();
    await expect(page.getByRole("tab", { name: "Highest rated" })).toHaveAttribute("aria-selected", "true");
  });
});

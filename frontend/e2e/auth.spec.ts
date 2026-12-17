import { expect, test } from "@playwright/test";
import { loginAs, PASSWORD, testUsers } from "./helpers";

test.describe("auth and role guards", () => {
  test("registering as a cleaner lands in the cleaner portal", async ({ page }) => {
    await page.goto("/register");
    await page.getByRole("button", { name: /Find clients & grow earnings/ }).click();
    await page.getByLabel("Full name").fill("New Cleaner");
    await page.getByLabel("Email").fill(`e2e-register-${Date.now()}@test.jobira`);
    await page.getByLabel("Password", { exact: true }).fill(PASSWORD);
    await page.getByLabel(/Confirm/).fill(PASSWORD);
    await page.getByRole("button", { name: /Create Account/ }).click();
    await expect(page).toHaveURL(/\/cleaner/);
  });

  test("a small team signs up with its team name and gets a team page @mobile", async ({ page }, testInfo) => {
    const name = `Bright Homes ${Date.now()}`;
    await page.goto("/register");
    await page.getByRole("button", { name: /Find clients & grow earnings/ }).click();
    await page.getByText("As a small team").click();
    await page.getByLabel("Team name").fill(name);
    await page.getByLabel("Your full name").fill("Tess Team");
    await page.getByLabel("Email").fill(`e2e-team-${testInfo.project.name}-${Date.now()}@test.jobira`);
    await page.getByLabel("Password", { exact: true }).fill(PASSWORD);
    await page.getByLabel(/Confirm/).fill(PASSWORD);
    await page.getByRole("button", { name: /Create Account/ }).click();
    await expect(page).toHaveURL(/\/cleaner$/);
    await page.goto("/cleaner/team");
    await expect(page.getByRole("heading", { name })).toBeVisible();
    await expect(page.getByRole("cell", { name: /Tess Team/ })).toBeVisible();
  });

  test("a business account can still post business jobs after a reload", async ({ page }) => {
    await page.goto("/register");
    await page.getByText("A business or rental property").click();
    await page.getByLabel(/full name/i).fill("Bo Business");
    await page.getByLabel("Email").fill(`e2e-business-${Date.now()}@test.jobira`);
    await page.getByLabel("Password", { exact: true }).fill(PASSWORD);
    await page.getByLabel(/Confirm/).fill(PASSWORD);
    await page.getByRole("button", { name: /Create Account/ }).click();
    await expect(page).toHaveURL(/\/client$/);
    // The second load reads the account the API sent back on the first.
    await page.goto("/client/post-job");
    await page.waitForLoadState("networkidle");
    await page.reload();
    await page.waitForLoadState("networkidle");
    await expect(page.getByRole("group", { name: "Type of work" }).getByRole("radio")).toHaveCount(5);
  });

  test("a recruiter signs up and posts a vacancy", async ({ page }) => {
    const stamp = Date.now();
    await page.goto("/register");
    await page.getByText("A recruitment agency").click();
    await page.getByLabel("Agency name").fill(`Staffing ${stamp}`);
    await page.getByLabel("Your full name").fill("Rae Recruiter");
    await page.getByLabel("Email").fill(`e2e-recruiter-${stamp}@test.jobira`);
    await page.getByLabel("Password", { exact: true }).fill(PASSWORD);
    await page.getByLabel(/Confirm/).fill(PASSWORD);
    await page.getByRole("button", { name: /Create Account/ }).click();
    await expect(page).toHaveURL(/\/client$/);

    await page.goto("/client/post-job");
    await page.getByLabel("Job title").fill(`Housekeeper ${stamp}`);
    await page.getByLabel("Job description").fill("Full-time housekeeper, £13 an hour.");
    await expect(page.getByText("Hire staff")).toBeVisible();
    await expect(page.getByText("Deep clean")).toHaveCount(0);
    await page.getByLabel("Number of vacancies").fill("3");
    await page.getByRole("button", { name: "Next step" }).click();
    await page.getByLabel("Location").fill("10 High Street, M1 1AE");
    await page.getByLabel("Pay", { exact: true }).fill("13");
    await page.getByLabel("Post as").selectOption({ label: `Staffing ${stamp}` });
    await page.getByRole("button", { name: "Next step" }).click();
    await page.getByRole("button", { name: "Publish job" }).click();
    await expect(page.getByRole("heading", { name: "Your job is live" })).toBeVisible();
    await page.goto("/client/jobs");
    await expect(page.getByRole("heading", { name: `Housekeeper ${stamp}` })).toBeVisible();
    await expect(page.getByText(/Recruitment/).first()).toBeVisible();
  });

  test("a cleaning company can post every kind of job", async ({ page }) => {
    const stamp = Date.now();
    await page.goto("/register");
    await page.getByRole("button", { name: /Find clients & grow earnings/ }).click();
    await page.getByText("As a cleaning company").click();
    await page.getByLabel("Company name").fill(`Sparkle ${stamp}`);
    await page.getByLabel("Your full name").fill("Cam Company");
    await page.getByLabel("Email").fill(`e2e-company-${stamp}@test.jobira`);
    await page.getByLabel("Password", { exact: true }).fill(PASSWORD);
    await page.getByLabel(/Confirm/).fill(PASSWORD);
    await page.getByRole("button", { name: /Create Account/ }).click();
    await expect(page).toHaveURL(/\/client$/);
    await page.goto("/client/post-job");
    const types = page.getByRole("group", { name: "Type of work" });
    await expect(types.getByRole("radio")).toHaveCount(6);
    await page.goto("/client/company");
    await expect(page.getByRole("heading", { name: `Sparkle ${stamp}` })).toBeVisible();
  });

  test("the login form signs a client in", async ({ page }) => {
    await page.goto("/login");
    await page.getByLabel("Email").fill(testUsers().client.email);
    await page.getByLabel("Password", { exact: true }).fill(PASSWORD);
    await page.getByRole("button", { name: /Sign In/ }).click();
    await expect(page).toHaveURL(/\/client/);
  });

  test("a client can't open the admin portal", async ({ page }) => {
    await loginAs(page, "client");
    await page.goto("/admin/users");
    await expect(page).toHaveURL(/\/client$/);
  });

  test("a cleaner can't open the client portal", async ({ page }) => {
    await loginAs(page, "cleaner");
    await page.goto("/client/team");
    await expect(page).toHaveURL(/\/cleaner$/);
  });
});

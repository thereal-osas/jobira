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

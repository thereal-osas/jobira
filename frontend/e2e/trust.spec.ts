import { expect, test } from "@playwright/test";
import { apiCall, apiUrl, loginAs, PASSWORD, seedVerifiedUpload, testUsers } from "./helpers";

// Report texts include the run ID because the database outlives a test run.
const cleanerReport = () => `E2E cleaner report ${testUsers().run}`;
const spamReport = () => `E2E spam report ${testUsers().run}`;

// These run in order: the cleaner submits, the admin reviews, everyone sees the result.
test.describe.configure({ mode: "serial" });

test.describe("verification, reports, profiles and moderation", () => {
  test("cleaner submits a document for verification", async ({ page }) => {
    const { cleaner } = testUsers();

    // Only the storage steps are faked: the tests have no S3 bucket. Sending the
    // request for review goes to the real API.
    const uploadId = seedVerifiedUpload(cleaner.id);
    const headers = { "access-control-allow-origin": "*" };
    await page.route("**/verifications/uploads/ticket", (route) =>
      route.fulfill({
        headers,
        json: { upload_id: uploadId, upload_url: "https://jobira-e2e.s3.eu-west-2.amazonaws.com/id.pdf", content_type: "application/pdf", expires_at: new Date(Date.now() + 300_000).toISOString() },
      }),
    );
    let uploaded = false;
    await page.route("https://jobira-e2e.s3.eu-west-2.amazonaws.com/**", (route) => {
      uploaded = route.request().method() === "PUT";
      return route.fulfill({ headers, status: 200 });
    });
    await page.route("**/verifications/uploads/confirm", (route) => route.fulfill({ headers, json: { status: "verified" } }));

    await loginAs(page, "cleaner");
    await page.goto("/cleaner/verification");
    await page.getByLabel("Type").selectOption("id_check");
    await page.getByLabel("Your document").setInputFiles({ name: "notes.txt", mimeType: "text/plain", buffer: Buffer.from("no") });
    await expect(page.getByText("Choose a PDF, JPG or PNG file.")).toBeVisible();
    await page.getByLabel("Your document").setInputFiles({ name: "id.pdf", mimeType: "application/pdf", buffer: Buffer.from("%PDF-1.4 e2e") });
    await page.getByRole("button", { name: "Send for review" }).click();
    await expect(page.getByText("ID check sent.")).toBeVisible();
    expect(uploaded).toBe(true);
    await expect(page.getByRole("region", { name: "Your requests" }).getByText("pending")).toBeVisible();
  });

  test("admin approves the ID, which verifies the cleaner", async ({ page }) => {
    const { cleaner } = testUsers();
    await loginAs(page, "admin");
    await page.goto("/admin/verification");
    const card = page.locator("li", { hasText: `user #${cleaner.id}` }).first();
    await card.getByRole("button", { name: "Approve" }).click();
    await page.getByLabel(/Note/).fill("Checked in e2e");
    await page.getByRole("dialog").getByRole("button", { name: "Approve" }).click();
    await expect(page.getByText(/approved\. They're now verified\./)).toBeVisible();
  });

  test("cleaner sees the decision and the verified status", async ({ page }) => {
    await loginAs(page, "cleaner");
    await page.goto("/cleaner/verification");
    await expect(page.getByText("Note from Jobira: Checked in e2e")).toBeVisible();
    await expect(page.getByText("Profile status:").locator("..")).toContainText("verified");
  });

  test("client views the profile, favourites, notes and reports the cleaner", async ({ page }) => {
    const { cleaner } = testUsers();
    await loginAs(page, "client");
    await page.goto(`/professionals/${cleaner.id}`);

    await expect(page.getByRole("heading", { name: new RegExp(cleaner.name) })).toBeVisible();
    await expect(page.getByText("Verified", { exact: true })).toBeVisible();
    await expect(page.getByRole("heading", { name: "Track record" })).toBeVisible();

    await page.getByRole("button", { name: "Add to favourites" }).click();
    await expect(page.getByRole("button", { name: "In your favourites" })).toBeVisible();

    await page.getByLabel("New note").fill("Great with pets");
    await page.getByRole("button", { name: "Add note" }).click();
    await expect(page.getByText("Great with pets")).toBeVisible();

    await page.getByRole("button", { name: "Report", exact: true }).click();
    await page.getByLabel("Reason").fill(cleanerReport());
    await page.getByRole("button", { name: "Send report" }).click();
    await expect(page.getByText("Thanks. Our team will review your report.")).toBeVisible();
  });

  test("client sees the cleaner under recently viewed and favourites", async ({ page }) => {
    const { cleaner } = testUsers();
    await loginAs(page, "client");
    await page.goto("/client/team");
    // The cleaning team lists favourites, so the cleaner is already here.
    await expect(page.getByText(cleaner.name).first()).toBeVisible();
    await page.getByRole("tab", { name: "Recently viewed" }).click();
    await expect(page.getByText(cleaner.name)).toBeVisible();

    await page.goto("/client/favourites");
    await expect(page.getByRole("heading", { name: cleaner.name })).toBeVisible();
  });

  test("client sends a general report and sees it listed", async ({ page }) => {
    await loginAs(page, "client");
    await page.goto("/client/reports");
    await page.getByRole("button", { name: "Report a problem" }).click();
    await page.getByLabel("What is this about?").selectOption("spam");
    await page.getByLabel("Reason").fill(spamReport());
    await page.getByRole("button", { name: "Send report" }).click();
    await expect(page.getByText("Your report has been sent")).toBeVisible();
    await expect(page.getByText(spamReport())).toBeVisible();
    await expect(page.getByText(cleanerReport())).toBeVisible();
  });

  test("admin reviews the report and the client sees the reply", async ({ page }) => {
    await loginAs(page, "admin");
    await page.goto("/admin/reports");
    await page.locator("tr", { hasText: spamReport() }).getByRole("button", { name: "Review" }).click();
    await page.getByLabel("Status").selectOption("resolved");
    await page.getByLabel("Notes").fill("Handled in e2e");
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page.getByText(/marked resolved/)).toBeVisible();

    await page.getByRole("tab", { name: "Cleaner reports" }).click();
    await expect(page.getByText(cleanerReport())).toBeVisible();

    const replies = await apiCall<{ admin_notes: string; reason: string }[]>("client", "/reports/me");
    expect(replies.find((r) => r.reason === spamReport())?.admin_notes).toBe("Handled in e2e");
  });

  test("cleaner sees the client's profile view in analytics", async ({ page }) => {
    await loginAs(page, "cleaner");
    await page.goto("/cleaner/reputation");
    const views = page.getByRole("region", { name: /Profile views/ });
    await expect(views.getByText("Clients", { exact: true }).locator("..")).toContainText("1");
  });
});

test.describe("admin tools", () => {
  test("a restricted admin can only check documents", async ({ page, browser }) => {
    const { cleaner } = testUsers();
    const stamp = Date.now();
    const email = `e2e-reviewer-${stamp}@test.jobira`;
    await loginAs(page, "admin");
    await page.goto("/admin/team");
    await page.getByRole("button", { name: "Add an admin" }).click();
    await page.getByLabel("Full name").fill(`Robin Reviewer ${stamp}`);
    await page.getByLabel("Email").fill(email);
    await page.getByLabel("Password").fill(PASSWORD);
    await page.getByRole("button", { name: "Add admin", exact: true }).click();
    await expect(page.getByText(/can now sign in and check documents/)).toBeVisible();
    await expect(page.locator("li", { hasText: email })).toContainText("Can check verification documents");

    const context = await browser.newContext();
    const reviewer = await context.newPage();
    await reviewer.goto("/login");
    await reviewer.getByLabel("Email").fill(email);
    await reviewer.getByLabel("Password", { exact: true }).fill(PASSWORD);
    await reviewer.getByRole("button", { name: /Sign In/ }).click();
    await expect(reviewer).toHaveURL(/\/admin\/verification$/);
    await reviewer.getByRole("tab", { name: "All requests" }).click();
    const card = reviewer.locator("li", { hasText: `user #${cleaner.id}` }).first();
    // The tests have no S3 bucket, so the real API says storage isn't set up.
    await card.getByRole("button", { name: "Open document" }).click();
    await expect(card.getByText("Document storage isn't set up on this server yet.")).toBeVisible();
    await reviewer.goto("/admin/users");
    await expect(reviewer).toHaveURL(/\/admin\/verification$/);
    await expect(reviewer.getByRole("link", { name: "Users" })).toHaveCount(0);
    await context.close();
  });

  test("dashboard shows live numbers", async ({ page }) => {
    await loginAs(page, "admin");
    await page.goto("/admin");
    await expect(page.getByRole("region", { name: "Platform numbers" })).toBeVisible();
    await expect(page.getByText("On the waitlist")).toBeVisible();
  });

  test("suspending a user blocks them until reactivated", async ({ page }) => {
    const { cleaner } = testUsers();
    await loginAs(page, "admin");
    await page.goto("/admin/users");
    await page.getByLabel("Search users").fill(cleaner.email);
    const row = page.locator("tr", { hasText: cleaner.email });
    await row.getByRole("button", { name: "Suspend" }).click();
    await page.getByLabel("Reason").fill("E2E suspension");
    await page.getByRole("dialog").getByRole("button", { name: "Suspend" }).click();
    await expect(row.getByText("suspended", { exact: true })).toBeVisible();

    await expect(apiCall("cleaner", "/user/me")).rejects.toThrow(/403/);

    await row.getByRole("button", { name: "Reactivate" }).click();
    await expect(row.getByText("active", { exact: true })).toBeVisible();
    await expect(apiCall("cleaner", "/user/me")).resolves.toBeTruthy();
  });

  test("waitlist page lists sign-ups and exports CSV", async ({ page }) => {
    const run = `${testUsers().run}-desktop`;
    await loginAs(page, "admin");
    await page.goto("/admin/waitlist");
    await page.getByLabel("Search the waitlist").fill(`e2e-waitlist-${run}`);
    await expect(page.locator("tr", { hasText: `e2e-waitlist-${run}@test.jobira` })).toContainText("M1");

    const download = page.waitForEvent("download");
    await page.getByRole("button", { name: "Export CSV" }).click();
    expect((await download).suggestedFilename()).toMatch(/^jobira-waitlist-.*\.csv$/);
  });

  test("admin stops emails for, then removes, someone who asks", async ({ page }) => {
    const email = `e2e-leave-${testUsers().run}@test.jobira`;
    const joined = await fetch(`${apiUrl}/waitlist`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ email, role: "client", marketing_consent: true }),
    });
    expect(joined.status).toBe(201);

    await loginAs(page, "admin");
    await page.goto("/admin/waitlist");
    await page.getByLabel("Search the waitlist").fill(email);
    const row = page.locator("tr", { hasText: email });
    await expect(row).toContainText("Yes");

    await row.getByRole("button", { name: `Stop news and updates for ${email}` }).click();
    await expect(page.getByText(`${email} won't get news and updates any more.`)).toBeVisible();
    await expect(row).toContainText("No");

    await row.getByRole("button", { name: `Remove ${email} from the waitlist` }).click();
    await page.getByRole("dialog").getByRole("button", { name: "Remove", exact: true }).click();
    await expect(page.getByText(`${email} was removed from the waitlist.`)).toBeVisible();
    await expect(page.locator("tr", { hasText: email })).toHaveCount(0);
  });

  test("plans and reputation pages load", async ({ page }) => {
    await loginAs(page, "admin");
    await page.goto("/admin/settings");
    await expect(page.getByRole("table", { name: "Subscription plans" })).toContainText("Household Standard Monthly");
    await page.goto("/admin/reputation");
    await expect(page.getByRole("heading", { name: "Reputation" })).toBeVisible();
  });
});

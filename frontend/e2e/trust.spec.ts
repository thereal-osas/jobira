import { expect, test } from "@playwright/test";
import { apiCall, loginAs, seedVerifiedUpload, testUsers } from "./helpers";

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
        json: { upload_id: uploadId, upload_url: "https://storage.example.invalid/id.pdf", content_type: "application/pdf", expires_at: new Date(Date.now() + 300_000).toISOString() },
      }),
    );
    let uploaded = false;
    await page.route("https://storage.example.invalid/**", (route) => {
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
    await expect(page.locator("li", { hasText: "ID check" }).getByText("pending")).toBeVisible();
  });

  test("admin approves it and turns on the profile badge", async ({ page }) => {
    const { cleaner } = testUsers();
    await loginAs(page, "admin");
    await page.goto("/admin/verification");
    const card = page.locator("li", { hasText: `user #${cleaner.id}` }).first();
    await card.getByRole("button", { name: "Approve" }).click();
    await page.getByLabel(/Note/).fill("Checked in e2e");
    await expect(page.getByLabel(/Also show the Verified badge/)).toBeChecked();
    await page.getByRole("dialog").getByRole("button", { name: "Approve" }).click();
    await expect(page.getByText(/approved\. Their profile now shows as verified\./)).toBeVisible();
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

  test("plans and reputation pages load", async ({ page }) => {
    await loginAs(page, "admin");
    await page.goto("/admin/settings");
    await expect(page.getByRole("table", { name: "Subscription plans" })).toContainText("Household Monthly");
    await page.goto("/admin/reputation");
    await expect(page.getByRole("heading", { name: "Reputation" })).toBeVisible();
  });
});

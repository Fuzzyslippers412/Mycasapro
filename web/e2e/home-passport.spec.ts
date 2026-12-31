import { type Browser, expect, type Page, test } from "@playwright/test";

const password = "a-long-test-password";
let accountSeq = 100;

async function person(browser: Browser, project: { use: object }) {
  accountSeq += 1;
  const context = await browser.newContext({
    ...project.use,
    extraHTTPHeaders: { "X-Forwarded-For": `10.42.${process.pid % 250}.${accountSeq}` },
  });
  const page = await context.newPage();
  const problems: string[] = [];
  page.on("pageerror", (error) => problems.push(error.message));
  return { page, problems };
}

async function register(page: Page, name: string) {
  const email = `${name.toLowerCase().replace(/\s+/g, "-")}-${Date.now()}@example.test`;
  await page.getByLabel("Your name").fill(name);
  await page.getByLabel("Email address").fill(email);
  await page.getByLabel("Password").fill(password);
  await page.locator("form").getByRole("button", { name: "Create account" }).click();
}

async function expectFits(page: Page) {
  const extra = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(extra, `${page.url()} scrolls sideways`).toBeLessThanOrEqual(0);
}

test("multi-home switcher, zero-record empty states, Home Passport CRUD, room suggestions, and Home Team save", async ({ browser }, info) => {
  const home = await person(browser, info.project);
  const guest = await person(browser, info.project);

  await home.page.goto("/homeowner");
  await register(home.page, "Amina Homeowner");

  // Zero-property onboarding: Galidima is hidden by default and layout fits viewport
  await expect(home.page.getByRole("heading", { name: "Add your home" })).toBeVisible();
  await expect(home.page.getByText(/Galidima/i)).toHaveCount(0);
  await expectFits(home.page);

  // Create Home 1
  await home.page.getByLabel("Property name").fill("42 Oak Lane");
  await home.page.getByLabel("Street address").fill("42 Oak Lane");
  await home.page.getByLabel("City").fill("Tacoma");
  await home.page.getByLabel("State or region").fill("WA");
  await home.page.getByLabel("Postal code").fill("98401");
  await home.page.getByRole("button", { name: "Save and continue" }).click();

  // Verify calm zero-record empty states on Home 1 and Galidima still hidden
  await expect(home.page.getByText("No repairs reported")).toBeVisible();
  await expect(home.page.getByText("No rooms or outdoor areas recorded")).toBeVisible();
  await expect(home.page.getByText(/Galidima/i)).toHaveCount(0);
  await expectFits(home.page);

  // 1. Spaces CRUD
  await home.page.getByRole("button", { name: "Add space" }).click();
  await home.page.getByLabel("Space name").fill("Main Kitchen");
  await home.page.getByLabel(/Floor or zone/).fill("First floor");
  await home.page.getByRole("button", { name: "Save space" }).click();
  await expect(home.page.getByText("Main Kitchen")).toBeVisible();

  // 2. Systems & appliances CRUD linked to Main Kitchen
  await home.page.getByRole("tab", { name: /Systems & appliances/ }).click();
  await expect(home.page.getByText("No systems or appliances recorded")).toBeVisible();
  await home.page.getByRole("button", { name: "Add system" }).click();
  await home.page.getByLabel("System or appliance name").fill("Bosch Induction Range");
  await home.page.getByLabel("Category").selectOption("appliance");
  await home.page.getByLabel(/Room or space/).selectOption({ label: "Main Kitchen" });
  await home.page.getByLabel(/Serial number/).fill("SN-8841");
  await home.page.getByLabel(/Installed on/).fill("2025-02-15");
  await home.page.getByLabel(/Warranty expires/).fill("2030-02-15");
  await home.page.getByRole("button", { name: "Save system" }).click();
  await expect(home.page.getByText("Bosch Induction Range")).toBeVisible();
  await expect(home.page.getByText("Serial: SN-8841")).toBeVisible();

  // 3. Manuals & documents upload
  await home.page.getByRole("tab", { name: /Manuals & documents/ }).click();
  await expect(home.page.getByText("No manuals or documents uploaded")).toBeVisible();
  await home.page.getByRole("button", { name: "Upload document" }).click();
  await home.page.getByLabel("Document title").fill("Bosch Range Manual");
  await home.page.getByLabel(/Linked system or appliance/).selectOption({ label: "Bosch Induction Range" });
  const pdfBuffer = Buffer.from("%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\n%%EOF\n");
  await home.page.locator("#passport-panel-documents input[type=file]").setInputFiles({
    name: "bosch-manual.pdf",
    mimeType: "application/pdf",
    buffer: pdfBuffer,
  });
  await home.page.getByRole("button", { name: "Save document" }).click();
  await expect(home.page.getByText("Bosch Range Manual")).toBeVisible();
  await expect(home.page.getByText("Linked to Bosch Induction Range")).toBeVisible();

  // 4. Repair intake shows Main Kitchen room suggestion while keeping free-text entry
  await home.page.getByRole("button", { name: "Report an issue" }).click();
  const repairDialog = home.page.getByRole("dialog");
  await repairDialog.getByLabel("Issue title").fill("Drawer latch loose");
  await repairDialog.getByLabel("Category").selectOption("appliance");
  await repairDialog.getByRole("button", { name: "Main Kitchen" }).click();
  await expect(repairDialog.getByLabel("Room or area")).toHaveValue("Main Kitchen");
  await repairDialog.getByLabel("What did you notice?").fill("Warming drawer latch catches on the left rail.");
  await repairDialog.getByRole("button", { name: "Submit repair request" }).click();
  await expect(repairDialog).toBeHidden();
  await expect(home.page.getByText("Drawer latch loose")).toBeVisible();

  // Complete a repair journey and save the pro to Home Team in one tap
  await home.page.getByRole("button", { name: "Private invite" }).click();
  const inviteDialog = home.page.getByRole("dialog");
  await inviteDialog.getByRole("button", { name: "Create private link" }).click();
  const link = await inviteDialog.getByLabel("New private estimate link").inputValue();
  await home.page.keyboard.press("Escape");

  await guest.page.goto(link);
  await guest.page.getByLabel("Your name").fill("Elena Vance");
  await guest.page.getByLabel(/Business name/).fill("Vance Appliance Care");
  await guest.page.getByLabel("Email", { exact: false }).first().fill("elena@vancecare.test");
  await guest.page.getByLabel("Scope of work").fill("Replace drawer latch assembly and align rail.");
  await guest.page.getByLabel("Amount").fill("240");
  await guest.page.getByRole("button", { name: "Send $240.00 estimate" }).click();
  await expect(guest.page.getByText("Your estimate is with the homeowner.")).toBeVisible();

  await home.page.reload();
  await home.page.getByRole("button", { name: "Review 1 estimate" }).click();
  await home.page.getByRole("dialog").getByRole("button", { name: "Approve and create project" }).click();

  await guest.page.reload();
  await guest.page.getByRole("button", { name: "Start approved work" }).click();
  await guest.page.getByLabel("Completed work").fill("Replaced latch and verified drawer alignment.");
  await guest.page.getByRole("button", { name: "Submit work for review" }).click();

  await home.page.reload();
  await home.page.getByRole("link", { name: /Drawer latch loose/ }).first().click();
  await home.page.getByRole("button", { name: "Accept completed work" }).click();
  await expect(home.page.getByRole("button", { name: "Save pro to Home Team" })).toBeVisible();
  await home.page.getByRole("button", { name: "Save pro to Home Team" }).click();
  await expect(home.page.getByText("Saved to Home Team")).toBeVisible();

  // Cross-route hash jump from /homeowner/projects/[id] -> /homeowner#home-record must scroll after skeleton unmounts and clear sticky mobile header
  await home.page.getByRole("link", { name: "Home record" }).first().click();
  await expect(home.page.locator("#home-record")).toBeVisible();
  await expect
    .poll(async () => {
      return home.page.evaluate(() => {
        const el = document.getElementById("home-record");
        if (!el) return -1;
        const rect = el.getBoundingClientRect();
        const header = document.querySelector(".mobile-header");
        const headerBottom = header && window.getComputedStyle(header).display !== "none" ? header.getBoundingClientRect().bottom : 0;
        return rect.top >= headerBottom - 1 && rect.top < window.innerHeight ? 1 : 0;
      });
    })
    .toBe(1);

  // Same-route nav jump to #calendar must also clear sticky mobile header
  await home.page.getByRole("link", { name: "Calendar" }).first().click();
  await expect
    .poll(async () => {
      return home.page.evaluate(() => {
        const el = document.getElementById("calendar");
        if (!el) return -1;
        const rect = el.getBoundingClientRect();
        const header = document.querySelector(".mobile-header");
        const headerBottom = header && window.getComputedStyle(header).display !== "none" ? header.getBoundingClientRect().bottom : 0;
        return rect.top >= headerBottom - 1 && rect.top < window.innerHeight ? 1 : 0;
      });
    })
    .toBe(1);

  await home.page.getByRole("tab", { name: /Home Team/ }).click();
  await expect(home.page.locator("#passport-panel-team").getByText("Vance Appliance Care")).toBeVisible();

  // 5. Add second property and verify strict two-home isolation
  await home.page.getByRole("button", { name: "Add property" }).click();
  const propDialog = home.page.getByRole("dialog");
  await propDialog.getByLabel("Property name").fill("88 Cedar Cabin");
  await propDialog.getByLabel("Street address").fill("88 Cedar Way");
  await propDialog.getByLabel("City").fill("Leavenworth");
  await propDialog.getByLabel("State or region").fill("WA");
  await propDialog.getByLabel("Postal code").fill("98826");
  await propDialog.getByRole("button", { name: "Save property" }).click();
  await expect(propDialog).toBeHidden();

  await expect(home.page.getByRole("heading", { name: "88 Cedar Cabin" }).first()).toBeVisible();
  await expect(home.page.getByText("No repairs reported")).toBeVisible();
  await expect(home.page.getByText("Drawer latch loose")).toHaveCount(0);
  await expect(home.page.locator("#passport-panel-team").getByText("Vance Appliance Care")).toHaveCount(0);
  await home.page.getByRole("tab", { name: /Spaces/ }).click();
  await expect(home.page.getByText("No rooms or outdoor areas recorded")).toBeVisible();
  await expect(home.page.getByText("Main Kitchen")).toHaveCount(0);
  await expectFits(home.page);

  // Switch back to 42 Oak Lane and verify Home 1 records remain intact
  await home.page.getByLabel("Active home").selectOption({ label: "42 Oak Lane" });
  await expect(home.page.getByRole("heading", { name: "42 Oak Lane" }).first()).toBeVisible();
  await expect(home.page.getByText("Main Kitchen")).toBeVisible();
  await expect(home.page.getByText("Drawer latch loose")).toBeVisible();
  await expectFits(home.page);

  expect([...home.problems, ...guest.problems]).toEqual([]);
});

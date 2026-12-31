import { type Browser, expect, type Locator, type Page, test } from "@playwright/test";
import { openMailbox } from "./mailbox";

const password = "a-long-test-password";
let account = 0;

// Each person gets a separate browser session and network address, as in real life.
async function person(browser: Browser, project: { use: object }) {
  account += 1;
  const context = await browser.newContext({
    ...project.use,
    extraHTTPHeaders: { "X-Forwarded-For": `10.0.${process.pid % 250}.${account}` },
  });
  const page = await context.newPage();
  const problems: string[] = [];
  page.on("pageerror", (error) => problems.push(error.message));
  return { page, problems };
}

async function register(page: Page, name: string) {
  const email = `${name}-${Date.now()}@example.test`;
  await page.getByLabel("Your name").fill(name);
  await page.getByLabel("Email address").fill(email);
  await page.getByLabel("Password").fill(password);
  await page.locator("form").getByRole("button", { name: "Create account" }).click();
  return email;
}

async function expectFits(page: Page) {
  const extra = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(extra, `${page.url()} scrolls sideways`).toBeLessThanOrEqual(0);
}

async function expectOnScreen(page: Page, dialog: Locator) {
  await expect(dialog).toBeVisible();
  await dialog.evaluate((element) => Promise.all(element.getAnimations().map((animation) => animation.finished)));
  const box = (await dialog.boundingBox())!;
  const view = page.viewportSize()!;
  expect(box.x).toBeGreaterThanOrEqual(0);
  expect(box.y).toBeGreaterThanOrEqual(0);
  expect(box.x + box.width).toBeLessThanOrEqual(view.width + 1);
  expect(box.y + box.height).toBeLessThanOrEqual(view.height + 1);
}

function localTime(hoursFromNow: number) {
  const date = new Date(Date.now() + hoursFromNow * 3_600_000);
  return new Date(date.getTime() - date.getTimezoneOffset() * 60_000).toISOString().slice(0, 16);
}

async function addHome(page: Page) {
  await page.getByLabel("Property name").fill("42 Oak Lane");
  await page.getByLabel("Street address").fill("42 Oak Lane Rear");
  await page.getByLabel("City").fill("Tacoma");
  await page.getByLabel("State or region").fill("WA");
  await page.getByLabel("Postal code").fill("98401");
  await page.getByRole("button", { name: "Save and continue" }).click();
  await expect(page.getByText("No repairs reported")).toBeVisible();
}

async function reportRepair(page: Page) {
  await page.getByRole("button", { name: "Report an issue" }).click();
  const dialog = page.getByRole("dialog");
  await expectOnScreen(page, dialog);
  await dialog.getByLabel("Issue title").fill("Leaking tap");
  await dialog.getByLabel("Category").selectOption("plumbing");
  await dialog.getByLabel("Room or area").fill("Kitchen");
  await dialog.getByLabel("What did you notice?").fill("It drips all night.");
  await dialog.getByRole("button", { name: "Submit repair request" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByText("Leaking tap")).toBeVisible();
}

async function invite(page: Page) {
  await page.getByRole("button", { name: "Private invite" }).click();
  const dialog = page.getByRole("dialog");
  await expectOnScreen(page, dialog);
  await dialog.getByRole("button", { name: "Create private link" }).click();
  const link = await dialog.getByLabel("New private estimate link").inputValue();
  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();
  return link;
}

async function quote(page: Page, amount: string) {
  await page.getByLabel("Your name").fill("Guest Pro");
  await page.getByLabel("Email", { exact: false }).first().fill("guest@example.test");
  await page.getByLabel("Scope of work").fill("Replace the cartridge");
  await page.getByLabel("Amount").fill(amount);
}

test("dialogs stay on screen and show their own errors", async ({ browser }, info) => {
  const { page, problems } = await person(browser, info.project);
  await page.goto("/homeowner");
  await register(page, "Homeowner");
  await addHome(page);
  await expectFits(page);
  await expect(page.getByText(/qualified/i)).toHaveCount(0);

  const opener = page.getByRole("button", { name: "Report an issue" });
  await opener.click();
  const dialog = page.getByRole("dialog");
  await expectOnScreen(page, dialog);
  await dialog.getByLabel("Issue title").fill("Tap");
  await dialog.getByLabel("Category").selectOption("plumbing");
  await dialog.getByLabel("Room or area").fill("Kitchen");
  await dialog.getByLabel("What did you notice?").fill("Drip");
  await dialog.locator("input[type=file]").setInputFiles({ name: "notes.txt", mimeType: "text/plain", buffer: Buffer.from("x") });
  await dialog.getByRole("button", { name: "Submit repair request" }).click();
  const alert = dialog.getByRole("alert");
  await expect(alert).toContainText("notes.txt");
  await expect(alert).toBeInViewport();
  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();
  await expect(opener).toBeFocused();
  expect(problems).toEqual([]);
});

test("a repair goes from report to warranty without a contractor account", async ({ browser }, info) => {
  const home = await person(browser, info.project);
  const guest = await person(browser, info.project);
  await home.page.goto("/homeowner");
  await register(home.page, "Homeowner");
  await addHome(home.page);
  await reportRepair(home.page);
  const link = await invite(home.page);

  await guest.page.goto(link);
  await expect(guest.page.getByRole("heading", { name: "Leaking tap" })).toBeVisible();
  await expect(guest.page.getByText("Oak Lane")).toHaveCount(0);
  await expectFits(guest.page);
  await quote(guest.page, "1,20");
  await guest.page.getByRole("button", { name: /^Send/ }).click();
  await expect(guest.page.getByRole("alert").filter({ hasText: "1,20" })).toBeVisible();
  await guest.page.getByLabel("Amount").fill("1,200");
  await guest.page.getByRole("button", { name: "Send $1,200.00 estimate" }).click();
  await expect(guest.page.getByText("Your estimate is with the homeowner.")).toBeVisible();

  await home.page.reload();
  await home.page.getByRole("button", { name: "Review 1 estimate" }).click();
  const estimates = home.page.getByRole("dialog");
  await expectOnScreen(home.page, estimates);
  await estimates.getByRole("button", { name: "Approve and create project" }).click();
  await expect(estimates).toBeHidden();
  await home.page.getByRole("link", { name: /Leaking tap/ }).click();
  await expect(home.page.getByText("Approved scope", { exact: true })).toBeVisible();

  // The open guest page learns about the approval on its own.
  await expect(guest.page.getByText("The homeowner approved your estimate.")).toBeVisible({ timeout: 25_000 });
  await expect(guest.page.getByText("42 Oak Lane Rear")).toBeVisible();
  await expectFits(guest.page);

  await guest.page.getByLabel("Arrival", { exact: true }).fill(localTime(24));
  await guest.page.getByLabel("End", { exact: true }).fill(localTime(25));
  await guest.page.getByRole("button", { name: "Propose visit" }).click();
  await expect(guest.page.getByText("Waiting for confirmation")).toBeVisible();
  await home.page.reload();
  await home.page.getByRole("tab", { name: /Schedule/ }).click();
  await home.page.getByRole("button", { name: /Confirm|Approve visit/ }).first().click();
  await expect(home.page.locator(".status-pill", { hasText: "scheduled" }).first()).toBeVisible();

  await guest.page.reload();
  await guest.page.getByRole("button", { name: "Start approved work" }).click();
  await expect(guest.page.getByText(/Work is in progress/)).toBeVisible();

  const change = guest.page.locator("form").filter({ hasText: "Added work summary" });
  await change.getByLabel("Added work summary").fill("New valve");
  await change.getByLabel("Why the scope changed").fill("The old valve is cracked");
  await change.getByLabel("Additional labor").fill("1,2oo");
  await change.getByLabel("Additional materials").fill("50");
  await change.getByRole("button", { name: "Send change order" }).click();
  await expect(change.getByRole("alert")).toContainText("1,2oo");
  await change.getByLabel("Additional labor").fill("1,200");
  await change.getByRole("button", { name: "Send change order" }).click();
  await expect(guest.page.getByText("Added scope: $1,250.00")).toBeVisible();

  await home.page.reload();
  await expectFits(home.page);
  await home.page.getByRole("tab", { name: /Scope/ }).click();
  await home.page.getByRole("button", { name: "Approve added work" }).click();
  await home.page.getByRole("tab", { name: /Overview/ }).click();
  await expect(home.page.getByText("$2,450.00")).toBeVisible();

  await guest.page.reload();
  await guest.page.getByLabel("Completed work").fill("Tap and valve replaced and tested");
  await guest.page.getByRole("button", { name: "Submit work for review" }).click();
  await expect(guest.page.getByText("Waiting for homeowner review")).toBeVisible();
  await home.page.reload();
  await home.page.getByRole("button", { name: "Accept completed work" }).click();
  await expect(home.page.locator(".status-pill", { hasText: "completed" }).first()).toBeVisible();

  await guest.page.reload();
  const warranty = guest.page.locator("form").filter({ hasText: "Warranty title" });
  await warranty.getByLabel("Warranty title").fill("One year on parts");
  await warranty.getByLabel("Coverage terms").fill("Parts and labor");
  await warranty.getByLabel("Coverage starts").fill(localTime(0));
  await warranty.getByRole("button", { name: "Record warranty" }).click();
  await expect(guest.page.getByText("One year on parts")).toBeVisible();
  await home.page.reload();
  await expect(home.page.getByText("One year on parts").first()).toBeVisible();
  expect([...home.problems, ...guest.problems]).toEqual([]);
});

test("a contractor adds the job by email, bills it, and the homeowner records payment", async ({ browser }, info) => {
  const mailbox = await openMailbox();
  try {
    const home = await person(browser, info.project);
    const pro = await person(browser, info.project);
    await home.page.goto("/homeowner");
    await register(home.page, "Homeowner");
    await addHome(home.page);
    await reportRepair(home.page);
    const link = await invite(home.page);
    await pro.page.goto(link);
    await quote(pro.page, "$1,200");
    await pro.page.getByRole("button", { name: /^Send/ }).click();
    await expect(pro.page.getByText("Your estimate is with the homeowner.")).toBeVisible();
    await home.page.reload();
    await home.page.getByRole("button", { name: "Review 1 estimate" }).click();
    await home.page.getByRole("button", { name: "Approve and create project" }).click();
    await home.page.getByRole("link", { name: /Leaking tap/ }).click();

    await pro.page.reload();
    await pro.page.getByRole("link", { name: "Manage this project in MyCasaPro" }).click();
    await register(pro.page, "Pro");
    await pro.page.getByRole("button", { name: "Email the confirmation link" }).click();
    await expect(pro.page.getByText("g***@example.test")).toBeVisible();
    const find = () => mailbox.messages.map((message) => /http:\/\/localhost:\d+\/contractor\/claim#[\w-]{43}/.exec(message)?.[0]).find(Boolean);
    await expect.poll(find, { timeout: 30_000 }).toBeTruthy();
    expect(mailbox.messages.find((message) => message.includes("/contractor/claim#"))).toMatch(/^To:.*guest@example\.test/m);
    await pro.page.goto(find()!);
    await pro.page.getByRole("button", { name: "Confirm and add the project" }).click();
    await expect(pro.page.getByRole("heading", { name: "Leaking tap is in your account" })).toBeVisible();
    await expectFits(pro.page);
    await pro.page.getByRole("link", { name: "Open the project" }).click();
    await pro.page.getByRole("tab", { name: /Payments/ }).click();

    const bill = pro.page.locator("form").filter({ hasText: "Send scope-linked invoice" });
    await bill.getByPlaceholder("Invoice summary").fill("Tap repair");
    await bill.locator("input[name=due_at]").fill(localTime(48));
    await bill.getByPlaceholder("Amount to bill ($)").fill("1,200");
    await bill.getByRole("button", { name: "Send scope-linked invoice" }).click();
    await expect(pro.page.getByRole("heading", { name: "Tap repair" })).toBeVisible();
    await expectFits(pro.page);

    await home.page.reload();
    await home.page.getByRole("tab", { name: /Payments/ }).click();
    await expect(home.page.getByText(/securely online/)).toHaveCount(0);
    await home.page.getByText("Record a payment made elsewhere").click();
    await home.page.getByRole("button", { name: "Record external payment" }).click();
    await expect(home.page.getByText(/Recorded by homeowner, bank transfer/)).toBeVisible();

    const stale = await person(browser, info.project);
    await stale.page.goto(link);
    await expect(stale.page.getByRole("heading", { name: "This repair invitation is closed." })).toBeVisible();
    await pro.page.goto("/contractor");
    await expect(pro.page.getByText("Requests to review")).toHaveCount(0);
    await expectFits(pro.page);
    expect([...home.problems, ...pro.problems]).toEqual([]);
  } finally {
    await mailbox.close();
  }
});

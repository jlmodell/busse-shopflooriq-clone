import { expect, test } from "@playwright/test";
import { FIXTURE_EMAIL, installApi } from "./fixtures";

test("login rejects an outside address and accepts a fixture code", async ({ page }) => {
  await installApi(page, "out");
  await page.goto("/login");

  await page.getByLabel("Email").fill("not-a-person@example.test");
  await page.getByRole("button", { name: "Send code" }).click();
  await expect(page.getByRole("alert").filter({ hasText: "Only @busseinc.com" })).toBeVisible();

  await page.getByLabel("Email").fill(FIXTURE_EMAIL);
  await page.getByRole("button", { name: "Send code" }).click();
  await expect(page.getByLabel(`Code for ${FIXTURE_EMAIL}`)).toBeVisible();
  await page.getByLabel(`Code for ${FIXTURE_EMAIL}`).fill("000000");
  await page.getByRole("button", { name: "Sign in" }).click();

  await expect(page.getByRole("heading", { name: "Shop floor" })).toBeVisible();
  await expect(page.getByText(FIXTURE_EMAIL)).toBeVisible();
  await expect(page.getByText("Smoke", { exact: true })).toBeVisible();
});

test("kiosk shows the station, its open request, and the request picker", async ({ page }) => {
  await installApi(page, "kiosk");
  await page.goto("/kiosk");

  await expect(page.getByRole("heading", { name: "Pack line" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Parts" })).toBeVisible();
  await expect(page.getByText("Missing piece")).toBeVisible();
  await expect(page.getByText("Waiting")).toBeVisible();
  await expect(page.getByRole("listitem").filter({ hasText: "Smoke" })).toBeVisible();
  await expect(page.getByText("Check the lot card.")).toBeVisible();
  await expect(page.getByRole("listitem").filter({ hasText: "Night" })).toContainText("Off duty");

  await page.getByRole("button", { name: "Request" }).click();
  await expect(page.getByRole("button", { name: "Hold" })).toBeVisible();
});

test("tv board shows the station lamp and the open ticket", async ({ page }) => {
  await installApi(page, "person");
  await page.goto("/tv");

  await expect(page.getByRole("heading", { name: "Floor" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "West floor" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Pack line" })).toBeVisible();
  await expect(page.getByText("Yellow")).toBeVisible();
  await expect(page.getByText("Missing piece")).toBeVisible();
});

test("admin shows pairing and the queue record form", async ({ page }) => {
  await installApi(page, "admin");
  await page.goto("/admin");

  await expect(page.getByRole("heading", { name: "Pair a station tablet" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Records" })).toBeVisible();
  await page.getByRole("button", { name: "Parts" }).click();
  await expect(page.getByLabel("Name")).toHaveValue("Parts");
  await expect(page.getByLabel("Reasons, one per line")).toHaveValue("Hold\nMissing piece");
  await expect(page.getByLabel("Break calendar")).toHaveValue("cal-hand");
});

test("admin opens a shift and a break calendar", async ({ page }) => {
  await installApi(page, "admin");
  await page.goto("/admin");

  await page.getByRole("tab", { name: "Shifts" }).click();
  await page.getByRole("button", { name: "First" }).click();
  await expect(page.getByLabel("Start")).toHaveValue("06:30");
  await expect(page.getByLabel("Length, minutes")).toHaveValue("570");
  await expect(page.getByRole("checkbox", { name: "Monday" })).toBeChecked();
  await expect(page.getByRole("checkbox", { name: "Sunday" })).not.toBeChecked();

  await page.getByRole("tab", { name: "Calendars" }).click();
  await page.getByRole("button", { name: "Hand Labor Breaks" }).click();
  await expect(page.getByLabel("Breaks, one per line")).toHaveValue("Lunch 11:45 12:15");
});

test("admin edits a line and reads its history, then a channel", async ({ page }) => {
  await installApi(page, "admin");
  await page.goto("/admin");

  await page.getByRole("tab", { name: "Lines" }).click();
  await page.getByRole("button", { name: "West floor" }).click();
  await expect(page.getByLabel("Name")).toHaveValue("West floor");
  await expect(page.getByRole("checkbox", { name: "Pack line" })).toBeChecked();

  await page.getByRole("tab", { name: "History" }).click();
  await expect(page.getByText("Updated: name")).toBeVisible();
  await expect(page.getByText("smoke.test@busseinc.com")).toBeVisible();

  await page.getByRole("tab", { name: "Channels" }).click();
  await page.getByRole("button", { name: "Board" }).click();
  await expect(page.getByLabel("Instruction")).toHaveValue("Check the lot card.");
});

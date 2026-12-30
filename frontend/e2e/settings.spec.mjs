import { readFile } from "node:fs/promises";
import { join } from "node:path";
import { expect, test } from "@playwright/test";

import { writeDemoBoard } from "./demo-board.mjs";
import {
  aboutDialog,
  expectConnected,
  expectNoAxeViolations,
  launch,
  makeSandbox,
  open,
  settingsMenu,
  shot,
  stopIfRunning,
  waitForManualURL,
} from "./support.mjs";

// The band's Settings gear (FH-149) and its menu (FH-223): the theme
// submenu, merging or archiving a project, and About Flashheart, in the
// same place on every view and the ticket page.
test.describe.configure({ mode: "serial" });

let sandbox;
let server;
let context;
let page;

test.beforeAll(async ({ browser }) => {
  sandbox = await makeSandbox();
  const demo = join(sandbox.home, "demo");
  await writeDemoBoard(demo);
  sandbox.root = demo;
  server = launch(sandbox, ["serve", "--foreground"]);
  const url = await waitForManualURL(server.child, server.output);
  context = await browser.newContext();
  page = await context.newPage();
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.goto(url);
  await page.waitForURL((current) => current.pathname === "/");
});

test.afterAll(async () => {
  await context?.close();
  if (server) await stopIfRunning(server.child);
  await sandbox?.cleanup();
});

const band = () => page.getByRole("banner");
const gear = () => band().getByRole("button", { name: "Settings" });
const menu = () => settingsMenu(page);
const config = () =>
  readFile(join(sandbox.root, ".flashheart", "config.yaml"), "utf8");

test("the gear sits between the backend status and Quit on every screen", async () => {
  for (const hash of [
    "#/all/overview",
    "#/all/workstreams",
    "#/p/flashheart/table",
    "#/p/flashheart/board",
    "#/ticket/FH-36",
  ]) {
    await open(page, hash);
    await expect(gear(), hash).toBeVisible();
    const order = await band()
      .getByRole("button")
      .evaluateAll((buttons) =>
        buttons.map(
          (button) =>
            button.getAttribute("aria-label") ?? button.textContent?.trim(),
        ),
      );
    const settings = order.indexOf("Settings");
    expect(order[settings - 1], hash).toBe(
      "Backend connected. Check connection",
    );
    expect(order[settings + 1], hash).toBe("Quit");
  }
});

test("the rail has no footer: root and version are in About Flashheart", async () => {
  await open(page, "#/p/flashheart/board");
  // The sandbox's root ends in /demo (the path may be resolved).
  const rootPath = /\/demo$/;
  await expect(page.getByText(rootPath)).toHaveCount(0);
  const about = await aboutDialog(page);
  await expect(about.getByText(rootPath)).toBeVisible();
  for (const term of ["Version", "Build", "Agent protocol", "Board root"])
    await expect(about.getByRole("term").filter({ hasText: term })).toHaveCount(
      1,
    );
  for (const [width, height] of [
    [1440, 900],
    [390, 844],
  ])
    for (const theme of ["light", "dark"]) {
      await page.setViewportSize({ width, height });
      await page.emulateMedia({ colorScheme: theme, reducedMotion: "reduce" });
      await expectNoAxeViolations(page, `about ${width} ${theme}`);
      await shot(page, `about-${width}-${theme}`, { keepFocus: true });
    }
  await page.keyboard.press("Escape");
  await expect(about).toHaveCount(0);
  await expect(gear()).toBeFocused();
});

test("a theme chosen in the submenu applies at once and survives a reload", async () => {
  await open(page, "#/ticket/FH-36");
  await (await menu()).getByRole("menuitem", { name: "Theme" }).click();
  await (await menu()).getByRole("menuitemradio", { name: "Dark" }).click();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
  // It stays open to show the change.
  await expect(gear()).toHaveAttribute("aria-expanded", "true");
  await expect.poll(config).toContain("theme: dark");
  await page.reload();
  await expectConnected(page);
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
  await (await menu()).getByRole("menuitem", { name: "Theme" }).click();
  await expect(
    (await menu()).getByRole("menuitemradio", { name: "Dark" }),
  ).toBeChecked();
  await (await menu()).getByRole("menuitemradio", { name: "System" }).click();
  await expect.poll(config).toContain("theme: system");
  await page.keyboard.press("Escape");
  await page.keyboard.press("Escape");
});

test("project names show in a list or a wave, and the choice survives a reload", async () => {
  await open(page, "#/p/flashheart/board");
  const choose = async (name) => {
    await (await menu())
      .getByRole("menuitem", { name: /^Project names/ })
      .click();
    await (await menu()).getByRole("menuitemradio", { name }).click();
  };
  await choose("Wave");
  for (const theme of ["light", "dark"]) {
    await page.emulateMedia({ colorScheme: theme, reducedMotion: "reduce" });
    await shot(page, `settings-project-names-1440-${theme}`, {
      keepFocus: true,
    });
    await expectNoAxeViolations(page, `project names menu ${theme}`);
  }
  await expect.poll(config).toContain("project_names: wave");
  await page.reload();
  await expectConnected(page);
  const mark = page
    .getByRole("navigation", { name: "Projects" })
    .getByRole("button", { name: /: Flashheart / });
  await mark.hover();
  await expect(page.locator("[data-wave-name]")).toHaveText("Flashheart");
  await expect(page.locator("[data-list-name]")).toHaveCount(0);
  await choose("List");
  await page.keyboard.press("Escape");
  await page.keyboard.press("Escape");
  await expect.poll(config).toContain("project_names: list");
  await mark.hover();
  await expect(
    page.locator("[data-list-name]").filter({ hasText: "Flashheart" }),
  ).toBeVisible();
  await expect(page.locator("[data-wave-name]")).toHaveCount(0);
  await page.mouse.move(700, 600);
});

test("the menu works from the keyboard and returns to the gear", async () => {
  await open(page, "#/p/flashheart/board");
  const item = (name) => page.getByRole("menuitem", { name });
  await gear().focus();
  await page.keyboard.press("Enter");
  await expect(item("Theme")).toBeFocused();
  await page.keyboard.press("ArrowRight");
  await expect(
    page.getByRole("menuitemradio", { name: "System" }),
  ).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(item("Theme")).toBeFocused();
  await page.keyboard.press("ArrowDown");
  await expect(item(/^Project names/)).toBeFocused();
  await page.keyboard.press("ArrowDown");
  await expect(item(/^Older projects/)).toBeFocused();
  await page.keyboard.press("ArrowDown");
  await expect(item("Merge project into…")).toBeFocused();
  await page.keyboard.press("End");
  await expect(item("About Flashheart")).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(gear()).toHaveAttribute("aria-expanded", "false");
  await expect(gear()).toBeFocused();
});

test("merge and archive act on the project on screen, or ask which", async () => {
  const choose = async (name) =>
    (await menu()).getByRole("menuitem", { name }).click();
  const dialog = (name) => page.getByRole("dialog", { name });
  for (const hash of ["#/p/flashheart/overview", "#/ticket/FH-36"]) {
    await open(page, hash);
    await choose("Merge project into…");
    await expect(dialog("Merge Flashheart into…"), hash).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(gear()).toBeFocused();
    await choose("Archive project…");
    await expect(dialog("Archive Flashheart?"), hash).toBeVisible();
    await page.keyboard.press("Escape");
  }
  await open(page, "#/all/board");
  await choose("Merge project into…");
  const which = dialog("Merge which project?");
  for (const [width, height] of [
    [1440, 900],
    [390, 844],
  ])
    for (const theme of ["light", "dark"]) {
      await page.setViewportSize({ width, height });
      await page.emulateMedia({ colorScheme: theme, reducedMotion: "reduce" });
      await expectNoAxeViolations(page, `which project ${width} ${theme}`);
      await shot(page, `which-project-${width}-${theme}`, { keepFocus: true });
    }
  await which.getByRole("button", { name: "Flashheart" }).click();
  await expect(dialog("Merge Flashheart into…")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(gear()).toBeFocused();
  await choose("Archive project…");
  await dialog("Archive which project?")
    .getByRole("button", { name: "Flashheart" })
    .click();
  await expect(dialog("Archive Flashheart?")).toBeVisible();
  await page.keyboard.press("Escape");
});

test("the open menu is accessible in both themes, wide and narrow", async () => {
  // The wide screens first, so no phone layout has scrolled the board.
  for (const [hash, width, height] of [
    ["#/p/flashheart/board", 1440, 900],
    ["#/ticket/FH-36", 1440, 900],
    ["#/p/flashheart/board", 390, 844],
  ]) {
    for (const theme of ["light", "dark"]) {
      await open(page, hash, { width, height, theme });
      await expect(gear()).toBeVisible();
      const board = page.locator(".board-grid");
      const scrolled = async () =>
        (await board.count()) === 0
          ? 0
          : board.evaluate((element) => element.scrollLeft);
      const before = await scrolled();
      await gear().click();
      const panel = await menu();
      await expect(panel).toBeVisible();
      // Opening the menu leaves the board where it was.
      expect(await scrolled()).toBe(before);
      await panel.getByRole("menuitem", { name: "Theme" }).click();
      const submenu = panel.getByRole("menu", { name: "Theme" });
      // On a phone both menus stay inside the screen.
      for (const part of [panel, submenu]) {
        const box = await part.boundingBox();
        expect(box.x).toBeGreaterThanOrEqual(0);
        expect(box.x + box.width).toBeLessThanOrEqual(width);
      }
      await expectNoAxeViolations(page, `settings ${hash} ${width} ${theme}`);
      const where = hash.startsWith("#/ticket") ? "ticket" : "board";
      await shot(page, `settings-${where}-${width}-${theme}`, {
        keepFocus: true,
      });
      await page.keyboard.press("Escape");
      await page.keyboard.press("Escape");
      expect(await scrolled()).toBe(before);
    }
  }
  await page.emulateMedia({ colorScheme: "light", reducedMotion: "reduce" });
});

test("the menu opens over a ticket panel covering a phone's screen", async () => {
  await open(page, "#/p/flashheart/board?t=FH-36", {
    width: 390,
    height: 844,
  });
  await expect(
    page.getByRole("complementary", { name: "Ticket FH-36" }),
  ).toBeVisible();
  await (await menu()).getByRole("menuitem", { name: "Theme" }).click();
  const radio = (await menu()).getByRole("menuitemradio", { name: "Dark" });
  // The theme's item is what a click there reaches, not the panel.
  await expect(radio).toBeVisible();
  const box = await radio.boundingBox();
  const hit = await page.evaluate(
    ({ x, y }) => document.elementFromPoint(x, y)?.textContent,
    { x: box.x + box.width / 2, y: box.y + box.height / 2 },
  );
  expect(hit).toBe("Dark");
  await page.keyboard.press("Escape");
});

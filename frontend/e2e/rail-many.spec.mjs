import { mkdir, utimes, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { expect, test } from "@playwright/test";

import {
  expectNoAxeViolations,
  launch,
  makeSandbox,
  open,
  shot,
  stopIfRunning,
  waitForManualURL,
} from "./support.mjs";

// The rail with a long list of projects (FH-230): 24 changed in the last 30
// days, which all fit an 800px window, and six older ones in the pop-out.
// Every name is invented.
test.describe.configure({ mode: "serial" });

const recent = [
  "Marlin",
  "Tidepool",
  "Copperfield",
  "Lanternfish",
  "garden-planner",
  "Quartz",
  "Bramble",
  "night-train-timetable",
  "Saffron",
  "Ember",
  "Paperboat",
  "Juniper",
  "weather-station",
  "Cobalt",
  "Thistle",
  "Driftwood",
  "Harbour",
  "Meridian",
  "Pocketbook",
  "Sundial",
  "Fernway",
  "Kestrel",
  "Oriole",
  "Windmill",
];
const older = [
  "Almanac",
  "Birchwood",
  "Cartwheel",
  "Dovetail",
  "Eventide",
  "old-recipe-collection",
];

let sandbox;
let server;
let context;
let page;

async function writeProject(root, name, daysAgo) {
  const dir = join(root, name);
  await mkdir(join(dir, "tickets"), { recursive: true });
  const file = join(dir, "project.yaml");
  await writeFile(file, `name: ${name}\nrepos: []\n`);
  const changed = new Date(Date.now() - daysAgo * 86_400_000);
  for (const path of [file, join(dir, "tickets"), dir])
    await utimes(path, changed, changed);
}

test.beforeAll(async ({ browser }) => {
  sandbox = await makeSandbox();
  sandbox.root = join(sandbox.home, "many");
  for (const [index, name] of recent.entries())
    await writeProject(sandbox.root, name, index + 0.5);
  for (const [index, name] of older.entries())
    await writeProject(sandbox.root, name, 40 + index);
  server = launch(sandbox, ["serve", "--foreground"]);
  const url = await waitForManualURL(server.child, server.output);
  context = await browser.newContext();
  page = await context.newPage();
  await page.goto(url);
  await page.waitForURL((current) => current.pathname === "/");
});

test.afterAll(async () => {
  await context?.close();
  if (server) await stopIfRunning(server.child);
  await sandbox?.cleanup();
});

const rail = () => page.getByRole("navigation", { name: "Projects" });
const row = (name) =>
  rail().getByRole("button", { name: new RegExp(`: ${name}[ ,]`) });
const more = () => rail().getByRole("button", { name: /^Older projects/ });
const wave = () => rail().locator("[data-wave-name]");
const readable = () =>
  wave().evaluateAll((names) =>
    names
      .filter((name) => Number(getComputedStyle(name).opacity) > 0.6)
      .map((name) => name.textContent),
  );
const rowTops = () =>
  rail()
    .locator("[data-rail-row]")
    .evaluateAll((rows) => rows.map((el) => el.getBoundingClientRect().top));

// openTall opens a page in an 800px window and waits for the rail to refit to
// it, every recent project showing, after a shorter window in another test.
async function openTall(hash, theme = "light") {
  await open(page, hash, { width: 1280, height: 800, theme });
  await expect(rail().locator("[data-rail-row]")).toHaveCount(
    recent.length + 2,
  );
}

test("every recent project and the pop-out fit an 800px window", async () => {
  await openTall("#/all/board");
  const rows = rail().locator("[data-rail-row]");
  await expect(rows).toHaveCount(recent.length + 2);
  const boxes = await rows.evaluateAll((list) =>
    list.map((el) => {
      const { top, bottom, height } = el.getBoundingClientRect();
      const button = el.querySelector("button").getBoundingClientRect();
      return { top, bottom, height, button: button.height };
    }),
  );
  expect(boxes[0].top).toBeGreaterThanOrEqual(56);
  expect(boxes.at(-1).bottom).toBeLessThanOrEqual(800);
  for (const box of boxes) {
    expect(box.height).toBeGreaterThanOrEqual(24);
    expect(box.button).toBeCloseTo(box.height, 0);
  }
  const list = rail().locator("ul").first();
  expect(
    await list.evaluate((el) => el.scrollHeight - el.clientHeight),
  ).toBeLessThanOrEqual(0);
});

test("the pop-out sits at the rail's foot, below a gap and a divider", async () => {
  for (const height of [800, 1200, 500]) {
    await open(page, "#/all/board", { width: 1280, height });
    // At 500px the active projects that do not fit are in their own pop-out,
    // straight after the last that does, and the gap is still there.
    const extra = rail().getByRole("button", { name: /more active projects$/ });
    await expect(extra).toHaveCount(height === 500 ? 1 : 0);
    const foot = await more().boundingBox();
    expect(height - (foot.y + foot.height), `${height}`).toBeLessThan(8);
    const list = await rail().locator("ul").first().boundingBox();
    const divider = await rail().locator("[data-older-divider]").boundingBox();
    const last = height === 500 ? await extra.boundingBox() : list;
    if (height === 500) expect(last.y - (list.y + list.height)).toBeLessThan(1);
    expect(divider.y - (last.y + last.height), `${height}`).toBeGreaterThan(29);
    expect(foot.y, `${height}`).toBeGreaterThan(divider.y);
  }
});

test("names push out as the mouse passes, and the rows stay still", async () => {
  await openTall("#/p/Marlin/board");
  // open asks for reduced motion, as every other step wants.
  await page.emulateMedia({ reducedMotion: "no-preference" });
  const before = await rowTops();
  await row("night-train-timetable").hover();
  await expect
    .poll(readable)
    .toEqual([
      "Quartz",
      "Bramble",
      "night-train-timetable",
      "Saffron",
      "Ember",
    ]);
  expect(await rowTops()).toEqual(before);
  // Every readable name is inside the wave.
  await expect
    .poll(() =>
      wave().evaluateAll((names) => {
        const path = names[0].parentElement.querySelector("path");
        return names
          .filter((name) => Number(getComputedStyle(name).opacity) > 0.6)
          .every((name) => {
            const box = name.getBoundingClientRect();
            const middle = box.top + box.height / 2;
            const svg = path.ownerSVGElement.getBoundingClientRect();
            return path.isPointInFill(
              new DOMPoint(box.right - svg.left, middle - svg.top),
            );
          });
      }),
    )
    .toBe(true);
  await shot(page, "rail-wave-1280-light", { keepFocus: true });
  // The wave can be pointed at and clicked.
  const box = await row("night-train-timetable").boundingBox();
  await page.mouse.move(box.x + 90, box.y + box.height / 2, { steps: 8 });
  await page.mouse.click(box.x + 90, box.y + box.height / 2);
  await expect(page).toHaveURL(/night-train-timetable/);
  await page.mouse.move(700, 600);
  await expect(wave()).toHaveCount(0);
});

test("the keyboard gets the names too", async () => {
  await openTall("#/all/board");
  await row("Marlin").focus();
  await page.keyboard.press("ArrowDown");
  await expect(row("Tidepool")).toBeFocused();
  await expect(rail().locator("[data-near]")).toHaveText("Tidepool");
  await page.keyboard.press("End");
  await expect(more()).toBeFocused();
  await expect(rail().locator("[data-near]")).toHaveText("Older projects (6)");
  await page.keyboard.press("Escape");
  await expect(wave()).toHaveCount(0);
});

test("older projects open beside the rail, inside the window, in both themes", async () => {
  for (const theme of ["light", "dark"]) {
    await openTall("#/all/board", theme);
    await more().click();
    const panel = page.locator(
      `[id="${await more().getAttribute("aria-controls")}"]`,
    );
    for (const name of older) await expect(panel).toContainText(name);
    const box = await panel.boundingBox();
    expect(box.y).toBeGreaterThanOrEqual(56);
    expect(box.y + box.height).toBeLessThanOrEqual(800);
    await expect(wave()).toHaveCount(0);
    await shot(page, `rail-older-1280-${theme}`, { keepFocus: true });
    await expectNoAxeViolations(page, `older projects ${theme}`);
    await page.keyboard.press("Escape");
    await expect(more()).toBeFocused();
  }
  await more().click();
  await page.getByRole("button", { name: /^Dovetail DOV, / }).click();
  await expect(page).toHaveURL(/Dovetail/);
  // On screen, it is on the rail; the rest stay away.
  await expect(row("Dovetail")).toHaveAttribute("aria-current", "page");
  await expect(more()).toHaveAttribute("aria-label", "Older projects (5)");
});

test("active projects that do not fit are in a second pop-out", async () => {
  const extra = () =>
    rail().getByRole("button", { name: /^\d+ more active projects/ });
  for (const theme of ["light", "dark"]) {
    await open(page, "#/all/board", { width: 1280, height: 600, theme });
    // The rail has refitted to the window once its pop-out is there.
    await expect(extra()).toBeVisible();
    // Nothing scrolls out of sight, and every project is somewhere.
    const list = rail().locator("ul").first();
    expect(
      await list.evaluate((el) => el.scrollHeight - el.clientHeight),
    ).toBeLessThanOrEqual(0);
    const shown = await list.getByRole("button").count();
    const count = Number.parseInt(await extra().getAttribute("aria-label"), 10);
    expect(shown - 1 + count).toBe(recent.length);
    await extra().click();
    const panel = page.locator(
      `[id="${await extra().getAttribute("aria-controls")}"]`,
    );
    await expect(panel).toContainText("Windmill");
    // The names stay away while it is open.
    expect(await wave().allTextContents()).toEqual([]);
    const box = await panel.boundingBox();
    expect(box.y).toBeGreaterThanOrEqual(56);
    expect(box.y + box.height).toBeLessThanOrEqual(600);
    await shot(page, `rail-more-1280-${theme}`, { keepFocus: true });
    await expectNoAxeViolations(page, `more active projects ${theme}`);
    await page.keyboard.press("Escape");
  }
  // The one chosen takes the last row; a taller window needs no pop-out.
  await extra().click();
  await page.getByRole("button", { name: /^Windmill WIN, / }).click();
  await expect(row("Windmill")).toHaveAttribute("aria-current", "page");
  await page.setViewportSize({ width: 1280, height: 800 });
  await expect(extra()).toHaveCount(0);
});

test("with reduced motion one name shows, still", async () => {
  await openTall("#/all/board", "dark");
  await row("Saffron").hover();
  await expect(wave()).toHaveText(["Saffron"]);
  await shot(page, "rail-name-reduced-1280-dark", { keepFocus: true });
  await expectNoAxeViolations(page, "rail name, reduced motion");
});

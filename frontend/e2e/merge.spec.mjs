import { appendFile, mkdir, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { expect, test } from "@playwright/test";

import {
  card,
  expectNoAxeViolations,
  launch,
  makeSandbox,
  open,
  shot,
  stopIfRunning,
  waitForManualURL,
} from "./support.mjs";

// Merging a project into another from the board (FH-207): Merge into… on a
// project's archive, the target picker, the store's preview with the files
// deleted, a refusal while a session works in the project, a refreshed
// preview when the board changed, then the merge, which opens the target
// with the moved tickets. Tests run in order over one sample board with a
// delta project added.
test.describe.configure({ mode: "serial" });

let sandbox;
let server;
let context;
let page;

const ticket = (id, title, workstream = "") =>
  [
    "---",
    `id: ${id}`,
    "status: backlog",
    "type: feature",
    "project: delta",
    "created: 2026-10-04",
    "priority: low",
    ...(workstream ? [`workstream: ${workstream}`] : []),
    "---",
    "",
    `# ${title}`,
    "",
    "## Description",
    "",
    `${title}.`,
    "",
    "## Acceptance Criteria",
    "",
    "- [ ] Done",
    "",
  ].join("\n");

async function writeTicket(id, slug, title, workstream) {
  const folder = join(sandbox.root, "delta", "tickets", `${id}-${slug}`);
  await mkdir(folder, { recursive: true });
  await writeFile(
    join(folder, `${id}-${slug}.md`),
    ticket(id, title, workstream),
  );
}

// logRun appends a delta session's start or end to delta's event log, as a
// hook would.
async function logRun(kind) {
  const now = new Date();
  const dir = join(sandbox.root, "delta", ".flashheart", "events");
  await mkdir(dir, { recursive: true });
  const event = {
    v: 1,
    ts: now.toISOString(),
    run: "claude:7d1e0000-0000-0000-0000-000000000000",
    agent: "claude",
    kind,
    project: "delta",
    data: kind === "run.start" ? { kind: "session" } : {},
  };
  await appendFile(
    join(dir, `${now.toISOString().slice(0, 10)}.jsonl`),
    `${JSON.stringify(event)}\n`,
  );
}

test.beforeAll(async ({ browser }) => {
  sandbox = await makeSandbox();
  const delta = join(sandbox.root, "delta");
  await mkdir(join(delta, "workstreams"), { recursive: true });
  await writeFile(
    join(delta, "project.yaml"),
    "name: Delta\nkey: DE\nnext_id: 3\nrepos:\n  - /Users/example/src/delta\n",
  );
  await writeTicket("DE-1", "start", "Start the delta board", "board-ui");
  await writeTicket("DE-2", "columns", "Delta columns");
  await writeFile(
    join(delta, "workstreams", "board-ui.md"),
    "---\nslug: board-ui\nstatus: active\npriority: low\ncreated: 2026-10-02\ntickets:\n  - DE-1\ndepends-on-workstreams: []\ntags: []\n---\n\n# Board UI\n\n## Goal\n\nDelta's board.\n",
  );
  await writeFile(join(delta, "notes.txt"), "Scratch notes.\n");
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

const dialog = () => page.getByRole("dialog", { name: "Merge Delta into…" });
const picker = () => dialog().getByRole("combobox", { name: "Merge into" });
const mergeButton = () =>
  dialog().getByRole("button", { name: "Merge into Alpha" });

async function shots(name, widths = [1440, 390]) {
  for (const width of widths)
    for (const theme of ["light", "dark"]) {
      await page.setViewportSize({ width, height: 900 });
      await page.emulateMedia({ colorScheme: theme, reducedMotion: "reduce" });
      await expectNoAxeViolations(page, `${name} ${width} ${theme}`);
      await shot(page, `${name}-${width}-${theme}`, { keepFocus: true });
    }
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.emulateMedia({ colorScheme: "light", reducedMotion: "reduce" });
}

test("the projects archive offers Merge into… for each live project", async () => {
  await open(page, "#/all/archive");
  await page.getByRole("button", { name: "Merge beta into…" }).click();
  const beta = page.getByRole("dialog", { name: "Merge beta into…" });
  await expect(beta).toBeVisible();
  await expect(
    beta.getByRole("combobox", { name: "Merge into" }),
  ).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(beta).toHaveCount(0);
});

test("a live session in the project refuses the merge, with no merge button", async () => {
  await logRun("run.start");
  await open(page, "#/p/delta/archive");
  await page.getByRole("button", { name: "Merge into…" }).click();
  await expect(picker()).toBeFocused();
  const options = await picker().getByRole("option").allTextContents();
  expect(options).toEqual(["Choose a project…", "Alpha (AL)", "beta (BE)"]);
  await picker().selectOption("alpha");
  await expect(dialog()).toContainText("cannot be merged into Alpha now");
  await expect(dialog()).toContainText("is working in delta");
  await expect(mergeButton()).toHaveCount(0);
  await shots("merge-refused");
  await page.keyboard.press("Escape");
  await logRun("run.end");
});

test("the preview shows what moves and the files that will be deleted", async () => {
  await page.getByRole("button", { name: "Merge into…" }).click();
  await picker().selectOption("alpha");
  await expect(dialog()).toContainText("moves 2 tickets and 1 workstream");
  await expect(dialog()).toContainText("AL, DE");
  await expect(dialog()).toContainText("de-board-ui");
  await expect(dialog()).toContainText("/Users/example/src/delta");
  await expect(
    dialog().getByRole("region", { name: "Files that will be deleted" }),
  ).toContainText("notes.txt");
  await expect(mergeButton()).toBeEnabled();
  await shots("merge-preview");
});

test("a board changed since the preview shows a refreshed preview instead of merging", async () => {
  await writeTicket("DE-3", "late", "A late ticket");
  await mergeButton().click();
  await expect(dialog()).toContainText(
    "The board changed since you opened this preview",
  );
  await expect(dialog()).toContainText("moves 3 tickets");
  await expect(
    page.getByRole("dialog", { name: "Merge Delta into…" }),
  ).toBeVisible();
  await shots("merge-stale", [1440]);
});

test("merging opens the target, where the moved tickets render and open", async () => {
  await mergeButton().click();
  await expect(page).toHaveURL(/#\/p\/alpha\/board/);
  await expect(
    page.getByRole("status").filter({ hasText: "Merged Delta into Alpha." }),
  ).toBeVisible();
  await expect(card(page, "Start the delta board")).toBeVisible();
  await expect(card(page, "A late ticket")).toBeVisible();
  const rail = page.getByRole("navigation", { name: "Projects" });
  await expect(rail.getByRole("button", { name: /Delta/ })).toHaveCount(0);
  await shot(page, "merge-target-1440-light");
  await open(page, "#/ticket/DE-1");
  await expect(
    page.getByRole("heading", { name: "Start the delta board" }),
  ).toBeVisible();
  await expect(page.getByRole("main")).toContainText("DE-1");
});

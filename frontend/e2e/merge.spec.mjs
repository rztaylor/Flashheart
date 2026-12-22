import {
  appendFile,
  copyFile,
  mkdir,
  readFile,
  writeFile,
} from "node:fs/promises";
import { join } from "node:path";
import { expect, test } from "@playwright/test";

import {
  card,
  expectNoAxeViolations,
  launch,
  makeSandbox,
  open,
  settingsMenu,
  shot,
  stopIfRunning,
  waitForManualURL,
} from "./support.mjs";

// Merging a project into another from the board (FH-207): from the
// Settings menu (FH-223) or a project's row in the archive, the target
// picker, the store's preview with the files kept, a refusal while a session works in the project, a refreshed
// preview when the board changed, then the merge, which opens the target
// with the moved tickets. Tests run in order over one sample board with a
// delta project added. After the merge, a moved ticket's screenshot opens
// on the target's board and an archived delta ticket restores with its own
// (FH-209).
test.describe.configure({ mode: "serial" });

let sandbox;
let server;
let context;
let page;

const ticket = (id, title, workstream = "", status = "backlog") =>
  [
    "---",
    `id: ${id}`,
    `status: ${status}`,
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

async function writeTicket(
  id,
  slug,
  title,
  workstream,
  { archived = false, status } = {},
) {
  const folder = join(
    sandbox.root,
    "delta",
    ...(archived ? [".archive"] : []),
    "tickets",
    `${id}-${slug}`,
  );
  await mkdir(folder, { recursive: true });
  await writeFile(
    join(folder, `${id}-${slug}.md`),
    ticket(id, title, workstream, status),
  );
  return folder;
}

// attachScreenshot gives a ticket folder the sample board's screenshot,
// captioned caption.
async function attachScreenshot(folder, caption) {
  const file = "20261003T1000-board-desktop.png";
  await mkdir(join(folder, "files"), { recursive: true });
  await copyFile(
    join(sandbox.root, "alpha", "tickets", "AL-2-board-columns", "files", file),
    join(folder, "files", file),
  );
  await writeFile(
    join(folder, "files", "index.yaml"),
    `- file: ${file}\n  caption: ${caption}\n  kind: screenshot\n  run: claude:3f2a9c1e-0000-0000-0000-000000000000\n  added: 2026-10-03T10:00:00Z\n  sha256: placeholder\n`,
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
    "name: Delta\nkey: DE\nnext_id: 3\nrepos:\n  - /Users/example/src/delta\nimage: image.png\n",
  );
  await copyFile(
    join(
      sandbox.root,
      "alpha/tickets/AL-2-board-columns/files/20261003T1000-board-desktop.png",
    ),
    join(delta, "image.png"),
  );
  await attachScreenshot(
    await writeTicket("DE-1", "start", "Start the delta board", "board-ui"),
    "Delta board started",
  );
  await writeTicket("DE-2", "columns", "Delta columns");
  await attachScreenshot(
    await writeTicket("DE-4", "old-export", "Old delta export", "", {
      archived: true,
      status: "review",
    }),
    "Old delta export dialog",
  );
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
// openMerge chooses Merge project into… in the Settings menu (FH-223).
async function openMerge(hash) {
  if (hash) await open(page, hash);
  await (await settingsMenu(page))
    .getByRole("menuitem", { name: "Merge project into…" })
    .click();
}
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
  await openMerge("#/p/delta/board");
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

test("the preview shows what moves and the files kept", async () => {
  await openMerge();
  await picker().selectOption("alpha");
  await expect(dialog()).toContainText(
    "moves 2 tickets and 1 archived ticket and 1 workstream",
  );
  await expect(dialog()).toContainText("AL, DE");
  await expect(dialog()).toContainText("de-board-ui");
  await expect(dialog()).toContainText("/Users/example/src/delta");
  await expect(
    dialog().getByRole("region", { name: "Files kept" }),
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
  // Its other files are kept (FH-222).
  expect(
    await readFile(
      join(sandbox.root, ".flashheart", "merged", "delta", "notes.txt"),
      "utf8",
    ),
  ).toBe("Scratch notes.\n");
  // Alpha had no badge picture, so it took Delta's.
  expect(
    await readFile(join(sandbox.root, "alpha", "project.yaml"), "utf8"),
  ).toContain("image: image.png");
  await shot(page, "merge-target-1440-light");
  await open(page, "#/ticket/DE-1");
  await expect(
    page.getByRole("heading", { name: "Start the delta board" }),
  ).toBeVisible();
  await expect(page.getByRole("main")).toContainText("DE-1");
});

// openScreenshot opens a ticket's panel on alpha's board and its
// screenshot in the lightbox, which shows the image.
async function openScreenshot(id, caption) {
  await open(page, `#/p/alpha/board?t=${id}`);
  const panel = page.getByRole("complementary", { name: `Ticket ${id}` });
  await panel.getByRole("tab", { name: "Attachments 1" }).click();
  await panel.getByRole("button", { name: `Open ${caption}` }).click();
  const lightbox = page.getByRole("dialog", { name: caption });
  const image = lightbox.getByRole("img");
  await expect(image).toBeVisible();
  await expect
    .poll(() => image.evaluate((element) => element.naturalWidth))
    .toBeGreaterThan(0);
  await page.keyboard.press("Escape");
  await expect(lightbox).toHaveCount(0);
}

test("a moved ticket's screenshot opens on the target's board", async () => {
  await openScreenshot("DE-1", "Delta board started");
});

test("an archived ticket of the merged project restores with its screenshot", async () => {
  await open(page, "#/p/alpha/archive");
  const rows = page.getByRole("table", { name: "Archived tickets" });
  await rows.getByRole("button", { name: "Restore DE-4" }).click();
  await expect(
    page
      .getByRole("status")
      .filter({ hasText: "Restored DE-4 to Ready to review." }),
  ).toBeVisible();
  await openScreenshot("DE-4", "Old delta export dialog");
});

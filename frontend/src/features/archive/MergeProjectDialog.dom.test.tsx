import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import type { ProjectSummary } from "../../api/board";
import type { MergePlan } from "../../api/merge";
import { noRuns } from "../../api/runs";
import { MergeProjectDialog } from "./MergeProjectDialog";

const project = (
  name: string,
  key: string,
  keyDerived = false,
): ProjectSummary => ({
  name,
  displayName: name[0]?.toUpperCase() + name.slice(1),
  key,
  keyDerived,
  repos: [],
  counts: { backlog: 0, "up-next": 0, "in-progress": 0, review: 0, done: 0 },
  needsRepair: 0,
  blocked: 0,
  warnings: [],
  lastModified: "",
  workstreams: [],
  archived: 0,
  rejected: 0,
  runs: noRuns,
});

// Most recently active first, as the API lists them; the picker sorts by
// name.
const projects = [
  project("delta", "DE"),
  project("beta", "BE"),
  project("alpha", "AL"),
  project("gamma", "GA", true),
];

const plan = (over: Partial<MergePlan> = {}): MergePlan => ({
  source: "delta",
  target: "alpha",
  sourceDisplayName: "Delta",
  targetDisplayName: "Alpha",
  sourceKey: "DE",
  targetKey: "AL",
  liveTickets: 2,
  archivedTickets: 1,
  tickets: [
    { id: "DE-1", title: "Start", archived: false },
    { id: "DE-2", title: "Next", archived: false },
    { id: "DE-3", title: "Old", archived: true },
  ],
  workstreams: [
    { slug: "board-ui", newSlug: "de-board-ui", title: "Board UI" },
    { slug: "sync", newSlug: "sync", title: "Sync" },
  ],
  repos: ["/Users/example/src/delta"],
  formerKeys: ["DE"],
  keys: ["AL", "DE"],
  image: "image.png",
  kept: ["notes.txt"],
  keptIn: ".flashheart/merged/delta",
  warnings: ['workstream "Board UI" is in both projects'],
  refusals: [],
  token: "t1",
  ...over,
});

type Reply = { status: number; body: unknown };

// server answers requests in order with replies, recording the calls.
function server(...replies: Reply[]) {
  const calls: { url: string; init?: RequestInit }[] = [];
  const fetcher = vi.fn(
    async (input: RequestInfo | URL, init?: RequestInit) => {
      calls.push({ url: String(input), init });
      const reply = replies.shift() ?? { status: 500, body: {} };
      return new Response(JSON.stringify(reply.body), {
        status: reply.status,
      });
    },
  );
  return { fetcher, calls };
}

function setup(...replies: Reply[]) {
  const user = userEvent.setup();
  const { fetcher, calls } = server(...replies);
  const onMerged = vi.fn();
  const onClose = vi.fn();
  render(
    <MergeProjectDialog
      fetcher={fetcher}
      project="delta"
      projects={projects}
      onClose={onClose}
      onMerged={onMerged}
    />,
  );
  const dialog = screen.getByRole("dialog", { name: "Merge Delta into…" });
  const picker = within(dialog).getByRole("combobox", { name: "Merge into" });
  return { user, dialog, picker, calls, onMerged, onClose };
}

// Merging a project from the board (FH-207): choose the target, read the
// store's preview, and merge with its token.
describe("MergeProjectDialog", () => {
  it("lists only the other projects with a key of their own, by name", () => {
    const { picker, dialog } = setup();
    const options = within(picker)
      .getAllByRole("option")
      .map((option) => option.textContent);
    expect(options).toEqual(["Choose a project…", "Alpha (AL)", "Beta (BE)"]);
    expect(
      within(dialog).queryByRole("button", { name: /^Merge into/ }),
    ).toBeNull();
  });

  it("shows the preview, then merges with its token", async () => {
    const { user, dialog, picker, calls, onMerged } = setup(
      { status: 200, body: plan() },
      { status: 200, body: { hash: "", revision: 9, warnings: [] } },
    );
    await user.selectOptions(picker, "alpha");
    await within(dialog).findByText(/moves 2 tickets and 1 archived ticket/);
    expect(calls[0]?.url).toBe("/api/projects/delta/merge?target=alpha");
    for (const text of [
      "Ticket ids stay as they are",
      "AL, DE",
      "board-ui",
      "de-board-ui",
      "/Users/example/src/delta",
      "notes.txt",
      'workstream "Board UI" is in both projects',
    ])
      expect(dialog.textContent).toContain(text);
    const kept = within(dialog).getByRole("region", { name: "Files kept" });
    expect(kept.textContent).toContain("notes.txt");
    expect(kept.textContent).toContain("move to .flashheart/merged/delta");
    expect(dialog.textContent).toContain(
      "Alpha has no badge picture, so it takes",
    );
    await user.click(
      within(dialog).getByRole("button", { name: "Merge into Alpha" }),
    );
    await waitFor(() => expect(onMerged).toHaveBeenCalled());
    expect(calls[1]?.url).toBe("/api/projects/delta/merge");
    expect(calls[1]?.init?.method).toBe("POST");
    expect(JSON.parse(String(calls[1]?.init?.body))).toEqual({
      target: "alpha",
      token: "t1",
    });
    expect(onMerged.mock.calls[0]?.[0]).toMatchObject({ target: "alpha" });
  });

  it("shows why a merge cannot be made, with no merge button", async () => {
    const { user, dialog, picker } = setup({
      status: 200,
      body: plan({
        token: "",
        refusals: [
          {
            reason: "live-session",
            message: "session claude:abc is working in delta",
          },
        ],
      }),
    });
    await user.selectOptions(picker, "alpha");
    await within(dialog).findByText(/session claude:abc is working in delta/);
    expect(dialog.textContent).toContain("cannot be merged");
    expect(
      within(dialog).queryByRole("button", { name: "Merge into Alpha" }),
    ).toBeNull();
    expect(dialog.textContent).not.toContain("notes.txt");
  });

  it("reloads the preview when the board changed, and merges only after", async () => {
    const { user, dialog, picker, calls, onMerged } = setup(
      { status: 200, body: plan() },
      {
        status: 409,
        body: {
          error: { code: "conflict", message: "The board changed." },
          current: { hash: "t2", content: "" },
        },
      },
      { status: 200, body: plan({ liveTickets: 3, token: "t2" }) },
    );
    await user.selectOptions(picker, "alpha");
    const merge = await within(dialog).findByRole("button", {
      name: "Merge into Alpha",
    });
    await user.click(merge);
    await within(dialog).findByText(/changed since you opened this preview/);
    await within(dialog).findByText(/moves 3 tickets/);
    expect(calls).toHaveLength(3);
    expect(onMerged).not.toHaveBeenCalled();
  });

  it("refreshes to the refusal when the merge is refused at the last moment", async () => {
    const { user, dialog, picker, onMerged } = setup(
      { status: 200, body: plan() },
      {
        status: 409,
        body: {
          error: {
            code: "merge_refused",
            message: "The merge cannot be made now: busy",
          },
        },
      },
      {
        status: 200,
        body: plan({
          token: "",
          refusals: [
            {
              reason: "live-session",
              message: "session claude:new is working in delta",
            },
          ],
        }),
      },
    );
    await user.selectOptions(picker, "alpha");
    await user.click(
      await within(dialog).findByRole("button", { name: "Merge into Alpha" }),
    );
    await within(dialog).findByText(/session claude:new is working in delta/);
    expect(
      within(dialog).queryByRole("button", { name: "Merge into Alpha" }),
    ).toBeNull();
    expect(onMerged).not.toHaveBeenCalled();
  });

  it("shows a preview that fails to load with Try again", async () => {
    const { user, dialog, picker } = setup(
      {
        status: 500,
        body: { error: { code: "write_failed", message: "Disk on fire" } },
      },
      { status: 200, body: plan() },
    );
    await user.selectOptions(picker, "alpha");
    await within(dialog).findByText(/Disk on fire/);
    await user.click(within(dialog).getByRole("button", { name: "Try again" }));
    await within(dialog).findByRole("button", { name: "Merge into Alpha" });
  });

  it("shows a merge that fails as an alert and keeps the preview", async () => {
    const { user, dialog, picker, onMerged } = setup(
      { status: 200, body: plan() },
      {
        status: 500,
        body: { error: { code: "write_failed", message: "Disk full" } },
      },
    );
    await user.selectOptions(picker, "alpha");
    await user.click(
      await within(dialog).findByRole("button", { name: "Merge into Alpha" }),
    );
    const alert = await within(dialog).findByRole("alert");
    expect(alert.textContent).toContain("Disk full");
    expect(dialog.textContent).toContain("notes.txt");
    expect(onMerged).not.toHaveBeenCalled();
  });

  it("is used from the keyboard: the picker, then the merge button", async () => {
    const { user, dialog, picker } = setup({ status: 200, body: plan() });
    // The dialog opens on the picker.
    expect(document.activeElement).toBe(picker);
    await user.selectOptions(picker, "alpha");
    const merge = await within(dialog).findByRole("button", {
      name: "Merge into Alpha",
    });
    merge.focus();
    await user.keyboard("{Enter}");
    // The second reply is missing: the server's 500 is an alert.
    await within(dialog).findByRole("alert");
  });

  it("closes on Escape", async () => {
    const { user, onClose } = setup();
    await user.keyboard("{Escape}");
    expect(onClose).toHaveBeenCalled();
  });
});

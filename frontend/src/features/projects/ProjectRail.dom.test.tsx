import { fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { ProjectSummary } from "../../api/board";
import type { OlderAfter, ProjectNames } from "../../api/preferences";
import { noRuns } from "../../api/runs";
import type { Scope } from "../../model/scopes";
import { ProjectRail } from "./ProjectRail";

function project(
  name: string,
  key: string,
  extra: Partial<ProjectSummary> = {},
): ProjectSummary {
  return {
    name,
    displayName: name.charAt(0).toUpperCase() + name.slice(1),
    key,
    keyDerived: false,
    repos: [],
    counts: { backlog: 2, "up-next": 1, "in-progress": 1, review: 0, done: 3 },
    needsRepair: 0,
    blocked: 0,
    warnings: [],
    lastModified: "",
    workstreams: [],
    archived: 0,
    rejected: 0,
    runs: noRuns,
    ...extra,
  };
}

const projects = [
  project("flashheart", "FH", {
    counts: {
      backlog: 10,
      "up-next": 4,
      "in-progress": 3,
      review: 3,
      done: 30,
    },
    blocked: 22,
    // One session asking about four tickets: the badge counts the four
    // cards the Needs you filter shows (FH-186).
    runs: { ...noRuns, needsYou: 1, needsYouShown: 4 },
  }),
  project("gamma", "GAM", { needsRepair: 1 }),
  project("quill", "QUI"),
];

function setup(scope: Scope = { kind: "all" }, names: ProjectNames = "list") {
  const onSelect = vi.fn();
  render(
    <ProjectRail
      projects={projects}
      runs={{ ...noRuns, needsYou: 1, needsYouShown: 4 }}
      scope={scope}
      names={names}
      olderAfter="30d"
      onSelect={onSelect}
    />,
  );
  const rail = screen.getByRole("navigation", { name: "Projects" });
  // All projects and the three projects.
  const badges = within(rail).getAllByRole("button") as [
    HTMLElement,
    HTMLElement,
    HTMLElement,
    HTMLElement,
  ];
  return { rail, badges, onSelect };
}

// The slim rail (FH-150, FH-230): marks only, keeping what needs the user
// on the mark and the rest in its accessible name.
describe("ProjectRail", () => {
  it("is All projects, then a badge per project in the order given", () => {
    const { badges } = setup();
    expect(
      badges.map((badge) => badge.textContent?.replace(/\d/g, "").trim()),
    ).toEqual(["", "FH", "GAM", "QUI"]);
    expect(badges[0].getAttribute("aria-label")).toMatch(
      /^All projects \(3 projects\)/,
    );
  });

  it("shows no names, ticket counts, route bars or in-progress and blocked counts", () => {
    const { rail } = setup();
    expect(rail.textContent).not.toMatch(/Flashheart|Gamma|All projects/);
    expect(rail.textContent).not.toMatch(/in progress|blocked/);
    expect(rail.textContent).not.toContain("50");
    expect(within(rail).queryByRole("img")).toBeNull();
  });

  // A name starts with what the badge shows, the key and then the Needs
  // you count, so a voice user can say it (WCAG 2.5.3, FH-184).
  it("names each badge with the project, its key and its counts, with no slow tooltip under the wave", () => {
    const { badges } = setup();
    const flashheart =
      "FH, 4 need you: Flashheart (flashheart), 50 tickets, 3 in progress, 22 blocked";
    expect(badges[1].getAttribute("aria-label")).toBe(flashheart);
    expect(badges[1].getAttribute("title")).toBeNull();
    expect(badges[2].getAttribute("aria-label")).toBe(
      "GAM: Gamma (gamma), 7 tickets, 1 in progress, 1 needs repair",
    );
    expect(badges[0].getAttribute("aria-label")).toBe(
      "All projects (3 projects): 64 tickets, 5 in progress, 22 blocked, 1 needs repair, 4 need you",
    );
  });

  // The count is what the Needs you filter shows (FH-186), not the runs.
  it("shows a Needs you count only on badges with something that needs the user", () => {
    const { badges } = setup();
    const count = (badge: HTMLElement) =>
      badge.querySelector("[data-mark=needs-you]")?.textContent?.trim();
    expect(count(badges[0])).toBe("4");
    expect(count(badges[1])).toBe("4");
    expect(count(badges[2])).toBeUndefined();
    expect(count(badges[3])).toBeUndefined();
  });

  it("marks only badges with a ticket that needs repair", () => {
    const { badges } = setup();
    const marked = badges.map(
      (badge) => badge.querySelector("[data-mark=repair]") !== null,
    );
    expect(marked).toEqual([true, false, true, false]);
  });

  it("marks the current scope's badge and switches scope from a badge", async () => {
    const user = userEvent.setup();
    const { badges, onSelect } = setup({ kind: "project", project: "gamma" });
    expect(badges.map((badge) => badge.getAttribute("aria-current"))).toEqual([
      null,
      null,
      "page",
      null,
    ]);
    await user.click(badges[3]);
    expect(onSelect).toHaveBeenCalledWith({
      kind: "project",
      project: "quill",
    });
    await user.click(badges[0]);
    expect(onSelect).toHaveBeenCalledWith({ kind: "all" });
  });

  // A project's own image (FH-151) covers its badge, clipped to the
  // badge's shape; the key stays in the name, and the marks
  // stay on top.
  it("shows a project's image on its badge and keeps the key in its name", () => {
    render(
      <ProjectRail
        projects={[
          project("flashheart", "FH", {
            image: "/api/projects/flashheart/image?v=abcd1234",
          }),
          project("gamma", "GAM", {
            needsRepair: 1,
            image: "/api/projects/gamma/image?v=0f0f0f0f",
            runs: { ...noRuns, needsYou: 1, needsYouShown: 1 },
          }),
          project("quill", "QUI"),
        ]}
        runs={noRuns}
        scope={{ kind: "all" }}
        names="list"
        olderAfter="30d"
        onSelect={vi.fn()}
      />,
    );
    const rail = screen.getByRole("navigation", { name: "Projects" });
    const [, flashheart, gamma, quill] = within(rail).getAllByRole("button");
    const image = (badge: HTMLElement) =>
      badge.querySelector<HTMLImageElement>("img[data-badge-image]");
    expect(image(flashheart as HTMLElement)?.getAttribute("src")).toBe(
      "/api/projects/flashheart/image?v=abcd1234",
    );
    expect(image(flashheart as HTMLElement)?.getAttribute("alt")).toBe("");
    expect(flashheart?.textContent?.replace(/\d/g, "").trim()).toBe("");
    expect(flashheart?.getAttribute("aria-label")).toMatch(
      /^FH(, [^:]+)?: Flashheart \(flashheart\), /,
    );
    // The repair hatch and Needs you count sit over the image.
    expect(gamma?.querySelector("[data-mark=repair]")).not.toBeNull();
    expect(
      gamma?.querySelector("[data-mark=needs-you]")?.textContent?.trim(),
    ).toBe("1");
    expect(image(gamma as HTMLElement)).not.toBeNull();
    // A project without one shows its key as before.
    expect(image(quill as HTMLElement)).toBeNull();
    expect(quill?.textContent).toBe("QUI");
    // Decorative images are not announced.
    expect(within(rail).queryByRole("img")).toBeNull();
  });
});

const daysAgo = (days: number) =>
  new Date(Date.now() - days * 86_400_000).toISOString();

// Projects quiet for 30 days wait in a pop-out (FH-230).
describe("ProjectRail's older projects", () => {
  const list = [
    project("fresh", "FR", { lastModified: daysAgo(1) }),
    project("autumn", "AUT", {
      lastModified: daysAgo(70),
      runs: { ...noRuns, needsYouShown: 2 },
    }),
    project("summer", "SUM", { lastModified: daysAgo(150), needsRepair: 1 }),
  ];
  const show = (
    scope: Scope = { kind: "all" },
    projects = list,
    olderAfter: OlderAfter = "30d",
  ) => {
    const onSelect = vi.fn();
    render(
      <ProjectRail
        projects={projects}
        scope={scope}
        names="list"
        olderAfter={olderAfter}
        onSelect={onSelect}
      />,
    );
    return { onSelect, user: userEvent.setup() };
  };

  it("lists them by full name behind one button, and opens the one chosen", async () => {
    const { onSelect, user } = show();
    expect(screen.queryByRole("button", { name: /Autumn/ })).toBeNull();
    const more = screen.getByRole("button", { name: /^Older projects/ });
    await user.click(more);
    expect(screen.getByText("Autumn")).toBeTruthy();
    expect(screen.getByText("Summer")).toBeTruthy();
    await user.click(screen.getByRole("button", { name: /Autumn/ }));
    expect(onSelect).toHaveBeenCalledWith({
      kind: "project",
      project: "autumn",
    });
    expect(more.getAttribute("aria-expanded")).toBe("false");
  });

  it("counts older from the chosen time, and says it (FH-234)", async () => {
    const { user } = show({ kind: "all" }, list, "90d");
    expect(screen.getByRole("button", { name: /Autumn/ })).toBeTruthy();
    await user.click(
      screen.getByRole("button", { name: /^Older projects \(1\)/ }),
    );
    expect(screen.getByText("No changes for 3 months")).toBeTruthy();
  });

  it("says on the button what inside needs the user or repair", () => {
    show();
    const more = screen.getByRole("button", { name: /^Older projects/ });
    expect(more.getAttribute("aria-label")).toBe(
      "Older projects (2), 2 need you, 1 needs repair",
    );
    expect(
      more.querySelector("[data-mark=needs-you]")?.textContent?.trim(),
    ).toBe("2");
    expect(more.querySelector("[data-mark=repair]")).not.toBeNull();
  });

  it("closes on Escape, back on the button", async () => {
    const { user } = show();
    const more = screen.getByRole("button", { name: /^Older projects/ });
    await user.click(more);
    await user.keyboard("{Escape}");
    expect(screen.queryByText("Autumn")).toBeNull();
    expect(document.activeElement).toBe(more);
  });

  it("keeps the project on screen in the rail", () => {
    show({ kind: "project", project: "summer" });
    expect(
      screen
        .getByRole("button", { name: /^SUM: Summer/ })
        .getAttribute("aria-current"),
    ).toBe("page");
    expect(
      screen
        .getByRole("button", { name: /^Older projects/ })
        .getAttribute("aria-label"),
    ).toBe("Older projects (1), 2 need you");
  });

  it("has an icon, not a project's colour, on the button", () => {
    show();
    const more = screen.getByRole("button", { name: /^Older projects/ });
    expect(more.querySelector("[data-icon=history]")).not.toBeNull();
    expect(more.querySelector("[style*='--fh-project']")).toBeNull();
  });

  it("has no button when nothing is older", () => {
    show({ kind: "all" }, list.slice(0, 1));
    expect(screen.queryByRole("button", { name: /^Older/ })).toBeNull();
  });
});

// Active projects that do not fit the window (FH-230). The rail is 300px
// tall here.
describe("ProjectRail's active projects that do not fit", () => {
  beforeEach(() => {
    vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockReturnValue(300);
  });
  afterEach(() => vi.restoreAllMocks());
  const many = Array.from({ length: 20 }, (_, index) =>
    project(`p${index}`, `P${index}`, {
      lastModified: daysAgo(1),
      runs: index === 19 ? { ...noRuns, needsYouShown: 3 } : noRuns,
    }),
  );
  const show = (scope: Scope = { kind: "all" }) => {
    const onSelect = vi.fn();
    render(
      <ProjectRail
        projects={many}
        scope={scope}
        names="list"
        olderAfter="30d"
        onSelect={onSelect}
      />,
    );
    return { onSelect, user: userEvent.setup() };
  };
  const more = () =>
    screen.getByRole("button", { name: /more active projects/ });

  it("puts the least recently active behind a button that counts them and what needs the user", async () => {
    const { onSelect, user } = show();
    const marks = screen.getAllByRole("button", { name: /^P\d+: P\d+ \(/ });
    const left = 20 - marks.length;
    expect(left).toBeGreaterThan(1);
    expect(more().getAttribute("aria-label")).toBe(
      `${left} more active projects, 3 need you`,
    );
    await user.click(more());
    await user.click(screen.getByRole("button", { name: /^P19/ }));
    expect(onSelect).toHaveBeenCalledWith({ kind: "project", project: "p19" });
  });

  it("keeps the project on screen on the rail", () => {
    show({ kind: "project", project: "p19" });
    expect(
      screen
        .getByRole("button", { name: /^P19, 3 need you: P19 \(/ })
        .getAttribute("aria-current"),
    ).toBe("page");
    expect(more().getAttribute("aria-label")).not.toMatch(/need you/);
  });
});

// The slide-out list (FH-232): the rail made wider, with every name.
describe("ProjectRail's slide-out list", () => {
  const list = [
    ...projects,
    project("autumn", "AUT", {
      lastModified: daysAgo(70),
      image: "/api/projects/autumn/image?v=1",
    }),
  ];
  const show = (scope: Scope = { kind: "all" }) => {
    const onSelect = vi.fn();
    const rail = (at: Scope) => (
      <>
        <ProjectRail
          projects={list}
          scope={at}
          names="list"
          olderAfter="30d"
          onSelect={onSelect}
        />
        <input aria-label="Elsewhere" />
      </>
    );
    const view = render(rail(scope));
    return {
      onSelect,
      user: userEvent.setup(),
      go: (at: Scope) => view.rerender(rail(at)),
    };
  };
  const names = () =>
    [...document.querySelectorAll("[data-list-name]")].map(
      (name) => name.textContent,
    );
  const all = ["All projects", "Flashheart", "Gamma", "Quill"];
  const opened = () =>
    vi.waitFor(() => expect(names()).toEqual([...all, "Older projects (1)"]));
  const closed = () => vi.waitFor(() => expect(names()).toEqual([]));
  const badge = (name: RegExp) => screen.getByRole("button", { name });
  const filter = () =>
    screen.getByRole("searchbox", { name: "Filter projects" });

  it("opens with every name when the mouse rests on it, and closes when it leaves", async () => {
    const { user } = show();
    expect(names()).toEqual([]);
    await user.hover(badge(/^GAM/));
    await opened();
    await user.unhover(badge(/^GAM/));
    await closed();
  });

  it("does not open for a finger", async () => {
    show();
    fireEvent.pointerOver(badge(/^GAM/), { pointerType: "touch" });
    await new Promise((done) => setTimeout(done, 250));
    expect(names()).toEqual([]);
  });

  it("closes when a project is chosen, until the mouse reaches another", async () => {
    const { user, onSelect } = show();
    await user.hover(badge(/^GAM/));
    await opened();
    await user.click(badge(/^GAM/));
    expect(onSelect).toHaveBeenCalledWith({
      kind: "project",
      project: "gamma",
    });
    expect(names()).toEqual([]);
    await user.hover(badge(/^QUI/));
    await opened();
  });

  it("opens for the keyboard, moves with the arrow keys and closes on Escape", async () => {
    const { user } = show();
    await user.tab();
    await opened();
    await user.keyboard("{ArrowDown}");
    expect(document.activeElement).toBe(badge(/^FH/));
    await user.keyboard("{Escape}");
    expect(names()).toEqual([]);
    expect(document.activeElement).toBe(badge(/^FH/));
    await user.keyboard("{End}");
    await opened();
    expect(document.activeElement).toBe(badge(/^Older projects/));
  });

  it("filters every project as you type, older ones too, and Enter opens the first", async () => {
    const { user, onSelect, go } = show();
    await user.hover(badge(/^GAM/));
    await opened();
    expect(document.activeElement).toBe(document.body);
    await user.keyboard("u");
    expect(document.activeElement).toBe(filter());
    expect(names()).toEqual(["All projects", "Quill", "AutumnAUT"]);
    await user.keyboard("t");
    expect(names()).toEqual(["All projects", "AutumnAUT"]);
    // The words being typed keep it open without the mouse.
    await user.unhover(badge(/^AUT/));
    await new Promise((done) => setTimeout(done, 250));
    expect(names()).toEqual(["All projects", "AutumnAUT"]);
    await user.keyboard("{Enter}");
    expect(onSelect).toHaveBeenCalledWith({
      kind: "project",
      project: "autumn",
    });
    expect(names()).toEqual([]);
    // The keyboard goes on from the project chosen.
    go({ kind: "project", project: "autumn" });
    expect(document.activeElement).toBe(badge(/^AUT/));
    expect(names()).toEqual([]);
  });

  it("says when nothing matches, and Escape leaves the filter", async () => {
    const { user, onSelect } = show();
    await user.tab();
    await opened();
    await user.keyboard("zz{Enter}");
    expect(screen.getByText("No project matches")).toBeTruthy();
    expect(onSelect).not.toHaveBeenCalled();
    await user.keyboard("{Escape}");
    expect(names()).toEqual([]);
    expect(document.activeElement).toBe(badge(/^All projects/));
    await user.keyboard("{ArrowDown}");
    await opened();
  });

  it("never takes the keyboard from another field", async () => {
    const { user } = show();
    const elsewhere = screen.getByRole("textbox", { name: "Elsewhere" });
    await user.click(elsewhere);
    await user.hover(badge(/^GAM/));
    await opened();
    await user.keyboard("gam");
    expect(document.activeElement).toBe(elsewhere);
    expect((elsewhere as HTMLInputElement).value).toBe("gam");
    expect(names()).toEqual([...all, "Older projects (1)"]);
    // Escape puts the list away and still reaches what has the keyboard.
    const heard = vi.fn();
    elsewhere.addEventListener("keydown", (event) =>
      heard(event.defaultPrevented),
    );
    await user.keyboard("{Escape}");
    expect(names()).toEqual([]);
    expect(heard).toHaveBeenCalledWith(false);
  });

  it("stays open beside an open pop-out", async () => {
    const { user, onSelect } = show();
    await user.hover(badge(/^GAM/));
    await opened();
    await user.click(badge(/^Older projects/));
    await user.unhover(badge(/^Older projects/));
    await new Promise((done) => setTimeout(done, 250));
    expect(names()).toContain("Gamma");
    await user.click(badge(/Autumn/));
    expect(onSelect).toHaveBeenCalledWith({
      kind: "project",
      project: "autumn",
    });
    await closed();
  });
});

// Full names beside the rail (FH-230): a wave of them, or one label with
// reduced motion. Rows are 30px tall and 36px wide here.
describe("ProjectRail's name wave", () => {
  const motion = (reduced: boolean) =>
    vi.stubGlobal(
      "matchMedia",
      vi.fn((query: string) => ({
        matches: reduced && query.includes("reduced-motion"),
        addEventListener: vi.fn(),
        removeEventListener: vi.fn(),
      })),
    );
  beforeEach(() => {
    vi.spyOn(Element.prototype, "getBoundingClientRect").mockImplementation(
      function (this: Element) {
        const row = this.closest("[data-rail-row]");
        const index = row
          ? [...document.querySelectorAll("[data-rail-row]")].indexOf(row)
          : -1;
        return index < 0
          ? new DOMRect(0, 0, 36, 600)
          : new DOMRect(0, index * 30, 36, 30);
      },
    );
  });
  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });
  const names = () =>
    [...document.querySelectorAll<HTMLElement>("[data-wave-name]")].map(
      (label) => label.textContent,
    );
  const near = () =>
    document.querySelector("[data-wave-name][data-near]")?.textContent;

  it("shows names as the mouse passes, the nearest marked, and none of the Needs you wording", () => {
    motion(false);
    const { rail } = setup({ kind: "all" }, "wave");
    expect(names()).toEqual([]);
    fireEvent.pointerMove(rail, { clientX: 10, clientY: 45 });
    expect(names()).toContain("Flashheart");
    expect(names()).toContain("Gamma");
    expect(near()).toBe("Flashheart");
    expect(names().join(" ")).not.toMatch(/need/);
    fireEvent.pointerMove(rail, { clientX: 10, clientY: 75 });
    expect(near()).toBe("Gamma");
  });

  it("shows one name, still, with reduced motion", () => {
    motion(true);
    const { rail } = setup({ kind: "all" }, "wave");
    fireEvent.pointerMove(rail, { clientX: 10, clientY: 45 });
    expect(names()).toEqual(["Flashheart"]);
    fireEvent.pointerLeave(rail);
    expect(names()).toEqual([]);
  });

  it("hides the names on Escape until the mouse moves again", () => {
    motion(true);
    const { rail } = setup({ kind: "all" }, "wave");
    fireEvent.pointerMove(rail, { clientX: 10, clientY: 45 });
    fireEvent.keyDown(document.body, { key: "Escape" });
    expect(names()).toEqual([]);
    fireEvent.pointerMove(rail, { clientX: 10, clientY: 50 });
    expect(names()).toEqual(["Flashheart"]);
  });

  it("does not open for a finger", () => {
    motion(true);
    const { rail } = setup({ kind: "all" }, "wave");
    fireEvent.pointerMove(rail, {
      clientX: 10,
      clientY: 45,
      pointerType: "touch",
    });
    expect(names()).toEqual([]);
  });

  it("moves between rows with the arrow keys, Home and End, naming the one focused", async () => {
    motion(true);
    const user = userEvent.setup();
    const { badges } = setup({ kind: "all" }, "wave");
    await user.tab();
    expect(document.activeElement).toBe(badges[0]);
    expect(names()).toEqual(["All projects"]);
    await user.keyboard("{ArrowDown}");
    expect(document.activeElement).toBe(badges[1]);
    expect(names()).toEqual(["Flashheart"]);
    await user.keyboard("{End}");
    expect(document.activeElement).toBe(badges[3]);
    await user.keyboard("{Home}{ArrowUp}");
    expect(document.activeElement).toBe(badges[0]);
  });
});

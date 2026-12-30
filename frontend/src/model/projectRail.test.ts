import { describe, expect, it } from "vitest";

import {
  fitProjects,
  matchProjects,
  PROJECT_COLOURS,
  projectColours,
  railCapacity,
  splitProjects,
} from "./projectRail";

const now = new Date("2026-12-30T12:00:00Z");
const daysAgo = (days: number) =>
  new Date(now.getTime() - days * 86_400_000).toISOString();
const project = (name: string, days: number) => ({
  name,
  lastModified: daysAgo(days),
});

// The rail keeps what was active in the chosen time (FH-230, FH-234).
describe("splitProjects", () => {
  const projects = [
    project("today", 0),
    project("edge", 29.99),
    project("month", 30),
    project("autumn", 80),
  ];
  const names = (list: { name: string }[]) => list.map((item) => item.name);

  it("puts projects active in the last 30 days in the rail, in order, and the rest in older", () => {
    const { recent, older } = splitProjects(projects, undefined, "30d", now);
    expect(names(recent)).toEqual(["today", "edge"]);
    expect(names(older)).toEqual(["month", "autumn"]);
  });

  it.each([
    ["7d", ["today"]],
    ["14d", ["today", "week"]],
    ["30d", ["today", "week", "weeks"]],
    ["90d", ["today", "week", "weeks", "months"]],
    ["365d", ["today", "week", "weeks", "months", "seasons"]],
  ] as const)("keeps those active in the last %s", (after, kept) => {
    const { recent } = splitProjects(
      [
        project("today", 0),
        project("week", 7),
        project("weeks", 14),
        project("months", 30),
        project("seasons", 90),
        project("year", 365),
      ],
      undefined,
      after,
      now,
    );
    expect(names(recent)).toEqual(kept);
  });

  it("keeps the project on screen in the rail however old it is", () => {
    const { recent, older } = splitProjects(projects, "autumn", "30d", now);
    expect(names(recent)).toEqual(["today", "edge", "autumn"]);
    expect(names(older)).toEqual(["month"]);
  });

  it("keeps a project whose time is not known in the rail", () => {
    const { recent } = splitProjects(
      [{ name: "new", lastModified: "" }],
      undefined,
      "30d",
      now,
    );
    expect(names(recent)).toEqual(["new"]);
  });
});

describe("projectColours", () => {
  const names = Array.from({ length: PROJECT_COLOURS }, (_, i) => `p-${i}`);

  it("gives every project its own colour while there are enough", () => {
    const colours = projectColours(names);
    expect(new Set(colours.values()).size).toBe(PROJECT_COLOURS);
    for (const colour of colours.values()) {
      expect(colour).toBeGreaterThanOrEqual(0);
      expect(colour).toBeLessThan(PROJECT_COLOURS);
    }
  });

  it("does not depend on the order, which changes with activity", () => {
    expect([...projectColours([...names].reverse())].sort()).toEqual(
      [...projectColours(names)].sort(),
    );
  });

  it("shares colours evenly once there are more projects than colours", () => {
    const many = Array.from({ length: PROJECT_COLOURS * 2 }, (_, i) => `q${i}`);
    const uses = new Map<number, number>();
    for (const colour of projectColours(many).values())
      uses.set(colour, (uses.get(colour) ?? 0) + 1);
    expect([...uses.values()].every((count) => count === 2)).toBe(true);
  });
});

// Active projects that do not fit go into a second pop-out (FH-230).
describe("fitProjects", () => {
  const list = ["a", "b", "c", "d", "e"].map((name) => ({ name }));
  const names = (items: { name: string }[]) =>
    items.map((item) => item.name).join("");

  it("shows them all, with nothing extra, when they fit", () => {
    const { shown, extra } = fitProjects(list, 5, undefined);
    expect(names(shown)).toBe("abcde");
    expect(extra).toEqual([]);
  });

  it("gives one row to the pop-out, so it never holds a single project", () => {
    const { shown, extra } = fitProjects(list, 4, undefined);
    expect(names(shown)).toBe("abc");
    expect(names(extra)).toBe("de");
  });

  it("keeps the project on screen in the last row that fits", () => {
    const { shown, extra } = fitProjects(list, 4, "e");
    expect(names(shown)).toBe("abe");
    expect(names(extra)).toBe("cd");
  });

  it("keeps a few rows however short the window; the list then scrolls", () => {
    expect(names(fitProjects(list, 0, undefined).shown)).toBe("ab");
  });
});

describe("railCapacity", () => {
  it("counts rows at their smallest, less what is always there", () => {
    const without = railCapacity(744, false);
    expect(without).toBeGreaterThan(railCapacity(744, true));
    expect(railCapacity(744 + 28, true)).toBe(railCapacity(744, true) + 1);
  });

  it("is unlimited until the rail has been measured", () => {
    expect(railCapacity(undefined, true)).toBe(Number.POSITIVE_INFINITY);
  });
});

// Typing in the slide-out list filters every project (FH-232).
describe("matchProjects", () => {
  const list = [
    { name: "tidepool", displayName: "Tidepool", key: "TID" },
    { name: "old-harbour", displayName: "Old Harbour", key: "OLD" },
    { name: "harbour", displayName: "Harbour", key: "HAR" },
    { name: "atlas", displayName: "Star Chart", key: "SC" },
  ];
  const found = (query: string) =>
    matchProjects(list, query).map((project) => project.key);

  it("finds names, folder names and keys, whatever their case", () => {
    expect(found("chart")).toEqual(["SC"]);
    expect(found("ATLAS")).toEqual(["SC"]);
    expect(found(" tid ")).toEqual(["TID"]);
    expect(found("zebra")).toEqual([]);
  });

  it("puts keys and names that start with it first, each in the order given", () => {
    expect(found("har")).toEqual(["HAR", "OLD", "SC"]);
    expect(found("o")).toEqual(["OLD", "TID", "HAR"]);
  });

  it("keeps them all for an empty query", () => {
    expect(found(" ")).toEqual(["TID", "OLD", "HAR", "SC"]);
  });
});

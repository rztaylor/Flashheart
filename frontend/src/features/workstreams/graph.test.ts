import { describe, expect, it } from "vitest";

import { layoutGraph, moveFree } from "./graph";

const t = (id: string, ...dependsOn: string[]) => ({ id, dependsOn });

const at = (layout: ReturnType<typeof layoutGraph>, id: string) => {
  const station = layout.stations.find((item) => item.id === id);
  return station ? [station.layer, station.lane] : undefined;
};

describe("layoutGraph", () => {
  it("draws a chain of dependencies as one straight line", () => {
    const layout = layoutGraph([t("A"), t("B", "A"), t("C", "B")]);
    expect(layout.stations.map((s) => [s.id, s.layer, s.lane])).toEqual([
      ["A", 0, 0],
      ["B", 1, 0],
      ["C", 2, 0],
    ]);
    expect(layout.edges.map((e) => [e.from, e.to, e.route])).toEqual([
      ["A", "B", "straight"],
      ["B", "C", "straight"],
    ]);
    expect(layout.free).toEqual([]);
    expect([layout.layers, layout.lanes]).toEqual([3, 1]);
  });

  it("branches independent work onto parallel tracks", () => {
    // B and C both need A, and nothing else orders them.
    const layout = layoutGraph([t("A"), t("B", "A"), t("C", "A")]);
    expect(at(layout, "B")).toEqual([1, 0]);
    expect(at(layout, "C")).toEqual([1, 1]);
    expect(
      layout.edges.find((e) => e.from === "A" && e.to === "C")?.route,
    ).toBe("branch");
  });

  it("merges every track a ticket depends on into it", () => {
    // D depends on both B and C, which run in parallel after A.
    const layout = layoutGraph([
      t("A"),
      t("B", "A"),
      t("C", "A"),
      t("D", "B", "C"),
    ]);
    expect(at(layout, "D")).toEqual([2, 0]);
    expect(
      layout.edges.filter((e) => e.to === "D").map((e) => [e.from, e.route]),
    ).toEqual([
      ["B", "straight"],
      ["C", "merge"],
    ]);
  });

  it("keeps the trunk on the top track when tracks join", () => {
    // D needs C and B equally late; the top track (B's) carries on.
    const layout = layoutGraph([
      t("A"),
      t("B", "A"),
      t("C", "A"),
      t("D", "C", "B"),
      t("E", "D"),
    ]);
    expect(at(layout, "D")).toEqual([2, 0]);
    expect(at(layout, "E")).toEqual([3, 0]);
  });

  it("places a ticket after the longest chain it depends on", () => {
    // D needs A directly and C, which comes after B after A.
    const layout = layoutGraph([
      t("A"),
      t("B", "A"),
      t("C", "B"),
      t("D", "A", "C"),
    ]);
    expect(at(layout, "D")).toEqual([3, 0]);
  });

  it("draws no link that a longer chain on the line already implies", () => {
    // D needs A, but also C, which needs B, which needs A: the track from
    // A through B and C already says D waits for A (FH-200).
    const layout = layoutGraph([
      t("A"),
      t("B", "A"),
      t("C", "B"),
      t("D", "A", "C"),
    ]);
    expect(layout.edges.map((e) => [e.from, e.to])).toEqual([
      ["A", "B"],
      ["B", "C"],
      ["C", "D"],
    ]);
    expect(layout.lanes).toBe(1);
  });

  it("detours a long link around stations on both tracks", () => {
    // D needs C and X; X's own track is busy with Y and Z, and C's with A
    // and B, so the link from X runs on a free track.
    const layout = layoutGraph([
      t("A"),
      t("X"),
      t("B", "A"),
      t("Y", "X"),
      t("C", "B"),
      t("Z", "Y"),
      t("D", "C", "X"),
    ]);
    const skip = layout.edges.find((e) => e.from === "X" && e.to === "D");
    expect([skip?.route, skip?.via]).toEqual(["detour", 2]);
    expect(layout.lanes).toBe(3);
  });

  it("keeps detours between different stations on separate tracks", () => {
    // Two parallel chains, each ending at a station that also needs the
    // other chain's first: both links need a detour, and sharing a track
    // would make A look linked to D and P to S (FH-200).
    const layout = layoutGraph([
      t("A"),
      t("P"),
      t("B", "A"),
      t("Q", "P"),
      t("C", "B"),
      t("R", "Q"),
      t("D", "C", "P"),
      t("S", "R", "A"),
    ]);
    const via = (from: string) =>
      layout.edges.find((e) => e.from === from && e.route === "detour")?.via;
    expect(via("P")).toBe(2);
    expect(via("A")).toBe(3);
    expect(layout.lanes).toBe(4);
  });

  it("starts unrelated chains on their own tracks", () => {
    const layout = layoutGraph([t("A"), t("B", "A"), t("X"), t("Y", "X")]);
    expect(at(layout, "A")).toEqual([0, 0]);
    expect(at(layout, "X")).toEqual([0, 1]);
    expect(at(layout, "Y")).toEqual([1, 1]);
  });

  it("leaves tickets with no dependencies on the line as free stations", () => {
    const layout = layoutGraph([t("A"), t("F"), t("B", "A"), t("G", "Z")]);
    expect(layout.stations.map((s) => s.id)).toEqual(["A", "B"]);
    // G depends only on Z, which is not on this line.
    expect(layout.free).toEqual(["F", "G"]);
  });

  it("survives a dependency cycle and a repeated id", () => {
    const layout = layoutGraph([t("A", "B"), t("B", "A"), t("A")]);
    expect(layout.stations).toHaveLength(2);
    expect(layout.edges).toHaveLength(1);
    expect(layout.free).toEqual([]);
  });
});

describe("moveFree", () => {
  it("moves an independent ticket among the others, leaving linked ones in place", () => {
    // B and D are on the graph; A, C and E are independent.
    expect(moveFree(["A", "B", "C", "D", "E"], ["A", "C", "E"], 2, 0)).toEqual([
      "E",
      "B",
      "A",
      "D",
      "C",
    ]);
    expect(moveFree(["A", "B", "C"], ["A", "C"], 0, 1)).toEqual([
      "C",
      "B",
      "A",
    ]);
  });
});

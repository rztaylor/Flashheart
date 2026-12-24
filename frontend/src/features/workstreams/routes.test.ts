import { describe, expect, it } from "vitest";

import { type Link, routeLinks } from "./routes";

const links = (...pairs: [number, number][]): Link[] =>
  pairs.map(([from, to]) => ({ from, to }));

describe("routeLinks", () => {
  it("detours a long link around stations on both rows", () => {
    // A→B→C→D on the top row, X→Y→Z below it, and X→D: X's own row is busy
    // with Y and Z, and D's with B and C, so the link runs on a free row.
    const [A, B, C, D, X, Y, Z] = [0, 1, 2, 3, 4, 5, 6];
    const { ways, rows } = routeLinks(
      [0, 1, 2, 3, 0, 1, 2],
      [0, 0, 0, 0, 1, 1, 1],
      links([A, B], [B, C], [C, D], [X, Y], [Y, Z], [X, D]),
    );
    expect(ways[5]).toEqual({ route: "detour", via: 2 });
    expect(rows).toBe(3);
  });

  it("keeps detours between different stations on separate rows", () => {
    // Two parallel chains, each ending at a station that also needs the
    // other chain's first: sharing a row would make A look linked to D and
    // P to S (FH-200).
    const [A, B, C, D, P, Q, R, S] = [0, 1, 2, 3, 4, 5, 6, 7];
    const { ways, rows } = routeLinks(
      [0, 1, 2, 3, 0, 1, 2, 3],
      [0, 0, 0, 0, 1, 1, 1, 1],
      links([A, B], [B, C], [C, D], [P, D], [P, Q], [Q, R], [R, S], [A, S]),
    );
    expect([ways[3], ways[7]]).toEqual([
      { route: "detour", via: 2 },
      { route: "detour", via: 3 },
    ]);
    expect(rows).toBe(4);
  });

  it("takes the free row nearest a detour's ends", () => {
    // The link from the first to the last station on row 2 has to leave it:
    // rows 0, 1 and 3 are free on the way, and 1 is the topmost of the near.
    const { ways } = routeLinks(
      [0, 0, 1, 2, 3, 0],
      [0, 2, 2, 2, 2, 3],
      links([1, 2], [2, 3], [3, 4], [1, 4]),
    );
    expect(ways[3]).toEqual({ route: "detour", via: 1 });
  });

  it("costs rows that make tracks cross more than rows that do not", () => {
    // 0→2 and 1→3, side by side or swapping rows.
    const pair = links([0, 2], [1, 3]);
    const apart = routeLinks([0, 0, 1, 1], [0, 1, 0, 1], pair);
    const swapped = routeLinks([0, 0, 1, 1], [0, 1, 1, 0], pair);
    expect(swapped.cost).toBeGreaterThan(apart.cost);
  });
});

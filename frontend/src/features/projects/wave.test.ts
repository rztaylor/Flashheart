import { describe, expect, it } from "vitest";

import { crest, crestWidth, nearestRow, outline, spread } from "./wave";

// The name wave's shape (FH-230): one crest beside the pointer that dies
// away over a few rows.
describe("the name wave's shape", () => {
  it("is full at the pointer and nothing at its reach, the same both ways", () => {
    expect(spread(0, 100)).toBe(1);
    expect(spread(100, 100)).toBe(0);
    expect(spread(400, 100)).toBe(0);
    expect(spread(30, 100)).toBeCloseTo(spread(-30, 100));
    expect(crest(0, 100)).toBe(1);
    expect(crest(100, 100)).toBe(0);
  });

  it("is wide enough at every readable row for that row's name", () => {
    const rows = [
      { distance: -28, width: 60 },
      { distance: 0, width: 90 },
      { distance: 28, width: 190 },
      { distance: 56, width: 120 },
    ];
    const reach = 28 * 4.4;
    const width = crestWidth(rows, reach);
    // The long neighbour, not the pointed row, sets the width here.
    expect(width * crest(28, reach)).toBeGreaterThan(190 * 0.9);
    expect(width * crest(0, reach)).toBeGreaterThan(90);
  });

  it("finds the nearest row, and none well away from every row", () => {
    expect(nearestRow([10, 40, 70], 44)).toBe(1);
    expect(nearestRow([10, 40, 70], -5)).toBe(0);
    expect(nearestRow([10, 40, 70], 300)).toBe(-1);
    expect(nearestRow([], 10)).toBe(-1);
  });

  it("never draws above or below the rail", () => {
    const ys = [...outline(10, 120, 200, 36, 600).matchAll(/[ML]\S+ (\S+)/g)];
    const values = ys.map((match) => Number.parseFloat(match[1] ?? ""));
    expect(Math.min(...values)).toBe(0);
    const low = [
      ...outline(590, 120, 200, 36, 600).matchAll(/[ML]\S+ (\S+)/g),
    ].map((match) => Number.parseFloat(match[1] ?? ""));
    expect(Math.max(...low)).toBe(600);
  });
});

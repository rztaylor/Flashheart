// routeTracks draws a laid-out railway graph (graph.ts) as track (VIEW-4,
// ui-layout.md §4, FH-200). Every track that changes rows in the gap
// between two columns gets its own vertical lane there, and the gap widens
// to fit them. Tracks touch only where they leave or enter the same
// station; anywhere else one crosses another, the crossing is a bridge.
// Lanes in a gap are ordered so that no track ends on another unrelated
// one and as few cross as possible; where two tracks swap rows in the same
// gap, one steps across the other at half height (a dogleg). Pure: no
// React, no DOM.

import type { Edge, Layout } from "./graph";

// Geometry in pixels: a column is a station's width (w-44), a row is one
// station tall with room above the mark for its pill, and lanes in a gap
// sit CHANNEL apart.
export const LAYER = 176;
export const LANE = 172;
export const MARK = 46;
export const BEND = 12;
export const CHANNEL = 20;

type Point = [number, number];

export interface Piece {
  d: string;
  // offset keeps the dashes of suspended track in step where pieces lie
  // on the same line: it follows where the piece starts.
  offset: number;
}

export interface Route {
  edge: Edge;
  // points is the track's path with square corners, from the dependency's
  // mark to the ticket's; pieces draw it with rounded ones.
  points: Point[];
  pieces: Piece[];
}

// A bridge is where a vertical stretch of the edges named (from>to)
// crosses another track, which is cut either side of it.
export interface Bridge {
  x: number;
  y: number;
  edges: string[];
}

// A cut is where the track beneath one or more bridges is taken away:
// bridges side by side in neighbouring lanes share one cut, so the track
// beneath passes under them once rather than being chopped into dashes.
export interface Cut {
  y: number;
  x1: number;
  x2: number;
}

export interface Tracks {
  columns: number[];
  width: number;
  height: number;
  routes: Route[];
  bridges: Bridge[];
  cuts: Cut[];
}

interface Turn {
  edge: number;
  gap: number;
  a: number;
  b: number;
}

// A bundle is the tracks turning together in one gap: same rows, and the
// same station at one end, so they lie on top of each other anyway.
interface Bundle {
  a: number;
  b: number;
  edges: number[];
  froms: Set<string>;
  tos: Set<string>;
}

// A slot is one lane in a gap: a bundle's whole turn, or one half of a
// dogleg ("L" leaves row a, "R" reaches row b).
type Slot = { bundle: number; part: "S" | "L" | "R" };

const rowY = (row: number) => row * LANE + MARK;

export function routeTracks(layout: Layout): Tracks {
  const at = new Map(layout.stations.map((s) => [s.id, s]));
  const gaps = Math.max(0, layout.layers - 1);
  const turns: Turn[][] = Array.from({ length: gaps }, () => []);
  const passes: number[][] = Array.from({ length: gaps }, () => []);
  const edgeTurns: Turn[][] = layout.edges.map(() => []);

  layout.edges.forEach((edge, index) => {
    const from = at.get(edge.from);
    const to = at.get(edge.to);
    if (!from || !to) return;
    const [ls, lt, source, target] = [from.layer, to.layer, from.lane, to.lane];
    const turn = (gap: number, a: number, b: number) => {
      const item = { edge: index, gap, a, b };
      turns[gap]?.push(item);
      edgeTurns[index]?.push(item);
    };
    const pass = (row: number, first: number, last: number) => {
      for (let gap = first; gap <= last; gap++) passes[gap]?.push(row);
    };
    switch (edge.route) {
      case "straight":
        pass(source, ls, lt - 1);
        break;
      case "branch":
        turn(ls, source, target);
        pass(target, ls + 1, lt - 1);
        break;
      case "merge":
        pass(source, ls, lt - 2);
        turn(lt - 1, source, target);
        break;
      case "detour": {
        const via = edge.via ?? 0;
        turn(ls, source, via);
        pass(via, ls + 1, lt - 2);
        turn(lt - 1, via, target);
        break;
      }
    }
  });

  // Order each gap's lanes, then place the columns around them.
  const plans = turns.map((list, gap) =>
    planGap(list, passes[gap] ?? [], layout.edges),
  );
  const columns: number[] = [];
  let x = 0;
  for (let layer = 0; layer < layout.layers; layer++) {
    columns.push(x);
    x += LAYER + Math.max(0, (plans[layer]?.slots.length ?? 0) - 1) * CHANNEL;
  }
  const width = layout.layers > 0 ? x : 0;
  const centre = (layer: number) => (columns[layer] ?? 0) + LAYER / 2;
  const lane = (gap: number, index: number) =>
    (columns[gap] ?? 0) + LAYER + index * CHANNEL;

  const routes = layout.edges.map((edge, index): Route => {
    const from = at.get(edge.from);
    const to = at.get(edge.to);
    if (!from || !to) return { edge, points: [], pieces: [] };
    const points: Point[] = [[centre(from.layer), rowY(from.lane)]];
    for (const turn of edgeTurns[index] ?? []) {
      const plan = plans[turn.gap];
      const bundle = plan?.bundleOf.get(index);
      if (!plan || bundle === undefined) continue;
      const left = lane(turn.gap, plan.place(bundle, "L"));
      const right = lane(turn.gap, plan.place(bundle, "R"));
      if (left === right) {
        points.push([left, rowY(turn.a)], [left, rowY(turn.b)]);
      } else {
        const mid = plan.mid(bundle);
        points.push(
          [left, rowY(turn.a)],
          [left, mid],
          [right, mid],
          [right, rowY(turn.b)],
        );
      }
    }
    points.push([centre(to.layer), rowY(to.lane)]);
    return { edge, points, pieces: pieces(points) };
  });

  const crossings = bridges(routes);
  return {
    columns,
    width,
    height: layout.lanes * LANE,
    routes,
    bridges: crossings,
    cuts: cuts(crossings),
  };
}

// planGap bundles a gap's turns and puts them in lanes, left to right.
// A bundle leaving row y must have left it before an unrelated one reaches
// it, or the second would seem to carry on from the first; when that
// cannot hold for every pair, the fewest bundles possible become doglegs.
// Among the orders that work, the one with the fewest crossings wins.
function planGap(list: Turn[], passing: number[], edges: Edge[]) {
  const bundles: Bundle[] = [];
  const bundleOf = new Map<number, number>();
  for (const turn of list) {
    const edge = edges[turn.edge];
    if (!edge) continue;
    let index = bundles.findIndex(
      (b) =>
        b.a === turn.a &&
        b.b === turn.b &&
        (b.froms.has(edge.from) || b.tos.has(edge.to)),
    );
    if (index < 0) {
      index = bundles.length;
      bundles.push({
        a: turn.a,
        b: turn.b,
        edges: [],
        froms: new Set(),
        tos: new Set(),
      });
    }
    const bundle = bundles[index] as Bundle;
    bundle.edges.push(turn.edge);
    bundle.froms.add(edge.from);
    bundle.tos.add(edge.to);
    bundleOf.set(turn.edge, index);
  }
  const related = (p: Bundle, q: Bundle) =>
    [...p.froms].some((id) => q.froms.has(id)) ||
    [...p.tos].some((id) => q.tos.has(id));
  // before[q] lists the bundles that must leave q's arrival row first.
  const before = bundles.map((q, qi) =>
    bundles.flatMap((p, pi) =>
      pi !== qi && p.a === q.b && !related(p, q) ? [pi] : [],
    ),
  );

  const best = search(bundles, before, passing);
  const order = best.order;
  const index = new Map(
    order.map((slot, i) => [`${slot.bundle}${slot.part}`, i]),
  );
  const doglegs = [...best.doglegs];
  return {
    slots: order,
    bundleOf,
    place(bundle: number, side: "L" | "R") {
      return index.get(`${bundle}S`) ?? index.get(`${bundle}${side}`) ?? 0;
    },
    // A dogleg steps across at half height below the higher of its rows,
    // a little lower for each further dogleg in the gap.
    mid(bundle: number) {
      const b = bundles[bundle] as Bundle;
      const k = Math.max(0, doglegs.indexOf(bundle));
      return rowY(Math.min(b.a, b.b)) + LANE / 2 + k * CHANNEL;
    },
  };
}

// search places a gap's lanes left to right. At each step it takes, of the
// lanes free to go next, the one that adds the fewest crossings with those
// already placed (rows that track passes straight through are crossed
// whatever the order, so they do not count). When none is free, the bundle
// most others wait on becomes a dogleg: its first half can go at once.
function search(bundles: Bundle[], before: number[][], passing: number[]) {
  const through = new Set(passing.map((row) => row * 2));
  const doglegs = new Set<number>();
  const waiting: Slot[] = bundles.map((_, i) => ({ bundle: i, part: "S" }));
  const order: Slot[] = [];
  const placed = new Set<string>();
  const has = (bundle: number, part: Slot["part"]) =>
    placed.has(`${bundle}${part}`);
  const left = (bundle: number) => has(bundle, "S") || has(bundle, "L");
  const ready = (slot: Slot) =>
    (slot.part !== "R" || has(slot.bundle, "L")) &&
    (slot.part === "L" || (before[slot.bundle] ?? []).every(left));
  // Rows count in halves, so a dogleg's step sits between two rows.
  const rows = (slot: Slot) => {
    const b = bundles[slot.bundle] as Bundle;
    const [ya, yb] = [b.a * 2, b.b * 2];
    const mid = Math.min(ya, yb) + 1;
    if (slot.part === "L") return [ya, mid];
    if (slot.part === "R") return [mid, yb];
    return [ya, yb];
  };
  const within = (y: number, [p, q]: number[]) =>
    !through.has(y) &&
    y > Math.min(p ?? 0, q ?? 0) &&
    y < Math.max(p ?? 0, q ?? 0);
  const cost = (slot: Slot) => {
    const span = rows(slot);
    const b = bundles[slot.bundle] as Bundle;
    let total = 0;
    for (const [at, other] of order.entries()) {
      const o = bundles[other.bundle] as Bundle;
      // Its vertical crosses track already running on to the right: a
      // placed lane's arrival row, or a dogleg's step not yet finished.
      if (other.part !== "L" && within(o.b * 2, span)) total++;
      if (other.part === "L" && !has(other.bundle, "R"))
        if (within(Math.min(o.a, o.b) * 2 + 1, span)) total++;
      // Track coming from the left crosses every placed vertical.
      if (slot.part !== "R" && within(b.a * 2, rows(other))) total++;
      if (
        slot.part === "R" &&
        at > order.findIndex((s) => s.bundle === slot.bundle) &&
        within(Math.min(b.a, b.b) * 2 + 1, rows(other))
      )
        total++;
    }
    return total;
  };
  while (waiting.length > 0) {
    let best = -1;
    let lowest = Infinity;
    for (const [i, slot] of waiting.entries()) {
      if (!ready(slot)) continue;
      const c = cost(slot);
      if (c < lowest) [best, lowest] = [i, c];
    }
    if (best < 0) {
      // Split the single lane that most waiting lanes need out of the way.
      const need = (bundle: number) =>
        waiting.filter((s) => (before[s.bundle] ?? []).includes(bundle)).length;
      const singles = waiting.filter((s) => s.part === "S");
      const split = singles.reduce(
        (top, s) => (need(s.bundle) > need(top.bundle) ? s : top),
        singles[0] as Slot,
      );
      if (!split) break;
      doglegs.add(split.bundle);
      waiting.splice(
        waiting.indexOf(split),
        1,
        { bundle: split.bundle, part: "L" },
        { bundle: split.bundle, part: "R" },
      );
      continue;
    }
    const [slot] = waiting.splice(best, 1) as [Slot];
    order.push(slot);
    placed.add(`${slot.bundle}${slot.part}`);
  }
  return { order, doglegs };
}

// pieces draws a square-cornered path with rounded corners. Each straight
// piece runs left to right or top to bottom with its dash offset fixed by
// where it starts, so suspended pieces on the same line stay in step.
function pieces(points: Point[]): Piece[] {
  const out: Piece[] = [];
  const phase = (start: number) => ((start % 16) + 16) % 16;
  const radius = points.map((p, i) => {
    const prev = points[i - 1];
    const next = points[i + 1];
    if (!prev || !next) return 0;
    const into = Math.abs(p[0] - prev[0]) + Math.abs(p[1] - prev[1]);
    const out = Math.abs(next[0] - p[0]) + Math.abs(next[1] - p[1]);
    return Math.min(BEND, into / 2, out / 2);
  });
  for (let i = 0; i + 1 < points.length; i++) {
    const [a, b] = [points[i] as Point, points[i + 1] as Point];
    const [ra, rb] = [radius[i] ?? 0, radius[i + 1] ?? 0];
    if (a[1] === b[1]) {
      const s = Math.sign(b[0] - a[0]);
      const [x1, x2] = [a[0] + s * ra, b[0] - s * rb];
      const [lo, hi] = [Math.min(x1, x2), Math.max(x1, x2)];
      if (hi > lo)
        out.push({ d: `M ${lo} ${a[1]} H ${hi}`, offset: phase(lo) });
    } else {
      const s = Math.sign(b[1] - a[1]);
      const [y1, y2] = [a[1] + s * ra, b[1] - s * rb];
      const [lo, hi] = [Math.min(y1, y2), Math.max(y1, y2)];
      if (hi > lo)
        out.push({ d: `M ${a[0]} ${lo} V ${hi}`, offset: phase(lo) });
    }
    const c = points[i + 2];
    const r = rb;
    if (c && r > 0) {
      const toward = (p: Point, q: Point): Point => [
        p[0] + Math.sign(q[0] - p[0]) * r,
        p[1] + Math.sign(q[1] - p[1]) * r,
      ];
      const [start, end] = [toward(b, a), toward(b, c)];
      out.push({
        d: `M ${start[0]} ${start[1]} Q ${b[0]} ${b[1]} ${end[0]} ${end[1]}`,
        offset: 0,
      });
    }
  }
  return out;
}

// bridges finds every point where a vertical stretch of one track passes
// through the middle of another track's horizontal stretch.
function bridges(routes: Route[]): Bridge[] {
  type Line = { key: string; a: Point; b: Point };
  const lines = routes.flatMap((route) =>
    route.points.slice(1).map(
      (b, i): Line => ({
        key: `${route.edge.from}>${route.edge.to}`,
        a: route.points[i] as Point,
        b,
      }),
    ),
  );
  const found = new Map<string, Bridge>();
  for (const v of lines) {
    if (v.a[0] !== v.b[0] || v.a[1] === v.b[1]) continue;
    const [y1, y2] = [Math.min(v.a[1], v.b[1]), Math.max(v.a[1], v.b[1])];
    for (const h of lines) {
      if (h.a[1] !== h.b[1] || h.key === v.key) continue;
      const [x1, x2] = [Math.min(h.a[0], h.b[0]), Math.max(h.a[0], h.b[0])];
      const [x, y] = [v.a[0], h.a[1]];
      if (!(x > x1 && x < x2 && y > y1 && y < y2)) continue;
      const id = `${x},${y}`;
      const bridge = found.get(id) ?? { x, y, edges: [] };
      if (!bridge.edges.includes(v.key)) bridge.edges.push(v.key);
      found.set(id, bridge);
    }
  }
  return [...found.values()];
}

function cuts(list: Bridge[]): Cut[] {
  const sorted = [...list].sort((p, q) => p.y - q.y || p.x - q.x);
  const out: Cut[] = [];
  for (const bridge of sorted) {
    const last = out.at(-1);
    if (last && last.y === bridge.y && bridge.x - last.x2 <= CHANNEL)
      last.x2 = bridge.x;
    else out.push({ y: bridge.y, x1: bridge.x, x2: bridge.x });
  }
  return out;
}

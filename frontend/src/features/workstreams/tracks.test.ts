import { describe, expect, it } from "vitest";

import { type Edge, type Layout, layoutGraph } from "./graph";
import { routeLinks } from "./routes";
import { CHANNEL, LANE, LAYER, routeTracks, type Tracks } from "./tracks";

const t = (id: string, ...dependsOn: string[]) => ({ id, dependsOn });

// onRows puts stations where a test wants them, as id, column, row and the
// stations it needs, so it can draw rows that layoutGraph would reorder.
const onRows = (
  ...rows: [id: string, layer: number, lane: number, ...needs: string[]][]
): Layout => {
  const ids = rows.map(([id]) => id);
  const links = rows.flatMap(([, , , ...needs], to) =>
    needs.map((need) => ({ from: ids.indexOf(need), to })),
  );
  const layers = rows.map(([, layer]) => layer);
  const routing = routeLinks(
    layers,
    rows.map(([, , lane]) => lane),
    links,
  );
  return {
    stations: rows.map(([id, layer, lane]) => ({ id, layer, lane })),
    edges: links.map(
      ({ from, to }, i): Edge => ({
        from: ids[from] ?? "",
        to: ids[to] ?? "",
        route: "straight",
        ...routing.ways[i],
      }),
    ),
    free: [],
    layers: Math.max(...layers) + 1,
    lanes: routing.rows,
  };
};

type Point = [number, number];
interface Segment {
  edge: string;
  from: string;
  to: string;
  a: Point;
  b: Point;
}

const segments = (tracks: Tracks): Segment[] =>
  tracks.routes.flatMap((route) =>
    route.points.slice(1).map((b, i) => ({
      edge: `${route.edge.from}>${route.edge.to}`,
      from: route.edge.from,
      to: route.edge.to,
      a: route.points[i] as Point,
      b,
    })),
  );

const horizontal = (s: Segment) => s.a[1] === s.b[1];
const span = (p: number, q: number): [number, number] => [
  Math.min(p, q),
  Math.max(p, q),
];

// meeting says where two straight pieces of track have a point in common:
// "share" when they run along the same stretch, "cross" when one passes
// through the middle of the other, "touch" when one ends on the other.
function meeting(s: Segment, u: Segment) {
  if (horizontal(s) === horizontal(u)) {
    const along = horizontal(s) ? 0 : 1;
    const across = 1 - along;
    if (s.a[across] !== u.a[across]) return undefined;
    const [s1, s2] = span(s.a[along], s.b[along]);
    const [u1, u2] = span(u.a[along], u.b[along]);
    return Math.max(s1, u1) <= Math.min(s2, u2) ? { kind: "share" } : undefined;
  }
  const [h, v] = horizontal(s) ? [s, u] : [u, s];
  const [x, y] = [v.a[0], h.a[1]];
  const [hx1, hx2] = span(h.a[0], h.b[0]);
  const [vy1, vy2] = span(v.a[1], v.b[1]);
  if (x < hx1 || x > hx2 || y < vy1 || y > vy2) return undefined;
  const inside = x > hx1 && x < hx2 && y > vy1 && y < vy2;
  return { kind: inside ? "cross" : "touch", x, y };
}

const meetsOnlyAt = (s: Segment, u: Segment, [x, y]: Point) => {
  const ends = (v: Segment) => [v.a, v.b].some((p) => p[0] === x && p[1] === y);
  if (!ends(s) || !ends(u)) return false;
  // Pieces along the same line meet only at the station if they lie on
  // opposite sides of it.
  if (horizontal(s) !== horizontal(u)) return true;
  const along = horizontal(s) ? 0 : 1;
  const side = (v: Segment) =>
    Math.sign(v.a[along] + v.b[along] - 2 * (along === 0 ? x : y));
  return side(s) !== side(u);
};

// unrelatedMeetings lists every place two tracks that neither leave nor
// enter the same station run together or touch, and every crossing of
// such tracks that is not drawn as a bridge. A person following one of
// them could otherwise take the other's way.
function unrelatedMeetings(tracks: Tracks) {
  const bridged = new Set(tracks.bridges.map((b) => `${b.x},${b.y}`));
  const found: string[] = [];
  const all = segments(tracks);
  for (const [i, s] of all.entries())
    for (const u of all.slice(i + 1)) {
      if (s.from === u.from || s.to === u.to) continue;
      const meet = meeting(s, u);
      if (!meet) continue;
      // One track leaving the station the other enters meets it there.
      const station = s.to === u.from ? s.b : u.to === s.from ? u.b : undefined;
      if (station && meet.kind !== "cross" && meetsOnlyAt(s, u, station))
        continue;
      if (meet.kind === "cross" && bridged.has(`${meet.x},${meet.y}`)) continue;
      found.push(`${s.edge} ${meet.kind} ${u.edge}`);
    }
  return found;
}

// Patchwork's Community Publish line (FH-200) with its rows in ticket order:
// PAT-5 needs 87, 88, 91 and 92; PAT-90 needs only 88; PAT-93 needs 5, 89
// and 90.
const communityPublish = onRows(
  ["PAT-87", 0, 0],
  ["PAT-88", 0, 1],
  ["PAT-89", 0, 2],
  ["PAT-91", 0, 3],
  ["PAT-92", 0, 4],
  ["PAT-5", 1, 0, "PAT-87", "PAT-88", "PAT-91", "PAT-92"],
  ["PAT-90", 1, 1, "PAT-88"],
  ["PAT-93", 2, 0, "PAT-5", "PAT-89", "PAT-90"],
  ["PAT-109", 2, 1, "PAT-5"],
  ["PAT-94", 3, 0, "PAT-93"],
);

// B→C climbs while A→D drops in the same gap: they share no station.
const swap = onRows(
  ["A", 0, 0],
  ["B", 0, 1],
  ["C", 1, 0, "A", "B"],
  ["D", 1, 1, "A"],
);

// Theme MVP (FH-201): A feeds B straight on and C, D, E below it; all
// four feed F. The branches leave A on one trunk and the merges reach F
// on one trunk, rather than a lane each.
const fan = layoutGraph([
  t("A"),
  t("B", "A"),
  t("C", "A"),
  t("D", "A"),
  t("E", "A"),
  t("F", "B", "C", "D", "E"),
]);

// PDFsort's Trusted filing line (FH-228): two trunks of work that feed each
// other, with two short chains of their own beside them.
const trustedFiling = [
  t("PDF-8"),
  t("PDF-9"),
  t("PDF-10"),
  t("PDF-11"),
  t("PDF-12", "PDF-9"),
  t("PDF-13", "PDF-8", "PDF-9"),
  t("PDF-14", "PDF-12"),
  t("PDF-15", "PDF-10", "PDF-12", "PDF-13", "PDF-14"),
  t("PDF-16", "PDF-15"),
  t("PDF-17", "PDF-11", "PDF-13", "PDF-14"),
  t("PDF-18", "PDF-9", "PDF-11", "PDF-13"),
  t("PDF-19", "PDF-14", "PDF-18"),
  t("PDF-20", "PDF-18"),
  t("PDF-24", "PDF-9"),
  t("PDF-26", "PDF-14"),
  t("PDF-32", "PDF-11", "PDF-15"),
  t("PDF-36", "PDF-15", "PDF-16", "PDF-17", "PDF-18", "PDF-32"),
  t("PDF-37", "PDF-20"),
  t("PDF-38", "PDF-15"),
  t("PDF-39", "PDF-18"),
  t("PDF-40", "PDF-32", "PDF-15", "PDF-85"),
  t("PDF-48", "PDF-39"),
  t("PDF-49", "PDF-39"),
  t("PDF-50"),
  t("PDF-53", "PDF-50"),
  t("PDF-56"),
  t("PDF-58", "PDF-56"),
  t("PDF-68", "PDF-58"),
  t("PDF-77", "PDF-36"),
  t("PDF-85"),
];
// climbed is the vertical track on a line in rows, counting track that
// several links share once.
const climbed = (tracks: Tracks) => {
  const seen = new Set<string>();
  for (const { a, b } of segments(tracks).filter((s) => !horizontal(s))) {
    const [top, bottom] = span(a[1], b[1]);
    for (let y = top; y < bottom; y += 2) seen.add(`${a[0]},${y}`);
  }
  return (seen.size * 2) / LANE;
};

const lanesIn = (tracks: Tracks, gap: number) =>
  new Set(
    segments(tracks)
      .filter((s) => !horizontal(s))
      .map((s) => s.a[0])
      .filter(
        (x) =>
          x >= (tracks.columns[gap] ?? 0) + LAYER &&
          x <= (tracks.columns[gap + 1] ?? Infinity),
      ),
  );

describe("routeTracks", () => {
  it("keeps a simple chain on the column grid", () => {
    const tracks = routeTracks(layoutGraph([t("A"), t("B", "A")]));
    expect(tracks.columns).toEqual([0, LAYER]);
    expect(tracks.width).toBe(2 * LAYER);
    expect(tracks.bridges).toEqual([]);
  });

  it("never lets tracks to different stations meet on Community Publish", () => {
    const tracks = routeTracks(communityPublish);
    expect(unrelatedMeetings(tracks)).toEqual([]);
  });

  it("bridges the trunk into PAT-5 over PAT-88's track to PAT-90", () => {
    const tracks = routeTracks(communityPublish);
    const into90 = tracks.routes.find(
      (route) => route.edge.from === "PAT-88" && route.edge.to === "PAT-90",
    );
    const y = into90?.points[0]?.[1];
    const over = tracks.bridges.filter((bridge) => bridge.y === y);
    expect(over.map((bridge) => bridge.edges.sort())).toEqual([
      ["PAT-91>PAT-5", "PAT-92>PAT-5"],
    ]);
  });

  it("cuts the track beneath neighbouring bridges once, not into dashes", () => {
    const tracks = routeTracks(communityPublish);
    const into90 = tracks.routes.find(
      (route) => route.edge.from === "PAT-88" && route.edge.to === "PAT-90",
    );
    const y = into90?.points[0]?.[1];
    // In the first gap PAT-91 and PAT-92 cross it on one trunk.
    const cuts = tracks.cuts.filter(
      (cut) => cut.y === y && cut.x2 <= (tracks.columns[1] ?? 0),
    );
    expect(cuts).toHaveLength(1);
    expect(cuts[0] && cuts[0].x2 - cuts[0].x1).toBe(0);
  });

  it("gives unrelated tracks turning in a gap their own lanes", () => {
    // They never share a lane, and the gap widens for each lane.
    const tracks = routeTracks(swap);
    const lanes = lanesIn(tracks, 0).size;
    expect(lanes).toBeGreaterThan(1);
    expect(tracks.columns[1]).toBe(LAYER + (lanes - 1) * CHANNEL);
  });

  it("crosses two tracks that swap rows with a bridge, not a junction", () => {
    const tracks = routeTracks(swap);
    expect(unrelatedMeetings(tracks)).toEqual([]);
    expect(tracks.bridges).toHaveLength(1);
  });

  it("branches tracks from one station off a single trunk", () => {
    const tracks = routeTracks(fan);
    expect(lanesIn(tracks, 0).size).toBe(1);
    expect(tracks.columns[1]).toBe(LAYER);
  });

  it("merges tracks into one station onto a single trunk", () => {
    const tracks = routeTracks(fan);
    expect(lanesIn(tracks, 1).size).toBe(1);
    expect(unrelatedMeetings(tracks)).toEqual([]);
  });

  it("keeps two trunks apart when they share only one far station", () => {
    // T0 branches to T3 and T7; T2 branches to T7 and on to T5. Sharing
    // T7 must not let T0's track into T3 run along T2's departure.
    const tracks = routeTracks(
      layoutGraph([
        t("T0"),
        t("T1", "T0"),
        t("T2"),
        t("T3", "T0"),
        t("T4"),
        t("T5", "T2", "T3"),
        t("T6", "T5"),
        t("T7", "T0", "T2"),
      ]),
    );
    expect(unrelatedMeetings(tracks)).toEqual([]);
  });

  it("joins tracks into the same station", () => {
    const tracks = routeTracks(communityPublish);
    const into5 = tracks.routes.filter((route) => route.edge.to === "PAT-5");
    const ends = new Set(
      into5.map((route) => route.points.at(-1)?.join(",") ?? ""),
    );
    expect(into5).toHaveLength(4);
    expect(ends.size).toBe(1);
  });

  it("lets a ticket join the work it feeds without crossing other rows", () => {
    // X feeds only D, which follows B; in ticket order X would sit below C
    // and its track would cross the one from C to E (FH-228).
    const tracks = routeTracks(
      layoutGraph([
        t("A"),
        t("B", "A"),
        t("C", "A"),
        t("E", "C"),
        t("X"),
        t("D", "B", "X"),
      ]),
    );
    expect(tracks.bridges).toEqual([]);
  });

  it("orders rows so a large line is easy to follow", () => {
    // In ticket order these tickets took 34 bridges, 66 rows of vertical
    // track and three rows with no station on them (FH-228).
    const layout = layoutGraph(trustedFiling);
    const tracks = routeTracks(layout);
    expect(tracks.bridges.length).toBeLessThanOrEqual(10);
    expect(climbed(tracks)).toBeLessThanOrEqual(36);
    expect(layout.lanes).toBeLessThanOrEqual(11);
    expect(unrelatedMeetings(tracks)).toEqual([]);
  });

  it("orders a large line's rows well whatever order its tickets are in", () => {
    const orders = [
      [...trustedFiling].reverse(),
      trustedFiling
        .filter((_, i) => i % 2)
        .concat(trustedFiling.filter((_, i) => i % 2 === 0)),
    ];
    for (const order of orders) {
      const tracks = routeTracks(layoutGraph(order));
      expect(tracks.bridges.length).toBeLessThanOrEqual(12);
      expect(unrelatedMeetings(tracks)).toEqual([]);
    }
  });
});

// routeLinks picks each link's way along the rows of a railway graph
// (VIEW-4, ui-layout.md §4) once its stations have rows, and says how hard
// the result is to follow, so rows.ts can compare row orders (FH-228).
// Stations are numbers here: layer[s] and row[s] are station s's column and
// row. Once the cost reaches limit the rest is not added up: the rows are
// already no better than ones at hand. Pure: no React, no DOM.

export interface Link {
  from: number;
  to: number;
}

// A way runs from a dependency to the ticket that needs it. straight: on
// one row. branch: leaves the dependency's row just after it and runs on
// the ticket's. merge: runs on the dependency's row and joins just before
// the ticket. detour: both rows are in the way, so it runs on row via.
export interface Way {
  route: "straight" | "branch" | "merge" | "detour";
  via: number;
}

export interface Routing {
  ways: Way[];
  rows: number;
  cost: number;
}

// What makes a map hard to follow, in rows of vertical track: a track
// passing across another, a row more to look down, and a link that turns
// twice to go round.
const CROSSING = 3;
const ROW = 6;
const DETOUR = 2;

// Crossings to expect where two tracks block each other in a gap.
const DOGLEG = 2;
const STUCK = 10;

interface Turn {
  link: number;
  a: number;
  b: number;
}

export function routeLinks(
  layer: number[],
  row: number[],
  links: Link[],
  limit = Infinity,
): Routing {
  const width = Math.max(0, ...layer) + 1;
  const stationRows = Math.max(-1, ...row) + 1;
  const occupied: boolean[] = [];
  row.forEach((r, s) => {
    occupied[r * width + (layer[s] ?? 0)] = true;
  });
  const clear = (track: number, from: number, to: number) => {
    for (let at = from + 1; at < to; at++)
      if (occupied[track * width + at]) return false;
    return true;
  };

  // Track a route runs along, slot by slot: column c is slot 2c, the gap
  // after it 2c+1. A full slot is run through end to end; a part slot is
  // a gap where the route turns, which its own lane in the gap keeps apart
  // from the rest. Two routes that neither leave nor enter the same station
  // may not share a full slot, so their tracks never run together (FH-200).
  type Use = { link: Link; full: boolean };
  const slots = 2 * width;
  const uses: Use[][] = [];
  const turns: Turn[][] = Array.from({ length: width }, () => []);
  const passes: number[][] = Array.from({ length: width }, () => []);

  // walk visits the slots a route runs along until visit says stop.
  const walk = (
    { from, to }: Link,
    { route, via }: Way,
    visit: (key: number, full: boolean) => boolean,
  ) => {
    const [ls, lt] = [layer[from] ?? 0, layer[to] ?? 0];
    const [source, target] = [row[from] ?? 0, row[to] ?? 0];
    const full = (track: number, first: number, last: number) => {
      for (let slot = first; slot <= last; slot++)
        if (!visit(track * slots + slot, true)) return false;
      return true;
    };
    const part = (track: number, slot: number) =>
      visit(track * slots + slot, false);
    const [out, into] = [2 * ls + 1, 2 * lt - 1];
    switch (route) {
      case "straight":
        return full(source, out, into);
      case "branch":
        return (
          part(source, out) && part(target, out) && full(target, out + 1, into)
        );
      case "merge":
        return (
          full(source, out, into - 1) &&
          part(source, into) &&
          part(target, into)
        );
      case "detour":
        return (
          part(source, out) &&
          part(via, out) &&
          full(via, out + 1, into - 1) &&
          part(via, into) &&
          part(target, into)
        );
    }
  };
  const unused = (link: Link, way: Way) =>
    walk(link, way, (key, full) =>
      (uses[key] ?? []).every(
        (use) =>
          use.link.from === link.from ||
          use.link.to === link.to ||
          (!full && !use.full),
      ),
    );

  const ways: Way[] = new Array(links.length);
  let detours = 0;
  const lay = (index: number, way: Way) => {
    const link = links[index] as Link;
    ways[index] = way;
    walk(link, way, (key, full) => {
      const list = uses[key];
      if (list) list.push({ link, full });
      else uses[key] = [{ link, full }];
      return true;
    });
    const [ls, lt] = [layer[link.from] ?? 0, layer[link.to] ?? 0];
    const [source, target] = [row[link.from] ?? 0, row[link.to] ?? 0];
    const pass = (track: number, first: number, last: number) => {
      for (let gap = first; gap <= last; gap++) passes[gap]?.push(track);
    };
    const turn = (gap: number, a: number, b: number) =>
      turns[gap]?.push({ link: index, a, b });
    switch (way.route) {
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
      case "detour":
        detours++;
        turn(ls, source, way.via);
        pass(way.via, ls + 1, lt - 2);
        turn(lt - 1, way.via, target);
        break;
    }
  };

  // Straight track has no other way, so it is laid first; the rest follow
  // in ticket order.
  const straight = new Set<number>();
  const rest: number[] = [];
  links.forEach((link, index) => {
    if (row[link.from] !== row[link.to]) {
      rest.push(index);
      return;
    }
    straight.add(link.from);
    if (clear(row[link.from] ?? 0, layer[link.from] ?? 0, layer[link.to] ?? 0))
      lay(index, { route: "straight", via: 0 });
    else rest.push(index);
  });

  let rows = stationRows;
  for (const index of rest) {
    const link = links[index] as Link;
    const [ls, lt] = [layer[link.from] ?? 0, layer[link.to] ?? 0];
    const [source, target] = [row[link.from] ?? 0, row[link.to] ?? 0];
    if (source !== target) {
      // A track that carries on past its station branches off near it; one
      // that ends there flows into the ticket that needs it.
      const order = straight.has(link.from)
        ? (["branch", "merge"] as const)
        : (["merge", "branch"] as const);
      const direct = order
        .map((route): Way => ({ route, via: 0 }))
        .find(
          (way) =>
            clear(way.route === "branch" ? target : source, ls, lt) &&
            unused(link, way),
        );
      if (direct) {
        lay(index, direct);
        continue;
      }
    }
    // The free row that takes it least out of its way, the topmost of
    // equals; there is always one below every other.
    let best: Way | undefined;
    let shortest = Infinity;
    for (let via = 0; !best || via <= rows; via++) {
      const length =
        Math.abs(via - source) +
        Math.abs(via - target) +
        (via < rows ? 0 : ROW);
      if (via === source || via === target || length >= shortest) continue;
      const way: Way = { route: "detour", via };
      if (!clear(via, ls, lt) || !unused(link, way)) continue;
      [best, shortest] = [way, length];
    }
    rows = Math.max(rows, best.via + 1);
    lay(index, best);
  }

  let cost = rows * ROW + detours * DETOUR;
  for (let gap = 0; gap < width && cost < limit; gap++)
    cost += gapCost(turns[gap] ?? [], passes[gap] ?? [], links);
  return { ways, rows, cost };
}

interface Trunk {
  turns: Turn[];
  top: number;
  bottom: number;
}

// gapCost is the vertical track in one gap between columns and the
// crossings it cannot avoid. Turns share a trunk as tracks.ts draws them:
// those leaving one station on one row, else those entering one.
function gapCost(turns: Turn[], passing: number[], links: Link[]): number {
  if (turns.length === 0) return 0;
  const trunks: Trunk[] = [];
  const gather = (list: Turn[], same: (t: Turn, u: Turn) => boolean) => {
    const groups: Turn[][] = [];
    for (const turn of list) {
      const group = groups.find((g) => same(g[0] as Turn, turn));
      if (group) group.push(turn);
      else groups.push([turn]);
    }
    return groups;
  };
  const from = (t: Turn) => links[t.link]?.from;
  const to = (t: Turn) => links[t.link]?.to;
  const add = (group: Turn[]) => {
    const all = group.flatMap((t) => [t.a, t.b]);
    trunks.push({
      turns: group,
      top: Math.min(...all),
      bottom: Math.max(...all),
    });
  };
  const alone: Turn[] = [];
  for (const group of gather(
    turns,
    (t, u) => from(t) === from(u) && t.a === u.a,
  ))
    if (group.length > 1) add(group);
    else alone.push(...group);
  for (const group of gather(alone, (t, u) => to(t) === to(u) && t.b === u.b))
    add(group);

  const across = (rows: number[], trunk: Trunk) => {
    let count = 0;
    rows.forEach((r, i) => {
      if (r > trunk.top && r < trunk.bottom && rows.indexOf(r) === i) count++;
    });
    return count;
  };
  // p left of q: q's trunk crosses the rows p runs on along, and p's
  // crosses the rows q comes in on. It cannot be so where q reaches a row
  // that p's tracks have yet to leave.
  const beside = (p: Trunk, q: Trunk) =>
    q.turns.some((t) =>
      p.turns.some(
        (u) => t.a === u.b && from(t) !== from(u) && to(t) !== to(u),
      ),
    )
      ? Infinity
      : across(
          p.turns.map((t) => t.b),
          q,
        ) +
        across(
          q.turns.map((t) => t.a),
          p,
        );

  let [length, crossings] = [0, 0];
  trunks.forEach((p, i) => {
    length += p.bottom - p.top;
    crossings += across(passing, p);
    for (const q of trunks.slice(i + 1)) {
      const fewest = Math.min(beside(p, q), beside(q, p));
      if (fewest < Infinity) crossings += fewest;
      // Neither can go first. A single track can step across (a dogleg);
      // two shared trunks cannot, so tracks.ts draws a lane for every link.
      else if (p.turns.length === 1 || q.turns.length === 1)
        crossings += DOGLEG;
      else crossings += STUCK;
    }
  });
  return length + crossings * CROSSING;
}

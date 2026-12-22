// layoutGraph lays a workstream's tickets out as a railway graph (VIEW-4,
// ui-layout.md §4): a ticket's depends-on links to other tickets on the line
// are track. A ticket's layer (column) is one past the longest chain it
// depends on; it carries on along the track of a dependency where it can and
// starts a new track where the work branches, and every other dependency's
// track joins it. Tickets with no links on the line are free stations.
// Pure: no React, no DOM.

export interface GraphTicket {
  id: string;
  dependsOn: string[];
}

export interface Station {
  id: string;
  layer: number;
  lane: number;
}

// An edge runs from a dependency to the ticket that needs it. straight: on
// one track. branch: leaves the dependency's track just after it and runs on
// the ticket's. merge: runs on the dependency's track and joins just before
// the ticket. detour: both tracks are in the way, so it runs on track via.
export interface Edge {
  from: string;
  to: string;
  route: "straight" | "branch" | "merge" | "detour";
  via?: number;
}

export interface Layout {
  stations: Station[];
  edges: Edge[];
  free: string[];
  layers: number;
  lanes: number;
}

export function layoutGraph(tickets: GraphTicket[]): Layout {
  const order = new Map<string, number>();
  const deps = new Map<string, string[]>();
  for (const ticket of tickets) {
    if (order.has(ticket.id)) continue;
    order.set(ticket.id, order.size);
    deps.set(ticket.id, []);
  }
  for (const ticket of tickets) {
    const own = deps.get(ticket.id);
    if (!own || own.length > 0) continue;
    for (const id of ticket.dependsOn)
      if (id !== ticket.id && order.has(id) && !own.includes(id)) own.push(id);
  }

  // Layers by the longest chain; an edge that closes a cycle is dropped.
  const layer = new Map<string, number>();
  const visiting = new Set<string>();
  const depth = (id: string): number => {
    const known = layer.get(id);
    if (known !== undefined) return known;
    if (visiting.has(id)) return -1;
    visiting.add(id);
    let value = 0;
    for (const dep of deps.get(id) ?? [])
      value = Math.max(value, depth(dep) + 1);
    visiting.delete(id);
    layer.set(id, value);
    return value;
  };
  for (const id of order.keys()) depth(id);
  for (const [id, list] of deps)
    deps.set(
      id,
      list.filter((dep) => (layer.get(dep) ?? 0) < (layer.get(id) ?? 0)),
    );

  // A link that a longer chain already implies is not track: if C needs B
  // and B needs A, C's own link to A adds nothing a reader can follow
  // (FH-200). The ticket's depends-on is unchanged.
  const ancestors = new Map<string, Set<string>>();
  const above = (id: string): Set<string> => {
    const known = ancestors.get(id);
    if (known) return known;
    const found = new Set<string>();
    ancestors.set(id, found);
    for (const dep of deps.get(id) ?? []) {
      found.add(dep);
      for (const before of above(dep)) found.add(before);
    }
    return found;
  };
  for (const [id, list] of deps)
    deps.set(
      id,
      list.filter(
        (dep) => !list.some((other) => other !== dep && above(other).has(dep)),
      ),
    );

  const linked = new Set<string>();
  for (const [id, list] of deps)
    if (list.length > 0) {
      linked.add(id);
      for (const dep of list) linked.add(dep);
    }
  const ids = [...order.keys()];
  const free = ids.filter((id) => !linked.has(id));
  const placing = ids
    .filter((id) => linked.has(id))
    .sort(
      (a, b) =>
        (layer.get(a) ?? 0) - (layer.get(b) ?? 0) ||
        (order.get(a) ?? 0) - (order.get(b) ?? 0),
    );

  // Each track remembers its last station.
  const tracks: { id: string; layer: number }[] = [];
  const lane = new Map<string, number>();
  for (const id of placing) {
    const at = layer.get(id) ?? 0;
    const own = deps.get(id) ?? [];
    // Carry on along the track of the latest dependency that ends there,
    // the topmost of equals, so the trunk stays on the top track.
    const carry = own
      .filter((dep) => tracks[lane.get(dep) ?? -1]?.id === dep)
      .sort(
        (a, b) =>
          (layer.get(b) ?? 0) - (layer.get(a) ?? 0) ||
          (lane.get(a) ?? 0) - (lane.get(b) ?? 0),
      )[0];
    let chosen = carry === undefined ? -1 : (lane.get(carry) ?? -1);
    if (chosen < 0) {
      // A new track, clear from the earliest dependency onward.
      const from = own.length
        ? Math.min(...own.map((dep) => layer.get(dep) ?? 0))
        : at - 1;
      chosen = tracks.findIndex((track) => track.layer <= from);
      if (chosen < 0) chosen = tracks.length;
    }
    tracks[chosen] = { id, layer: at };
    lane.set(id, chosen);
  }

  const stations = ids
    .filter((id) => linked.has(id))
    .map((id) => ({ id, layer: layer.get(id) ?? 0, lane: lane.get(id) ?? 0 }));
  const occupied = new Set(stations.map((s) => `${s.lane}:${s.layer}`));
  let lanes = tracks.length;
  const clear = (track: number, from: number, to: number) => {
    for (let at = from + 1; at < to; at++)
      if (occupied.has(`${track}:${at}`)) return false;
    return true;
  };
  const straight = new Set<string>();
  for (const [id, list] of deps)
    for (const dep of list)
      if (lane.get(dep) === lane.get(id)) straight.add(dep);

  // Track a route runs along, slot by slot: column c is slot 2c, the gap
  // after it 2c+1. A full slot is run through end to end; a part slot is
  // a gap where the route turns, which TransitLine's own lane in the gap
  // keeps apart from the rest. Two routes that neither leave nor enter
  // the same station may not share a full slot, so their tracks never run
  // together (FH-200).
  type Use = { from: string; to: string; full: boolean };
  const uses = new Map<string, Use[]>();
  const runs = (
    route: Edge["route"],
    [ls, lt]: [number, number],
    [source, target, via]: [number, number, number],
  ) => {
    const out: [number, number, boolean][] = [];
    const full = (track: number, from: number, to: number) => {
      for (let slot = from; slot <= to; slot++) out.push([track, slot, true]);
    };
    const part = (track: number, slot: number) =>
      out.push([track, slot, false]);
    switch (route) {
      case "straight":
        full(source, 2 * ls + 1, 2 * lt - 1);
        break;
      case "branch":
        part(source, 2 * ls + 1);
        part(target, 2 * ls + 1);
        full(target, 2 * ls + 2, 2 * lt - 1);
        break;
      case "merge":
        full(source, 2 * ls + 1, 2 * lt - 2);
        part(source, 2 * lt - 1);
        part(target, 2 * lt - 1);
        break;
      case "detour":
        part(source, 2 * ls + 1);
        part(via, 2 * ls + 1);
        full(via, 2 * ls + 2, 2 * lt - 2);
        part(via, 2 * lt - 1);
        part(target, 2 * lt - 1);
        break;
    }
    return out;
  };
  const unused = (
    from: string,
    to: string,
    wanted: [number, number, boolean][],
  ) =>
    wanted.every(([track, slot, full]) =>
      (uses.get(`${track}:${slot}`) ?? []).every(
        (use) => use.from === from || use.to === to || (!full && !use.full),
      ),
    );
  const reserve = (
    from: string,
    to: string,
    wanted: [number, number, boolean][],
  ) => {
    for (const [track, slot, full] of wanted) {
      const key = `${track}:${slot}`;
      uses.set(key, [...(uses.get(key) ?? []), { from, to, full }]);
    }
  };

  // Straight track has no other way, so it is laid first; the rest follow
  // in ticket order, each taking the first way that is clear and free.
  const pairs = ids.flatMap((id) =>
    (deps.get(id) ?? []).map((from) => ({ from, to: id })),
  );
  const chosen = new Map<string, Edge>();
  const choose = (from: string, to: string, laidStraight: boolean) => {
    const span: [number, number] = [layer.get(from) ?? 0, layer.get(to) ?? 0];
    const [ls, lt] = span;
    const [source, target] = [lane.get(from) ?? 0, lane.get(to) ?? 0];
    const take = (route: Edge["route"], via = 0) => {
      const wanted = runs(route, span, [source, target, via]);
      if (!unused(from, to, wanted)) return false;
      reserve(from, to, wanted);
      chosen.set(
        `${from}>${to}`,
        route === "detour" ? { from, to, route, via } : { from, to, route },
      );
      return true;
    };
    if (source === target && clear(source, ls, lt)) {
      if (laidStraight) take("straight");
      return;
    }
    if (laidStraight) return;
    if (source !== target) {
      // A track that carries on past its station branches off near it; one
      // that ends there flows into the ticket that needs it.
      const routes = straight.has(from)
        ? (["branch", "merge"] as const)
        : (["merge", "branch"] as const);
      for (const route of routes)
        if (clear(route === "branch" ? target : source, ls, lt) && take(route))
          return;
    }
    let via = 0;
    while (
      via === source ||
      via === target ||
      !clear(via, ls, lt) ||
      !take("detour", via)
    )
      via++;
    lanes = Math.max(lanes, via + 1);
  };
  for (const { from, to } of pairs) choose(from, to, true);
  for (const { from, to } of pairs) choose(from, to, false);
  const edges = pairs.flatMap(
    ({ from, to }) => chosen.get(`${from}>${to}`) ?? [],
  );

  const layers = stations.reduce((max, s) => Math.max(max, s.layer + 1), 0);
  return { stations, edges, free, layers, lanes };
}

// moveFree moves the independent ticket at position from to position to
// among the free tickets, which take each other's places in the full ticket
// list, so tickets on the graph keep theirs (EDIT-4).
export function moveFree(
  all: string[],
  free: string[],
  from: number,
  to: number,
): string[] {
  const moved = [...free];
  const [item] = moved.splice(from, 1);
  if (item === undefined) return all;
  moved.splice(to, 0, item);
  let next = 0;
  return all.map((id) =>
    free.includes(id) && next < moved.length ? (moved[next++] ?? id) : id,
  );
}

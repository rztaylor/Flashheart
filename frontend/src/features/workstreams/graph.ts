// layoutGraph lays a workstream's tickets out as a railway graph (VIEW-4,
// ui-layout.md §4): a ticket's depends-on links to other tickets on the line
// are track. A ticket's layer (column) is one past the longest chain it
// depends on; it carries on along the track of a dependency where it can and
// starts a new track where the work branches, and every other dependency's
// track joins it. rows.ts then reorders those rows to be easy to follow and
// routes.ts picks each link's way along them (FH-228). Tickets with no links
// on the line are free stations. Pure: no React, no DOM.

import { routeLinks, type Way } from "./routes";
import { orderRows } from "./rows";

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

  // Each connected part of the line has rows of its own, one part below
  // another in ticket order, and its rows are ordered to be easy to follow.
  const stations: Station[] = [];
  const edges: Edge[] = [];
  let lanes = 0;
  for (const part of parts(
    ids.filter((id) => linked.has(id)),
    deps,
  )) {
    const index = new Map(part.map((id, i) => [id, i]));
    const links = part.flatMap((id, to) =>
      (deps.get(id) ?? []).map((dep) => ({ from: index.get(dep) ?? 0, to })),
    );
    const layers = part.map((id) => layer.get(id) ?? 0);
    const rows = orderRows(
      layers,
      part.map((id) => lane.get(id) ?? 0),
      links,
    );
    const routing = routeLinks(layers, rows, links);
    part.forEach((id, i) => {
      stations.push({
        id,
        layer: layers[i] ?? 0,
        lane: lanes + (rows[i] ?? 0),
      });
    });
    links.forEach((link, i) => {
      const { route, via } = routing.ways[i] as Way;
      const [from, to] = [part[link.from] ?? "", part[link.to] ?? ""];
      edges.push(
        route === "detour"
          ? { from, to, route, via: lanes + via }
          : { from, to, route },
      );
    });
    lanes += routing.rows;
  }

  const layers = stations.reduce((max, s) => Math.max(max, s.layer + 1), 0);
  return { stations, edges, free, layers, lanes };
}

// parts splits the linked tickets into the groups that links join.
function parts(ids: string[], deps: Map<string, string[]>): string[][] {
  const near = new Map<string, string[]>(ids.map((id) => [id, []]));
  for (const id of ids)
    for (const dep of deps.get(id) ?? []) {
      near.get(id)?.push(dep);
      near.get(dep)?.push(id);
    }
  const seen = new Set<string>();
  const out: string[][] = [];
  for (const id of ids) {
    if (seen.has(id)) continue;
    const found = new Set([id]);
    for (const at of found)
      for (const next of near.get(at) ?? []) found.add(next);
    for (const at of found) seen.add(at);
    out.push(ids.filter((other) => found.has(other)));
  }
  return out;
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

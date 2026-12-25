// orderRows gives a railway graph's stations the rows that make it easiest
// to follow (VIEW-4, ui-layout.md §4, FH-228). It starts from the rows it is
// given and moves stations, alone or as a stretch of a chain, to other rows
// while that lowers the cost routes.ts puts on the map. Every step is taken
// in a fixed order, so the same tickets always give the same map. Pure: no
// React, no DOM.

import { type Link, routeLinks } from "./routes";

// TRIES bounds the row orders compared from each start, which keeps a
// 30-ticket line to about a tenth of a second.
const TRIES = 2500;

export function orderRows(
  layer: number[],
  given: number[],
  links: Link[],
): number[] {
  // The given rows come first, so they stand unless another start ends up
  // easier to follow.
  const seen = new Set<string>();
  const found = [given, ...levelled(layer, given, links)].map((start) =>
    descend(layer, close(start), links, seen),
  );
  return found.reduce((best, next) => (next.cost < best.cost ? next : best))
    .rows;
}

// descend moves stations and swaps rows while that lowers the cost. Row
// orders already seen, from this start or an earlier one, are not tried
// again.
function descend(
  layer: number[],
  start: number[],
  links: Link[],
  seen: Set<string>,
) {
  let best = start;
  let lowest = routeLinks(layer, best, links).cost;
  let tries = 0;
  const attempt = (moved: number[]) => {
    const next = close(moved);
    const key = next.join();
    if (tries >= TRIES || seen.has(key)) return false;
    seen.add(key);
    tries++;
    const { cost } = routeLinks(layer, next, links, lowest);
    if (cost >= lowest) return false;
    [best, lowest] = [next, cost];
    return true;
  };
  let improved = true;
  while (improved && tries < TRIES) {
    improved = false;
    for (let station = 0; station < layer.length; station++)
      for (const group of stretches(station, layer, best, links))
        improved = moveGroup(group, layer, () => best, attempt) || improved;
    const rows = Math.max(-1, ...best) + 1;
    for (let p = 0; p < rows; p++)
      for (let q = p + 1; q < rows; q++)
        improved =
          attempt(best.map((r) => (r === p ? q : r === q ? p : r))) || improved;
  }
  return { rows: best, cost: lowest };
}

// levelled gives two more starts: each station drawn towards the middle of
// those it is linked to, column by column, first left to right and then
// back.
function levelled(layer: number[], given: number[], links: Link[]): number[][] {
  const columns: number[][] = [];
  layer.forEach((at, station) => {
    columns[at] = [...(columns[at] ?? []), station];
  });
  const row = [...given];
  const middle = (station: number) => {
    const near = links.flatMap(({ from, to }) =>
      from === station ? [to] : to === station ? [from] : [],
    );
    return near.reduce((sum, s) => sum + (row[s] ?? 0), 0) / near.length;
  };
  const sweep = (order: number[][]) => {
    for (const column of order) {
      const wanted = column
        .map((station) => ({ station, at: middle(station) }))
        .sort((a, b) => a.at - b.at || a.station - b.station);
      let next = 0;
      for (const { station, at } of wanted) {
        next = Math.max(next, Math.round(at));
        row[station] = next++;
      }
    }
    return [...row];
  };
  return [sweep(columns), sweep([...columns].reverse())];
}

// moveGroup tries the group on every row, and on a new row between every
// two, keeping each move that helps.
function moveGroup(
  group: Set<number>,
  layer: number[],
  current: () => number[],
  attempt: (rows: number[]) => boolean,
): boolean {
  let improved = false;
  const rows = Math.max(-1, ...current()) + 1;
  for (let to = 0; to <= rows; to++) {
    const at = current();
    const taken = at.some(
      (r, s) =>
        r === to &&
        !group.has(s) &&
        [...group].some((member) => layer[member] === layer[s]),
    );
    if (!taken && attempt(at.map((r, s) => (group.has(s) ? to : r))))
      improved = true;
    const now = current();
    if (attempt(now.map((r, s) => (group.has(s) ? to : r >= to ? r + 1 : r))))
      improved = true;
  }
  return improved;
}

// stretches lists what moves with a station: it alone, the chain it is on
// along its row, and that chain from it onward or up to it.
function stretches(
  station: number,
  layer: number[],
  row: number[],
  links: Link[],
): Set<number>[] {
  const reach = (onward: boolean, back: boolean) => {
    const found = new Set([station]);
    for (const at of found)
      for (const { from, to } of links) {
        if (row[from] !== row[to]) continue;
        if (onward && from === at) found.add(to);
        if (back && to === at) found.add(from);
      }
    return found;
  };
  const groups = [new Set([station]), reach(true, false), reach(false, true)];
  if (layer[station] === 0) return groups.slice(0, 2);
  return groups;
}

// close takes out the rows with no station on them.
function close(rows: number[]): number[] {
  const place: number[] = [];
  for (const r of rows) place[r] = 0;
  let next = 0;
  for (let r = 0; r < place.length; r++)
    if (place[r] !== undefined) place[r] = next++;
  return rows.map((r) => place[r] ?? 0);
}

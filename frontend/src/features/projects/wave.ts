// The name wave's shape (FH-230): a crest beside the pointer that dies away
// over the rows around it. Distances are pixels from the crest's middle.

// REACH is how many row heights the wave spans each way.
export const REACH = 4.4;

const narrowest = 80;
const widest = 340;
const padding = 24;

function smooth(from: number, to: number, value: number): number {
  const part = Math.max(0, Math.min(1, (value - from) / (to - from)));
  return part * part * (3 - 2 * part);
}

// spread is how much of the wave a row feels: 1 at the crest, 0 at reach.
export function spread(distance: number, reach: number): number {
  if (Math.abs(distance) >= reach) return 0;
  return 0.5 + 0.5 * Math.cos((Math.PI * distance) / reach);
}

// crest is the outline's share of its full width there: spread with
// rounded shoulders, so the names beside the nearest one fit.
export function crest(distance: number, reach: number): number {
  return smooth(0, 0.8, spread(distance, reach));
}

// nameScale and nameOpacity draw a name smaller, then not at all, away
// from the crest.
export function nameScale(share: number): number {
  return 0.62 + 0.42 * share;
}

export function nameOpacity(share: number): number {
  return smooth(0.32, 0.52, share);
}

// crestWidth is how far the wave pushes out for every readable name to fit.
export function crestWidth(
  rows: { distance: number; width: number }[],
  reach: number,
): number {
  let width = narrowest;
  for (const row of rows) {
    const share = spread(row.distance, reach);
    if (share <= 0.45) continue;
    const needed = row.width * nameScale(share) + padding;
    width = Math.max(width, needed / crest(row.distance, reach));
  }
  return Math.min(width, widest);
}

// nearestRow is the index of the row centre nearest y, or -1 when y is well
// away from them all (the empty rail below the last project).
export function nearestRow(centres: number[], y: number): number {
  let nearest = -1;
  let gap = 28;
  centres.forEach((centre, index) => {
    if (Math.abs(centre - y) < gap) {
      gap = Math.abs(centre - y);
      nearest = index;
    }
  });
  return nearest;
}

// outline is the wave as an SVG path, out from the rail's edge at left and
// back, kept within the rail's height.
export function outline(
  y: number,
  reach: number,
  width: number,
  left: number,
  height: number,
): string {
  const top = Math.max(0, y - reach);
  const bottom = Math.min(height, y + reach);
  const points = [`M${left} ${top.toFixed(1)}`];
  for (let at = top; at < bottom; at += 4) {
    const x = left + width * crest(at - y, reach);
    points.push(`L${x.toFixed(1)} ${at.toFixed(1)}`);
  }
  const end = left + width * crest(bottom - y, reach);
  points.push(`L${end.toFixed(1)} ${bottom.toFixed(1)}`);
  points.push(`L${left} ${bottom.toFixed(1)} Z`);
  return points.join(" ");
}

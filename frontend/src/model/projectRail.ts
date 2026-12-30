import type { OlderAfter } from "../api/preferences";

// The project rail's rules (FH-230): which projects it keeps and which
// wait in its pop-out, and the colour that tells each project's mark apart.

// olderAfterNames are the times a project can go without changes before it
// is an older one (FH-234), as the Settings menu and the pop-out say them.
export const olderAfterNames: Record<OlderAfter, string> = {
  "7d": "7 days",
  "14d": "14 days",
  "30d": "1 month",
  "90d": "3 months",
  "365d": "1 year",
};

interface Dated {
  name: string;
  lastModified: string;
}

// splitProjects keeps the projects changed in the chosen time, and the one
// on screen however old it is, for the rail; the rest are older. Both keep
// the order given. A project whose time is not known stays on the rail.
export function splitProjects<T extends Dated>(
  projects: T[],
  current: string | undefined,
  olderAfter: OlderAfter,
  now: Date = new Date(),
): { recent: T[]; older: T[] } {
  const since = now.getTime() - Number.parseInt(olderAfter, 10) * 86_400_000;
  const recent: T[] = [];
  const older: T[] = [];
  for (const project of projects) {
    const old = Date.parse(project.lastModified) <= since;
    (old && project.name !== current ? older : recent).push(project);
  }
  return { recent, older };
}

// The rail's fixed parts in pixels, as ProjectRail lays them out: its padding,
// All projects and the rule under it, then the gap, divider and row of Older
// projects. A row is never shorter than smallestRow.
const fixed = 55;
const olderPart = 71;
const smallestRow = 28;

// railCapacity is how many rows fit under All projects in a rail this tall;
// no limit until it has been measured.
export function railCapacity(
  height: number | undefined,
  hasOlder: boolean,
): number {
  if (!height) return Number.POSITIVE_INFINITY;
  const free = height - fixed - (hasOlder ? olderPart : 0);
  return Math.floor(free / smallestRow);
}

// fitProjects splits the recent projects into those shown on the rail and
// the extra ones for its pop-out, the least recently active, when there are
// more than capacity. The pop-out takes a row itself, so it holds two or
// more. The project on screen is always shown, in the last row if need be.
// A few rows stay however short the window; the list then scrolls.
export function fitProjects<T extends { name: string }>(
  recent: T[],
  capacity: number,
  current: string | undefined,
): { shown: T[]; extra: T[] } {
  if (recent.length <= capacity) return { shown: recent, extra: [] };
  const room = Math.max(2, capacity - 1);
  if (recent.length <= room + 1) return { shown: recent, extra: [] };
  const at = recent.findIndex((project) => project.name === current);
  const kept = new Set(recent.slice(0, at >= room ? room - 1 : room));
  const onScreen = recent[at];
  if (onScreen) kept.add(onScreen);
  return {
    shown: recent.filter((project) => kept.has(project)),
    extra: recent.filter((project) => !kept.has(project)),
  };
}

// matchProjects are the projects whose name, folder name or key holds the
// query (FH-232): those whose key or name starts with it first, each group
// in the order given.
export function matchProjects<
  T extends { name: string; displayName: string; key: string },
>(projects: T[], query: string): T[] {
  const wanted = query.trim().toLowerCase();
  const first: T[] = [];
  const rest: T[] = [];
  for (const project of projects) {
    const texts = [project.key, project.displayName, project.name].map((text) =>
      text.toLowerCase(),
    );
    if (texts.some((text) => text.startsWith(wanted))) first.push(project);
    else if (texts.some((text) => text.includes(wanted))) rest.push(project);
  }
  return [...first, ...rest];
}

// PROJECT_COLOURS is how many project colours the tokens hold
// (--fh-project-0 and on): 12 hues, each solid and soft.
export const PROJECT_COLOURS = 24;

// hash is FNV-1a, a small even spread of names over numbers.
function hash(text: string): number {
  let value = 0x811c9dc5;
  for (let index = 0; index < text.length; index++) {
    value = Math.imul(value ^ text.charCodeAt(index), 0x01000193);
  }
  return value >>> 0;
}

// projectColours gives every project a colour index from its name, so it
// does not change as activity reorders the projects. Two names that fall on
// one colour are kept apart: the later in the alphabet takes the next one
// free, so adding or archiving a project can move a neighbour's colour but
// seldom does. Past 24 projects, colours are shared evenly.
export function projectColours(names: string[]): Map<string, number> {
  const colours = new Map<string, number>();
  let taken = new Set<number>();
  for (const name of [...names].sort()) {
    if (taken.size === PROJECT_COLOURS) taken = new Set();
    let colour = hash(name) % PROJECT_COLOURS;
    while (taken.has(colour)) colour = (colour + 1) % PROJECT_COLOURS;
    taken.add(colour);
    colours.set(name, colour);
  }
  return colours;
}

import { COLUMNS, type ProjectSummary } from "../../api/board";
import type { RunCounts } from "../../api/runs";
import { needsYouPhrase } from "../../model/runs";

export interface BadgeFacts {
  title: string;
  // projectKey is the project's ticket key, named with the project so it
  // is known when an image covers the mark (FH-151).
  projectKey?: string;
  // subtitle is the project's folder name, when that differs.
  subtitle?: string;
  counts: ProjectSummary["counts"];
  blocked: number;
  repair: number;
  runs: RunCounts;
}

function total(counts: ProjectSummary["counts"]) {
  return COLUMNS.reduce((sum, column) => sum + counts[column.id], 0);
}

export function plural(count: number, one: string, many: string) {
  return `${count} ${count === 1 ? one : many}`;
}

// needsYouWords says how many things need the user ("2 need you"), or
// nothing.
function needsYouWords(runs: RunCounts): string {
  const count = runs.needsYouShown;
  return count > 0 ? `${count} ${needsYouPhrase(count)}` : "";
}

function countWords({ counts, blocked, repair }: BadgeFacts): string[] {
  const parts = [
    plural(total(counts), "ticket", "tickets"),
    `${counts["in-progress"]} in progress`,
  ];
  if (blocked > 0) parts.push(`${blocked} blocked`);
  if (repair > 0) parts.push(plural(repair, "needs repair", "need repair"));
  return parts;
}

// badgeName is a rail mark's accessible name: the project, with its key and
// its folder name when that differs, and its counts. It starts with what the
// mark shows, the key and then the Needs you count, so a voice user can say
// them (WCAG 2.5.3, FH-184).
export function badgeName(facts: BadgeFacts): string {
  const { title, projectKey, subtitle } = facts;
  const needsYou = needsYouWords(facts.runs);
  const parts = countWords(facts);
  const project = subtitle ? `${title} (${subtitle})` : title;
  if (!projectKey) {
    if (needsYou) parts.push(needsYou);
    return `${project}: ${parts.join(", ")}`;
  }
  const lead = needsYou ? `${projectKey}, ${needsYou}` : projectKey;
  return `${lead}: ${project}, ${parts.join(", ")}`;
}

// badgeDetail is the same facts to follow a name already shown as text, in
// the pop-out: "FH, 2 need you, 50 tickets, 3 in progress".
export function badgeDetail(facts: BadgeFacts): string {
  return [facts.projectKey, needsYouWords(facts.runs), ...countWords(facts)]
    .filter(Boolean)
    .join(", ");
}

// projectFacts are a project's facts for its name.
export function projectFacts(project: ProjectSummary): BadgeFacts {
  return {
    title: project.displayName,
    projectKey: project.key,
    subtitle: project.displayName !== project.name ? project.name : undefined,
    counts: project.counts,
    blocked: project.blocked,
    repair: project.needsRepair,
    runs: project.runs,
  };
}

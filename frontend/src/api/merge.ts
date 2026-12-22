// Merging one project into another (FH-207): the preview of what the merge
// does, or why it cannot be made, and the merge itself, which carries the
// preview's token so it is refused when the board has changed since.
import { segment } from "./board";
import {
  type AuthenticatedFetch,
  getJSON,
  isArrayOf,
  isBoolean,
  isNumber,
  isRecord,
  isString,
  isStringArray,
  sendJSON,
} from "./client";

export interface MergeTicket {
  id: string;
  title: string;
  archived: boolean;
}

// MergeWorkstream is a workstream that moves; newSlug is its slug in the
// target, slug unless the target has one of that slug.
export interface MergeWorkstream {
  slug: string;
  newSlug: string;
  title: string;
}

export interface MergeRefusal {
  reason: string;
  message: string;
}

export interface MergePlan {
  source: string;
  target: string;
  sourceDisplayName: string;
  targetDisplayName: string;
  sourceKey: string;
  targetKey: string;
  liveTickets: number;
  archivedTickets: number;
  tickets: MergeTicket[];
  workstreams: MergeWorkstream[];
  repos: string[];
  formerKeys: string[];
  // keys are every key the target owns afterwards, its own first.
  keys: string[];
  // image is the source's badge image file when the target takes it.
  image: string;
  // kept are the source folder's other files, which move to keptIn, a
  // folder relative to the board root ("" when there are none).
  kept: string[];
  keptIn: string;
  warnings: string[];
  refusals: MergeRefusal[];
  // token is empty when there are refusals.
  token: string;
}

const isMergeTicket = (value: unknown): value is MergeTicket =>
  isRecord(value) &&
  isString(value.id) &&
  isString(value.title) &&
  isBoolean(value.archived);

const isMergeWorkstream = (value: unknown): value is MergeWorkstream =>
  isRecord(value) &&
  isString(value.slug) &&
  isString(value.newSlug) &&
  isString(value.title);

const isMergeRefusal = (value: unknown): value is MergeRefusal =>
  isRecord(value) && isString(value.reason) && isString(value.message);

export const isMergePlan = (value: unknown): value is MergePlan =>
  isRecord(value) &&
  isString(value.source) &&
  isString(value.target) &&
  isString(value.sourceDisplayName) &&
  isString(value.targetDisplayName) &&
  isString(value.sourceKey) &&
  isString(value.targetKey) &&
  isNumber(value.liveTickets) &&
  isNumber(value.archivedTickets) &&
  isArrayOf(isMergeTicket)(value.tickets) &&
  isArrayOf(isMergeWorkstream)(value.workstreams) &&
  isStringArray(value.repos) &&
  isStringArray(value.formerKeys) &&
  isStringArray(value.keys) &&
  isString(value.image) &&
  isStringArray(value.kept) &&
  isString(value.keptIn) &&
  isStringArray(value.warnings) &&
  isArrayOf(isMergeRefusal)(value.refusals) &&
  isString(value.token);

const mergePath = (project: string) =>
  `/api/projects/${segment(project)}/merge`;

export function fetchMergePlan(
  fetcher: AuthenticatedFetch,
  project: string,
  target: string,
  signal?: AbortSignal,
) {
  return getJSON(
    fetcher,
    `${mergePath(project)}?target=${encodeURIComponent(target)}`,
    isMergePlan,
    "Merge preview was invalid",
    signal,
  );
}

export async function mergeProject(
  fetcher: AuthenticatedFetch,
  project: string,
  target: string,
  token: string,
) {
  await sendJSON(fetcher, "POST", mergePath(project), { target, token });
}

import { type ReactNode, useEffect, useState } from "react";

import type { ProjectSummary } from "../../api/board";
import { ApiError, type AuthenticatedFetch } from "../../api/client";
import { fetchMergePlan, type MergePlan, mergeProject } from "../../api/merge";
import { Button } from "../../components/Button";
import { Dialog } from "../../components/Dialog";
import { FormField, Select } from "../../components/Field";
import { LoadError } from "../../components/LoadError";
import { StateNote } from "../../components/StateNote";
import { messageOf } from "../../model/errors";

const plural = (n: number, one: string, many: string) =>
  `${n} ${n === 1 ? one : many}`;

// mergeTargets are the projects a project can be merged into: every other
// project with a key of its own, by name. The server decides; this only
// keeps the list to choices that can work.
export const mergeTargets = (projects: ProjectSummary[], source: string) =>
  projects
    .filter((project) => project.name !== source && !project.keyDerived)
    .sort((a, b) =>
      a.displayName.localeCompare(b.displayName, undefined, {
        sensitivity: "base",
      }),
    );

// MergeProjectDialog merges a project into another (FH-207): the person
// chooses the target, reads the store's preview (what moves, workstreams
// renamed, repositories added, the keys the target will own and the files
// kept and where) or why the merge cannot be made, and
// merges with the preview's token. When the board changed since the
// preview, the preview is read again before anything is merged.
export function MergeProjectDialog({
  fetcher,
  project,
  projects,
  onClose,
  onMerged,
}: {
  fetcher: AuthenticatedFetch;
  project: string;
  projects: ProjectSummary[];
  onClose(): void;
  onMerged(plan: MergePlan): void;
}) {
  const source = projects.find((item) => item.name === project);
  const name = source?.displayName ?? project;
  const targets = mergeTargets(projects, project);
  const [target, setTarget] = useState("");
  const [plan, setPlan] = useState<MergePlan | null>(null);
  const [loadError, setLoadError] = useState("");
  const [error, setError] = useState("");
  const [changed, setChanged] = useState(false);
  const [busy, setBusy] = useState(false);
  // tries counts the preview's loads; a stale merge or Try again adds one.
  const [tries, setTries] = useState(0);

  // biome-ignore lint/correctness/useExhaustiveDependencies: tries is a reload trigger.
  useEffect(() => {
    setLoadError("");
    if (!target) {
      setPlan(null);
      return;
    }
    const controller = new AbortController();
    fetchMergePlan(fetcher, project, target, controller.signal)
      .then(setPlan)
      .catch((reason: unknown) => {
        if (controller.signal.aborted) return;
        setPlan(null);
        setLoadError(messageOf(reason, "The request failed"));
      });
    return () => controller.abort();
  }, [fetcher, project, target, tries]);

  const choose = (next: string) => {
    setTarget(next);
    setPlan(null);
    setChanged(false);
    setError("");
  };

  const shown = plan && plan.target === target ? plan : null;
  const ready = !!shown && shown.refusals.length === 0 && !!shown.token;
  const confirm = async () => {
    if (!shown || !ready || busy) return;
    setBusy(true);
    setError("");
    try {
      await mergeProject(fetcher, project, shown.target, shown.token);
      onMerged(shown);
    } catch (reason) {
      if (reason instanceof ApiError && reason.code === "conflict") {
        setChanged(true);
        setPlan(null);
        setTries((count) => count + 1);
      } else if (
        reason instanceof ApiError &&
        reason.code === "merge_refused"
      ) {
        setPlan(null);
        setTries((count) => count + 1);
      } else {
        setError(messageOf(reason, "The request failed"));
      }
      setBusy(false);
    }
  };

  return (
    <Dialog
      title={`Merge ${name} into…`}
      onClose={onClose}
      wide
      actions={
        <>
          <Button onClick={onClose}>Keep them apart</Button>
          {ready ? (
            <Button variant="primary" disabled={busy} onClick={confirm}>
              {busy ? "Merging…" : `Merge into ${shown.targetDisplayName}`}
            </Button>
          ) : null}
        </>
      }
    >
      <div className="flex flex-col gap-4">
        {targets.length === 0 ? (
          <p className="text-ink-muted">
            There is no other project with a key of its own to merge {name}{" "}
            into. Give the project you want to keep a key first.
          </p>
        ) : (
          <FormField
            label="Merge into"
            hint={`${name}'s tickets, workstreams and history join the project you choose, keeping their ids.`}
          >
            <Select value={target} onChange={choose} autoFocus>
              <option value="">Choose a project…</option>
              {targets.map((item) => (
                <option key={item.name} value={item.name}>
                  {item.displayName} ({item.key})
                </option>
              ))}
            </Select>
          </FormField>
        )}
        {target && !shown && !loadError ? (
          <p className="text-ink-muted">Checking the merge…</p>
        ) : null}
        {loadError ? (
          <LoadError
            error={loadError}
            onRetry={() => setTries((count) => count + 1)}
          />
        ) : null}
        {changed && shown ? (
          <StateNote kind="warning">
            The board changed since you opened this preview. It is up to date
            now; read it, then merge again.
          </StateNote>
        ) : null}
        {shown ? <MergePreview plan={shown} /> : null}
        {error ? (
          <p role="alert" className="text-danger">
            {error}
          </p>
        ) : null}
      </div>
    </Dialog>
  );
}

// MergePreview says what merging does, or why it cannot be made, from the
// store's plan.
export function MergePreview({ plan }: { plan: MergePlan }) {
  if (plan.refusals.length > 0)
    return (
      <section
        aria-label="Why it cannot be merged"
        className="flex flex-col gap-1.5"
      >
        <p>
          {plan.sourceDisplayName} cannot be merged into{" "}
          {plan.targetDisplayName} now:
        </p>
        {plan.refusals.map((refusal) => (
          <StateNote key={refusal.message} kind="blocked">
            {refusal.message}
          </StateNote>
        ))}
      </section>
    );
  const renamed = plan.workstreams.filter(
    (workstream) => workstream.newSlug !== workstream.slug,
  );
  const moved = [
    plural(plan.liveTickets, "ticket", "tickets"),
    plan.archivedTickets > 0
      ? plural(plan.archivedTickets, "archived ticket", "archived tickets")
      : "",
  ]
    .filter(Boolean)
    .join(" and ");
  return (
    <div className="flex flex-col gap-4">
      <p>
        Merging moves {moved} and{" "}
        {plural(plan.workstreams.length, "workstream", "workstreams")} from{" "}
        {plan.sourceDisplayName} into {plan.targetDisplayName}, with their
        files, reviews and history. Ticket ids stay as they are:{" "}
        {plan.targetDisplayName} will own the keys{" "}
        <span className="font-semibold">{plan.keys.join(", ")}</span>, and new
        tickets get {plan.targetKey} ids.
      </p>
      {renamed.length > 0 ? (
        <PreviewList title="Workstreams renamed">
          {renamed.map((workstream) => (
            <li key={workstream.slug}>
              {workstream.title}:{" "}
              <code className="font-mono text-xs">{workstream.slug}</code>{" "}
              becomes{" "}
              <code className="font-mono text-xs">{workstream.newSlug}</code>
            </li>
          ))}
        </PreviewList>
      ) : null}
      {plan.repos.length > 0 ? (
        <PreviewList title="Repositories added">
          {plan.repos.map((repo) => (
            <li key={repo} className="font-mono text-xs break-all">
              {repo}
            </li>
          ))}
        </PreviewList>
      ) : null}
      {plan.image ? (
        <p>
          {plan.targetDisplayName} has no badge picture, so it takes{" "}
          {plan.sourceDisplayName}'s.
        </p>
      ) : null}
      {plan.kept.length > 0 ? (
        <PreviewList
          title="Files kept"
          note={`These other files in ${plan.sourceDisplayName}'s folder move to ${plan.keptIn} in the board folder.`}
        >
          {plan.kept.map((file) => (
            <li key={file} className="font-mono text-xs break-all">
              {file}
            </li>
          ))}
        </PreviewList>
      ) : null}
      {plan.warnings.length > 0 ? (
        <div className="flex flex-col gap-1.5">
          {plan.warnings.map((warning) => (
            <StateNote key={warning} kind="warning">
              {warning}
            </StateNote>
          ))}
        </div>
      ) : null}
      <p className="text-xs text-ink-muted">
        {plan.sourceDisplayName} is then gone from the board: its folder is
        removed and a merge cannot be undone.
      </p>
    </div>
  );
}

function PreviewList({
  title,
  note,
  children,
}: {
  title: string;
  note?: string;
  children: ReactNode;
}) {
  return (
    <section aria-label={title}>
      <h3 className="mb-1 heading-cut">{title}</h3>
      {note ? <p className="mb-1 text-xs text-ink-muted">{note}</p> : null}
      <ul className="flex flex-col gap-1">{children}</ul>
    </section>
  );
}

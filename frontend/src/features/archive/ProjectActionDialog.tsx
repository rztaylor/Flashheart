import { useState } from "react";

import type { ProjectSummary } from "../../api/board";
import type { AuthenticatedFetch } from "../../api/client";
import type { MergePlan } from "../../api/merge";
import { Dialog } from "../../components/Dialog";
import { Icon } from "../../components/Icon";
import { KeyBadge } from "../../components/KeyBadge";
import { ArchiveProjectDialog } from "./ArchiveProjectDialog";
import { MergeProjectDialog } from "./MergeProjectDialog";

export type ProjectAction = "merge" | "archive";

// ProjectActionDialog is Merge project into… and Archive project… from the
// Settings menu (FH-223): it asks which project first when none is being
// viewed, then opens that action's dialog.
export function ProjectActionDialog({
  fetcher,
  action,
  project,
  projects,
  onClose,
  onMerged,
  onArchived,
}: {
  fetcher: AuthenticatedFetch;
  action: ProjectAction;
  // project is the one being viewed, if any.
  project?: string;
  projects: ProjectSummary[];
  onClose(): void;
  onMerged(plan: MergePlan): void;
  onArchived(name: string, displayName: string): void;
}) {
  const [chosen, setChosen] = useState(project);
  if (!chosen)
    return (
      <ChooseProjectDialog
        title={
          action === "merge" ? "Merge which project?" : "Archive which project?"
        }
        note={
          action === "merge"
            ? "Choose the project to merge into another. You choose the other one next."
            : "Choose the project to take off the board. You can restore it later."
        }
        projects={projects}
        onChoose={setChosen}
        onClose={onClose}
      />
    );
  return action === "merge" ? (
    <MergeProjectDialog
      fetcher={fetcher}
      project={chosen}
      projects={projects}
      onClose={onClose}
      onMerged={onMerged}
    />
  ) : (
    <ArchiveProjectDialog
      fetcher={fetcher}
      project={chosen}
      onClose={onClose}
      onArchived={(displayName) => onArchived(chosen, displayName)}
    />
  );
}

function ChooseProjectDialog({
  title,
  note,
  projects,
  onChoose,
  onClose,
}: {
  title: string;
  note: string;
  projects: ProjectSummary[];
  onChoose(name: string): void;
  onClose(): void;
}) {
  const sorted = [...projects].sort((a, b) =>
    a.displayName.localeCompare(b.displayName, undefined, {
      sensitivity: "base",
    }),
  );
  return (
    <Dialog title={title} onClose={onClose}>
      <p className="mb-3 text-ink-muted">{note}</p>
      <ul className="divide-y divide-rule overflow-hidden rounded-panel border border-rule bg-card">
        {sorted.map((project, index) => (
          <li key={project.name}>
            <button
              type="button"
              data-autofocus={index === 0 ? "" : undefined}
              onClick={() => onChoose(project.name)}
              className="flex w-full items-center gap-3 px-3 py-2 text-left transition-colors hover:bg-well focus-visible:-outline-offset-2"
            >
              <KeyBadge image={project.image}>{project.key}</KeyBadge>
              <span className="min-w-0 flex-1 truncate font-semibold">
                {project.displayName}
              </span>
              <Icon
                name="chevronDown"
                size={14}
                className="-rotate-90 text-ink-muted"
              />
            </button>
          </li>
        ))}
      </ul>
    </Dialog>
  );
}

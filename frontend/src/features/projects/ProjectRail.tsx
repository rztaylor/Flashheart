import {
  type KeyboardEvent,
  type ReactNode,
  type RefObject,
  useLayoutEffect,
  useRef,
  useState,
} from "react";

import { COLUMNS, type ProjectSummary } from "../../api/board";
import { noRuns, type RunCounts } from "../../api/runs";
import { Icon } from "../../components/Icon";
import { NeedsYouCount } from "../../components/NeedsYou";
import {
  fitProjects,
  projectColours,
  RECENT_DAYS,
  railCapacity,
  splitProjects,
} from "../../model/projectRail";
import type { Scope } from "../../model/scopes";
import { type BadgeFacts, badgeName, plural, projectFacts } from "./badgeName";
import { NameWave, type WaveRow } from "./NameWave";
import { ProjectMark, RepairMark } from "./ProjectMark";
import { ProjectPopout } from "./ProjectPopout";

interface ProjectRailProps {
  projects: ProjectSummary[];
  // runs are every project's run counts, from the server (All projects).
  runs?: RunCounts;
  scope: Scope;
  onSelect(scope: Scope): void;
}

// The ids of the rows that are not projects; a folder cannot hold a slash.
const allRow = "/all";
const moreRow = "/more";
const olderRow = "/older";

// Rows are 32px tall and shrink to 24px (the smallest target WCAG 2.5.8
// allows); active projects that still do not fit go into a pop-out.
const rowSize = "relative h-8 min-h-6 shrink";

// useHeight is an element's height in pixels, kept up to date; undefined
// until it is known.
function useHeight(element: RefObject<HTMLElement | null>) {
  const [height, setHeight] = useState<number>();
  useLayoutEffect(() => {
    const target = element.current;
    if (!target) return;
    const measure = () => setHeight(target.clientHeight || undefined);
    measure();
    if (typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver(measure);
    observer.observe(target);
    return () => observer.disconnect();
  }, [element]);
  return height;
}

// ProjectRail is the frame's thin column beside the view (FH-150, FH-230):
// All projects, then the projects changed in the last 30 days, most recently
// active first (PRJ-6, ui-layout.md §1), those that do not fit in a pop-out
// after the last that does, and, apart at its foot, a pop-out with the older
// ones.
// A mark shows only what needs the user, its Needs you count and a repair
// mark. Full names come out beside the rail in a wave as the mouse or focus
// passes; the counts are in each button's accessible name.
export function ProjectRail({
  projects,
  runs,
  scope,
  onSelect,
}: ProjectRailProps) {
  const rail = useRef<HTMLElement>(null);
  const height = useHeight(rail);
  const [popoutOpen, setPopoutOpen] = useState(false);
  const current = scope.kind === "project" ? scope.project : undefined;
  const { recent, older } = splitProjects(projects, current);
  const { shown, extra } = fitProjects(
    recent,
    railCapacity(height, older.length > 0),
    current,
  );
  const colours = projectColours(projects.map((project) => project.name));
  const sum = (of: (project: ProjectSummary) => number) =>
    projects.reduce((total, project) => total + of(project), 0);
  const counts = Object.fromEntries(
    COLUMNS.map((column) => [
      column.id,
      sum((project) => project.counts[column.id]),
    ]),
  ) as ProjectSummary["counts"];

  const moreName = `${extra.length} more active projects`;
  const olderName = `Older projects (${older.length})`;
  const rows: WaveRow[] = [
    { id: allRow, name: "All projects" },
    ...shown.map((project) => ({
      id: project.name,
      name: project.displayName,
      code: project.image ? project.key : undefined,
    })),
    ...(extra.length > 0 ? [{ id: moreRow, name: moreName }] : []),
    ...(older.length > 0 ? [{ id: olderRow, name: olderName }] : []),
  ];
  const buttons = () =>
    [
      ...(rail.current?.querySelectorAll<HTMLElement>("[data-rail-row]") ?? []),
    ].map((row) => row.querySelector("button"));
  const pick = (id: string) =>
    buttons()[rows.findIndex((row) => row.id === id)]?.click();

  const popout = {
    colours,
    onOpenChange: setPopoutOpen,
    onSelect: (project: string) => onSelect({ kind: "project", project }),
  };

  // The arrow keys, Home and End move between the rows.
  const onKeyDown = (event: KeyboardEvent) => {
    if (popoutOpen || event.altKey || event.ctrlKey || event.metaKey) return;
    const list = buttons();
    const at = list.indexOf(document.activeElement as HTMLButtonElement);
    const last = list.length - 1;
    const to = {
      ArrowDown: Math.min(at + 1, last),
      ArrowUp: Math.max(at - 1, 0),
      Home: 0,
      End: last,
    }[event.key];
    if (at < 0 || to === undefined) return;
    event.preventDefault();
    list[to]?.focus();
  };

  return (
    <nav
      ref={rail}
      aria-label="Projects"
      onKeyDown={onKeyDown}
      className="relative z-30 flex h-full flex-col bg-rail pb-1 text-on-rail"
    >
      <ul className="flex min-h-0 flex-col overflow-x-hidden pt-1.5 overflow-y-auto [scrollbar-width:none]">
        <li data-rail-row className={rowSize}>
          <RailBadge
            active={scope.kind === "all"}
            title="All projects"
            subtitle={plural(projects.length, "project", "projects")}
            counts={counts}
            blocked={sum((project) => project.blocked)}
            repair={sum((project) => project.needsRepair)}
            runs={runs ?? noRuns}
            onClick={() => onSelect({ kind: "all" })}
          >
            <span className="relative grid h-5.5 w-9 place-items-center">
              <Icon name="board" size={14} />
              {projects.some((project) => project.needsRepair > 0) ? (
                <RepairMark />
              ) : null}
            </span>
          </RailBadge>
        </li>
        <li
          aria-hidden="true"
          className="mx-2 my-1 shrink-0 border-t border-rail-rule"
        />
        {shown.map((project) => (
          <li key={project.name} data-rail-row className={rowSize}>
            <RailBadge
              active={current === project.name}
              {...projectFacts(project)}
              onClick={() =>
                onSelect({ kind: "project", project: project.name })
              }
            >
              <ProjectMark
                code={project.key}
                image={project.image}
                colour={colours.get(project.name) ?? 0}
                repair={project.needsRepair > 0}
              />
            </RailBadge>
          </li>
        ))}
      </ul>
      {extra.length > 0 ? (
        <div data-rail-row className={rowSize}>
          <ProjectPopout
            name={moreName}
            icon="more"
            note="Active projects that do not fit"
            projects={extra}
            {...popout}
          />
        </div>
      ) : null}
      {older.length > 0 ? (
        <>
          {/* The gap that sets the older projects apart, at the rail's foot. */}
          <div className="min-h-7.5 grow" />
          <div
            aria-hidden="true"
            data-older-divider
            className="mx-2 mb-1 shrink-0 border-t border-rail-rule"
          />
          <div data-rail-row className="relative h-8 shrink-0">
            <ProjectPopout
              name={olderName}
              icon="history"
              note={`No changes for ${RECENT_DAYS} days`}
              projects={older}
              {...popout}
            />
          </div>
        </>
      ) : null}
      <NameWave rail={rail} rows={rows} paused={popoutOpen} onPick={pick} />
    </nav>
  );
}

interface RailBadgeProps extends BadgeFacts {
  active: boolean;
  onClick(): void;
  // children is the mark.
  children: ReactNode;
}

function RailBadge({ active, onClick, children, ...facts }: RailBadgeProps) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-label={badgeName(facts)}
      aria-current={active ? "page" : undefined}
      className="grid size-full place-items-center focus-visible:-outline-offset-2"
    >
      {active ? (
        <span
          aria-hidden="true"
          className="absolute inset-y-1 left-0 w-[3px] rounded-r-full bg-action"
        />
      ) : null}
      <span data-rail-mark className="relative">
        {children}
        {facts.runs.needsYouShown > 0 ? (
          <NeedsYouCount count={facts.runs.needsYouShown} size="sm" />
        ) : null}
      </span>
    </button>
  );
}

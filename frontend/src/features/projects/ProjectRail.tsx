import {
  type KeyboardEvent,
  type ReactNode,
  type RefObject,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from "react";

import { COLUMNS, type ProjectSummary } from "../../api/board";
import type { OlderAfter, ProjectNames } from "../../api/preferences";
import { noRuns, type RunCounts } from "../../api/runs";
import { Icon } from "../../components/Icon";
import { NeedsYouCount } from "../../components/NeedsYou";
import {
  fitProjects,
  matchProjects,
  olderAfterNames,
  projectColours,
  railCapacity,
  splitProjects,
} from "../../model/projectRail";
import type { Scope } from "../../model/scopes";
import { type BadgeFacts, badgeName, plural, projectFacts } from "./badgeName";
import { NameWave, type WaveRow } from "./NameWave";
import { ProjectMark, RepairMark } from "./ProjectMark";
import { ProjectPopout } from "./ProjectPopout";
import { ListName, RailMark, RowName } from "./RailRow";
import { useSlideOut } from "./useSlideOut";

interface ProjectRailProps {
  projects: ProjectSummary[];
  // runs are every project's run counts, from the server (All projects).
  runs?: RunCounts;
  scope: Scope;
  // names is how full names come out: a slide-out list or a wave.
  names: ProjectNames;
  // olderAfter is how long without changes makes a project an older one.
  olderAfter: OlderAfter;
  onSelect(scope: Scope): void;
}

// The ids of the rows that are not projects; a folder cannot hold a slash.
const allRow = "/all";
const moreRow = "/more";
const olderRow = "/older";

// Project rows are 36px tall and shrink to 28px, a 26px mark's; active projects that
// still do not fit go into a pop-out.
const rowSize = "relative h-9 min-h-7 shrink";

// A letter or digit typed while the list is out filters it.
const typed = /^[\p{L}\p{N}]$/u;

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
// All projects, then the projects changed in the chosen time, most recently
// active first (PRJ-6, ui-layout.md §1), those that do not fit in a pop-out
// after the last that does, and, apart at its foot, a pop-out with the older
// ones.
// A mark shows only what needs the user, its Needs you count and a repair
// mark. Full names come out as the mouse or focus reaches the rail, which
// slides out over the view as a list with a filter (FH-232) or, as the user
// chose, in a wave beside it; the counts are in each button's accessible
// name.
export function ProjectRail({
  projects,
  runs,
  scope,
  names,
  olderAfter,
  onSelect,
}: ProjectRailProps) {
  const rail = useRef<HTMLElement>(null);
  const height = useHeight(rail);
  const [popoutOpen, setPopoutOpen] = useState(false);
  const current = scope.kind === "project" ? scope.project : undefined;
  const { recent, older } = splitProjects(projects, current, olderAfter);
  const list = useSlideOut(rail, { enabled: names === "list", popoutOpen });
  const { open, dismiss, focusQuietly } = list;
  const filter = useRef<HTMLInputElement>(null);
  const [text, setText] = useState("");
  if (!open && text) setText("");
  const filtering = open && text.trim() !== "";
  const fitted = fitProjects(
    recent,
    railCapacity(height, older.length > 0),
    current,
  );
  // The filter looks in every project, so nothing is left for the pop-outs.
  const shown = filtering ? matchProjects(projects, text) : fitted.shown;
  const extra = filtering ? [] : fitted.extra;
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

  const choose = (to: Scope) => {
    dismiss();
    onSelect(to);
  };
  const popout = {
    colours,
    named: open,
    onOpenChange: setPopoutOpen,
    onSelect: (project: string) => choose({ kind: "project", project }),
  };

  // Enter in the filter opens the first project found; once that is on
  // screen the keyboard goes on from its mark.
  const chosen = useRef<string>(undefined);
  const chooseFirst = () => {
    const first = filtering ? shown[0] : undefined;
    if (!first) return;
    chosen.current = first.name;
    choose({ kind: "project", project: first.name });
  };
  useEffect(() => {
    if (open || !chosen.current || chosen.current !== current) return;
    chosen.current = undefined;
    focusQuietly(
      rail.current?.querySelector<HTMLElement>("[aria-current=page]"),
    );
  });

  // Typing goes to the filter, from the rail or when nothing has the
  // keyboard, and never from another field. Escape closes the list, and
  // whatever else has the keyboard hears it too.
  useEffect(() => {
    if (!open || popoutOpen) return;
    const onKey = (event: globalThis.KeyboardEvent) => {
      if (event.defaultPrevented) return;
      const active = document.activeElement;
      const inFilter = active === filter.current;
      const free = active === document.body || rail.current?.contains(active);
      if (event.key === "Escape") {
        if (free) event.preventDefault();
        if (inFilter)
          focusQuietly(rail.current?.querySelector<HTMLElement>("button"));
        dismiss();
      } else if (
        typed.test(event.key) &&
        !(event.altKey || event.ctrlKey || event.metaKey) &&
        !inFilter &&
        free
      )
        filter.current?.focus();
    };
    document.addEventListener("keydown", onKey, true);
    return () => document.removeEventListener("keydown", onKey, true);
  });

  // The arrow keys, Home and End move between the rows.
  const onKeyDown = (event: KeyboardEvent) => {
    if (popoutOpen || event.altKey || event.ctrlKey || event.metaKey) return;
    const targets = buttons();
    // The filter is on the first row; only the down arrow leaves it.
    const inFilter = document.activeElement === filter.current;
    if (inFilter && event.key !== "ArrowDown") return;
    const at = inFilter
      ? 0
      : targets.indexOf(document.activeElement as HTMLButtonElement);
    const last = targets.length - 1;
    const to = {
      ArrowDown: Math.min(at + 1, last),
      ArrowUp: Math.max(at - 1, 0),
      Home: 0,
      End: last,
    }[event.key];
    if (at < 0 || to === undefined) return;
    event.preventDefault();
    targets[to]?.focus();
  };

  return (
    <nav
      ref={rail}
      aria-label="Projects"
      onKeyDown={onKeyDown}
      {...(names === "list" ? list.handlers : {})}
      className="relative z-30 h-full text-on-rail"
    >
      {/* The rail itself, made wider over the view to show the names. */}
      <div
        data-rail-list={open ? "open" : undefined}
        className={`absolute inset-y-0 left-0 flex flex-col bg-rail pb-1 transition-[width] duration-150 ease-out-expo motion-reduce:transition-none ${
          open ? "w-68 shadow-popover" : "w-full"
        }`}
      >
        <ul className="flex min-h-0 flex-col overflow-x-hidden pt-1.5 overflow-y-auto [scrollbar-width:none]">
          <li data-rail-row className="relative h-9 shrink-0">
            <RailBadge
              active={scope.kind === "all"}
              title="All projects"
              subtitle={plural(projects.length, "project", "projects")}
              counts={counts}
              blocked={sum((project) => project.blocked)}
              repair={sum((project) => project.needsRepair)}
              runs={runs ?? noRuns}
              named={open}
              onClick={() => choose({ kind: "all" })}
            >
              <span className="relative grid h-6.5 w-9 place-items-center">
                <Icon name="board" size={16} />
                {projects.some((project) => project.needsRepair > 0) ? (
                  <RepairMark />
                ) : null}
              </span>
            </RailBadge>
            {open ? (
              <input
                ref={filter}
                type="search"
                aria-label="Filter projects"
                placeholder="Filter"
                value={text}
                onChange={(event) => setText(event.target.value)}
                onKeyDown={(event) => {
                  if (event.key === "Enter") chooseFirst();
                }}
                className="absolute inset-y-0.5 right-2 w-28 rounded-control border border-rule bg-card px-2 text-xs text-ink placeholder:text-ink-muted"
              />
            ) : null}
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
                named={open}
                code={project.image ? project.key : undefined}
                onClick={() =>
                  choose({ kind: "project", project: project.name })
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
          {shown.length === 0 && filtering ? (
            <li className="px-3 py-2 text-sm text-on-rail-muted">
              No project matches
            </li>
          ) : null}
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
        {older.length > 0 && !filtering ? (
          <>
            {/* The gap that sets the older projects apart, at the rail's foot. */}
            <div className="min-h-7.5 grow" />
            <div
              aria-hidden="true"
              data-older-divider
              className="mx-2 mb-1 shrink-0 border-t border-rail-rule"
            />
            <div data-rail-row className="relative h-9 shrink-0">
              <ProjectPopout
                name={olderName}
                icon="history"
                note={`No changes for ${olderAfterNames[olderAfter]}`}
                projects={older}
                {...popout}
              />
            </div>
          </>
        ) : null}
      </div>
      {names === "wave" ? (
        <NameWave rail={rail} rows={rows} paused={popoutOpen} onPick={pick} />
      ) : null}
    </nav>
  );
}

interface RailBadgeProps extends BadgeFacts {
  active: boolean;
  // named shows the name beside the mark, with code, the key an image
  // covers.
  named: boolean;
  code?: string;
  onClick(): void;
  // children is the mark.
  children: ReactNode;
}

function RailBadge({
  active,
  named,
  code,
  onClick,
  children,
  ...facts
}: RailBadgeProps) {
  return (
    <>
      <button
        type="button"
        onClick={onClick}
        aria-label={badgeName(facts)}
        aria-current={active ? "page" : undefined}
        className="block size-full hover:bg-on-rail/5 focus-visible:-outline-offset-2"
      >
        {active ? (
          <span
            aria-hidden="true"
            className="absolute inset-y-1 left-0 w-[3px] rounded-r-full bg-action"
          />
        ) : null}
        <RailMark>
          <span data-rail-mark className="relative">
            {children}
            {facts.runs.needsYouShown > 0 ? (
              <NeedsYouCount count={facts.runs.needsYouShown} size="sm" />
            ) : null}
          </span>
        </RailMark>
      </button>
      {named ? (
        <ListName current={active}>
          <RowName name={facts.title} code={code} />
        </ListName>
      ) : null}
    </>
  );
}

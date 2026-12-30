import type { ProjectSummary } from "../../api/board";
import { Icon, type IconName } from "../../components/Icon";
import { NeedsYouCount } from "../../components/NeedsYou";
import { Popover } from "../../components/Popover";
import { needsYouPhrase } from "../../model/runs";
import { badgeDetail, projectFacts } from "./badgeName";
import { ProjectMark, RepairMark } from "./ProjectMark";
import { ListName, RailMark, RowName } from "./RailRow";

interface ProjectPopoutProps {
  // name is the button's name before what needs the user, as in the wave.
  name: string;
  icon: IconName;
  // named shows the name beside the icon, in the slide-out list.
  named: boolean;
  // note is a line over the projects saying why they are here.
  note: string;
  projects: ProjectSummary[];
  colours: Map<string, number>;
  onOpenChange(open: boolean): void;
  onSelect(project: string): void;
}

// ProjectPopout is a row of the rail that holds projects (FH-230): the
// active ones that do not fit, or the older ones. Its button is a plain icon
// with no background, so it never looks like a project, and opens them with
// their marks and full names. The button says what inside needs the user or
// repair, so putting a project away never hides that.
export function ProjectPopout({
  name,
  icon,
  named,
  note,
  projects,
  colours,
  onOpenChange,
  onSelect,
}: ProjectPopoutProps) {
  const sum = (of: (project: ProjectSummary) => number) =>
    projects.reduce((total, project) => total + of(project), 0);
  const needsYou = sum((project) => project.runs.needsYouShown);
  const repair = sum((project) => project.needsRepair);
  const label = [
    name,
    ...(needsYou > 0 ? [`${needsYou} ${needsYouPhrase(needsYou)}`] : []),
    ...(repair > 0
      ? [`${repair} ${repair === 1 ? "needs repair" : "need repair"}`]
      : []),
  ].join(", ");
  return (
    <>
      <Popover
        label={label}
        variant="rail"
        onOpenChange={onOpenChange}
        button={
          <RailMark>
            <span data-rail-mark className="relative block">
              <span className="grid h-6.5 w-9 place-items-center text-on-rail-muted">
                <Icon name={icon} size={18} />
              </span>
              {repair > 0 ? <RepairMark /> : null}
              {needsYou > 0 ? (
                <NeedsYouCount count={needsYou} size="sm" />
              ) : null}
            </span>
          </RailMark>
        }
      >
        {(close) => (
          <div className="w-96 p-1.5">
            <p className="px-1.5 pb-2 text-xs text-ink-muted">{note}</p>
            <ul className="grid grid-cols-4 gap-1">
              {projects.map((project) => (
                <li key={project.name}>
                  <button
                    type="button"
                    onClick={() => {
                      close();
                      onSelect(project.name);
                    }}
                    className="relative flex h-full w-full flex-col items-center gap-1.5 rounded-control px-1 py-2.5 text-center text-xs transition-colors hover:bg-select-surface"
                  >
                    <span aria-hidden="true" className="relative">
                      <ProjectMark
                        size="lg"
                        code={project.key}
                        image={project.image}
                        colour={colours.get(project.name) ?? 0}
                        repair={project.needsRepair > 0}
                      />
                      {project.runs.needsYouShown > 0 ? (
                        <NeedsYouCount count={project.runs.needsYouShown} />
                      ) : null}
                    </span>
                    <span className="w-full [overflow-wrap:anywhere]">
                      {project.displayName}
                    </span>
                    <span className="sr-only">
                      {badgeDetail(projectFacts(project))}
                    </span>
                  </button>
                </li>
              ))}
            </ul>
          </div>
        )}
      </Popover>
      {named ? (
        <ListName>
          <RowName name={name} />
        </ListName>
      ) : null}
    </>
  );
}

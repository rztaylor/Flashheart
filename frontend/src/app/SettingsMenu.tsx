import type { ThemePreference } from "../api/info";
import type { ProjectNames } from "../api/preferences";
import { Icon } from "../components/Icon";
import { Menu } from "../components/Menu";

const themes: { value: ThemePreference; label: string }[] = [
  { value: "system", label: "System" },
  { value: "light", label: "Light" },
  { value: "dark", label: "Dark" },
];

const projectNameStyles: { value: ProjectNames; label: string }[] = [
  { value: "list", label: "List" },
  { value: "wave", label: "Wave" },
];

// SettingsMenu is the band's gear (FH-149, FH-223): the theme and how the
// rail shows project names (FH-232), saved with the other preferences (CFG-2), merging or archiving a project, and About
// Flashheart. Per-view settings stay in the Board's View options.
export function SettingsMenu({
  theme,
  onTheme,
  projectNames,
  onProjectNames,
  hasProjects,
  onMerge,
  onArchive,
  onAbout,
}: {
  theme: ThemePreference;
  onTheme(theme: ThemePreference): void;
  projectNames: ProjectNames;
  onProjectNames(names: ProjectNames): void;
  // hasProjects is false while there is no project to merge or archive.
  hasProjects: boolean;
  onMerge(): void;
  onArchive(): void;
  onAbout(): void;
}) {
  return (
    <Menu<ThemePreference | ProjectNames>
      label="Settings"
      button={<Icon name="settings" size={18} />}
      entries={[
        {
          kind: "choice",
          label: "Theme",
          icon: "half",
          value: theme,
          options: themes,
          onChange: (value) => onTheme(value as ThemePreference),
        },
        {
          kind: "choice",
          label: "Project names",
          icon: "list",
          value: projectNames,
          options: projectNameStyles,
          onChange: (value) => onProjectNames(value as ProjectNames),
        },
        { kind: "rule", id: "projects" },
        {
          kind: "action",
          label: "Merge project into…",
          icon: "merge",
          disabled: !hasProjects,
          onSelect: onMerge,
        },
        {
          kind: "action",
          label: "Archive project…",
          icon: "archive",
          disabled: !hasProjects,
          onSelect: onArchive,
        },
        { kind: "rule", id: "about" },
        {
          kind: "action",
          label: "About Flashheart",
          icon: "info",
          onSelect: onAbout,
        },
      ]}
    />
  );
}

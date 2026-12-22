import type { ThemePreference } from "../api/info";
import { Icon } from "../components/Icon";
import { Menu } from "../components/Menu";

const themes: { value: ThemePreference; label: string }[] = [
  { value: "system", label: "System" },
  { value: "light", label: "Light" },
  { value: "dark", label: "Dark" },
];

// SettingsMenu is the band's gear (FH-149, FH-223): the theme, saved with
// the other preferences (CFG-2), merging or archiving a project, and About
// Flashheart. Per-view settings stay in the Board's View options.
export function SettingsMenu({
  theme,
  onTheme,
  hasProjects,
  onMerge,
  onArchive,
  onAbout,
}: {
  theme: ThemePreference;
  onTheme(theme: ThemePreference): void;
  // hasProjects is false while there is no project to merge or archive.
  hasProjects: boolean;
  onMerge(): void;
  onArchive(): void;
  onAbout(): void;
}) {
  return (
    <Menu
      label="Settings"
      button={<Icon name="settings" size={18} />}
      entries={[
        {
          kind: "choice",
          label: "Theme",
          icon: "half",
          value: theme,
          options: themes,
          onChange: onTheme,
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

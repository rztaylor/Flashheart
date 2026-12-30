import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import type { ThemePreference } from "../api/info";
import { AboutDialog } from "./AboutDialog";
import { SettingsMenu } from "./SettingsMenu";

function setup({
  theme = "system",
  hasProjects = true,
}: {
  theme?: ThemePreference;
  hasProjects?: boolean;
} = {}) {
  const user = userEvent.setup();
  const on = {
    theme: vi.fn(),
    names: vi.fn(),
    older: vi.fn(),
    merge: vi.fn(),
    archive: vi.fn(),
    about: vi.fn(),
  };
  render(
    <>
      <SettingsMenu
        theme={theme}
        onTheme={on.theme}
        projectNames="list"
        onProjectNames={on.names}
        olderAfter="30d"
        onOlderAfter={on.older}
        hasProjects={hasProjects}
        onMerge={on.merge}
        onArchive={on.archive}
        onAbout={on.about}
      />
      <button type="button">Quit</button>
    </>,
  );
  const gear = screen.getByRole("button", { name: "Settings" });
  const item = (name: RegExp | string) =>
    screen.getByRole("menuitem", { name });
  return { user, on, gear, item };
}

const focused = () => document.activeElement?.textContent;

// The band's Settings menu (FH-149, FH-223).
describe("SettingsMenu", () => {
  it("is a closed gear button named Settings, its name also its tooltip", () => {
    const { gear } = setup();
    expect(gear.getAttribute("aria-haspopup")).toBe("menu");
    expect(gear.getAttribute("aria-expanded")).toBe("false");
    expect(gear.getAttribute("title")).toBe("Settings");
    expect(screen.queryByRole("menu")).toBeNull();
  });

  it("lists Theme, Project names, Older projects, merge, archive and About", async () => {
    const { user, gear } = setup({ theme: "dark" });
    await user.click(gear);
    expect(
      screen.getAllByRole("menuitem").map((item) => item.textContent),
    ).toEqual([
      "ThemeDark",
      "Project namesList",
      "Older projects1 month",
      "Merge project into…",
      "Archive project…",
      "About Flashheart",
    ]);
  });

  it("offers project names as a slide-out list or a wave (FH-232)", async () => {
    const { user, gear, on, item } = setup();
    await user.click(gear);
    await user.click(item(/^Project names/));
    expect(
      screen
        .getAllByRole("menuitemradio")
        .map((choice) => [
          choice.textContent,
          choice.getAttribute("aria-checked"),
        ]),
    ).toEqual([
      ["List", "true"],
      ["Wave", "false"],
    ]);
    await user.click(screen.getByRole("menuitemradio", { name: "Wave" }));
    expect(on.names).toHaveBeenCalledWith("wave");
  });

  it("offers five times until a project is an older one (FH-234)", async () => {
    const { user, gear, on, item } = setup();
    await user.click(gear);
    await user.click(item(/^Older projects/));
    expect(
      screen
        .getAllByRole("menuitemradio")
        .map((choice) => [
          choice.textContent,
          choice.getAttribute("aria-checked"),
        ]),
    ).toEqual([
      ["7 days", "false"],
      ["14 days", "false"],
      ["1 month", "true"],
      ["3 months", "false"],
      ["1 year", "false"],
    ]);
    await user.click(screen.getByRole("menuitemradio", { name: "7 days" }));
    expect(on.older).toHaveBeenCalledWith("7d");
  });

  it.each([
    ["Merge project into…", "merge"],
    ["Archive project…", "archive"],
    ["About Flashheart", "about"],
  ] as const)("%s closes the menu back on the gear", async (name, action) => {
    const { user, gear, on, item } = setup();
    await user.click(gear);
    await user.click(item(name));
    expect(on[action]).toHaveBeenCalledOnce();
    expect(screen.queryByRole("menu")).toBeNull();
    expect(document.activeElement).toBe(gear);
  });

  it("cannot merge or archive with no project on the board", async () => {
    const { user, gear, on, item } = setup({ hasProjects: false });
    await user.click(gear);
    expect(item("Merge project into…").getAttribute("aria-disabled")).toBe(
      "true",
    );
    await user.click(item("Merge project into…"));
    await user.click(item("Archive project…"));
    expect(on.merge).not.toHaveBeenCalled();
    expect(on.archive).not.toHaveBeenCalled();
  });

  it("marks the current theme in its submenu and stays open on a choice", async () => {
    const { user, gear, on, item } = setup({ theme: "dark" });
    await user.click(gear);
    await user.click(item(/^Theme/));
    const dark = screen.getByRole("menuitemradio", { name: "Dark" });
    expect(dark.getAttribute("aria-checked")).toBe("true");
    expect(document.activeElement).toBe(dark);
    await user.click(screen.getByRole("menuitemradio", { name: "Light" }));
    expect(on.theme).toHaveBeenCalledWith("light");
    expect(gear.getAttribute("aria-expanded")).toBe("true");
  });

  it("moves by the arrow keys, Home and End, round the ends", async () => {
    const { user, gear } = setup();
    gear.focus();
    await user.keyboard("{Enter}");
    expect(focused()).toContain("Theme");
    await user.keyboard("{ArrowUp}");
    expect(focused()).toBe("About Flashheart");
    await user.keyboard("{ArrowDown}");
    expect(focused()).toContain("Theme");
    await user.keyboard("{End}");
    expect(focused()).toBe("About Flashheart");
    await user.keyboard("{Home}{ArrowDown}");
    expect(focused()).toContain("Project names");
  });

  it("opens and leaves the submenu by keyboard, Escape one step at a time", async () => {
    const { user, gear, on } = setup();
    gear.focus();
    await user.keyboard("{ArrowDown}{ArrowRight}");
    expect(focused()).toBe("System");
    await user.keyboard("{ArrowDown}{Enter}");
    expect(on.theme).toHaveBeenCalledWith("light");
    await user.keyboard("{ArrowLeft}");
    expect(focused()).toContain("Theme");
    await user.keyboard("{Enter}");
    expect(focused()).toBe("System");
    await user.keyboard("{Escape}");
    expect(focused()).toContain("Theme");
    expect(gear.getAttribute("aria-expanded")).toBe("true");
    await user.keyboard("{Escape}");
    expect(gear.getAttribute("aria-expanded")).toBe("false");
    expect(document.activeElement).toBe(gear);
  });

  it("closes on Tab, going on from the gear, and on a click outside", async () => {
    const { user, gear } = setup();
    await user.click(gear);
    await user.tab();
    expect(screen.queryByRole("menu")).toBeNull();
    const quit = screen.getByRole("button", { name: "Quit" });
    expect(document.activeElement).toBe(quit);
    await user.click(gear);
    await user.click(quit);
    expect(screen.queryByRole("menu")).toBeNull();
  });
});

describe("AboutDialog", () => {
  const root = "/Users/someone/reports/Kanban";

  it("shows the version, build, agent protocol and board root", () => {
    render(
      <AboutDialog
        root={root}
        info={{
          status: "ready",
          info: {
            name: "Flashheart",
            version: "0.9.0",
            commit: "abc1234",
            buildDate: "2026-10-13",
            protocolVersion: 2,
            root,
            theme: "system",
            answers: true,
          },
        }}
        onClose={vi.fn()}
      />,
    );
    const text = screen.getByRole("dialog").textContent;
    for (const part of [
      "Version0.9.0",
      "Buildabc1234, 2026-10-13",
      "Agent protocol2",
      `Board root${root}`,
    ])
      expect(text).toContain(part);
  });

  it("leaves out a build date the binary does not have", () => {
    render(
      <AboutDialog
        root={root}
        info={{
          status: "ready",
          info: {
            name: "Flashheart",
            version: "dev",
            commit: "abc1234",
            buildDate: "unknown",
            protocolVersion: 2,
            root,
            theme: "system",
            answers: true,
          },
        }}
        onClose={vi.fn()}
      />,
    );
    expect(screen.getByRole("dialog").textContent).not.toContain("unknown");
  });

  it("says when the version could not be read, keeping the root", () => {
    render(
      <AboutDialog
        root={root}
        info={{ status: "error", message: "The server did not answer" }}
        onClose={vi.fn()}
      />,
    );
    expect(screen.getByRole("alert").textContent).toContain(
      "The server did not answer",
    );
    expect(screen.getByText(root)).toBeTruthy();
  });
});

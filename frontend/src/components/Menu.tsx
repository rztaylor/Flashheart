import {
  type KeyboardEvent as ReactKeyboardEvent,
  type ReactNode,
  useEffect,
  useId,
  useRef,
  useState,
} from "react";

import { Icon, type IconName } from "./Icon";

// MenuAction is an item that does one thing and closes the menu.
export interface MenuAction {
  kind: "action";
  label: string;
  icon: IconName;
  onSelect(): void;
  disabled?: boolean;
}

// MenuChoice is an item that opens a submenu of values, one of them
// current. Choosing applies at once and leaves the menu open, so the
// change is seen.
export interface MenuChoice<T extends string = string> {
  kind: "choice";
  label: string;
  icon: IconName;
  value: T;
  options: { value: T; label: string }[];
  onChange(value: T): void;
}

export type MenuEntry<T extends string = string> =
  | MenuAction
  | MenuChoice<T>
  | { kind: "rule"; id: string };

interface MenuProps<T extends string> {
  // label is the button's accessible name and tooltip.
  label: string;
  button: ReactNode;
  entries: MenuEntry<T>[];
}

const itemClass =
  "flex w-full items-center gap-2.5 rounded-control px-2.5 py-2 text-left text-sm whitespace-nowrap transition-colors hover:bg-well focus-visible:bg-well aria-disabled:cursor-default aria-disabled:text-ink-muted aria-disabled:hover:bg-transparent";

const surface =
  "rounded-control bg-popover p-1.5 text-ink shadow-popover max-w-[calc(100vw-2rem)]";

// itemsIn are the items of one menu, in order, without its submenu's.
const itemsIn = (menu: Element | null) =>
  Array.from(
    menu?.querySelectorAll<HTMLElement>('[role^="menuitem"]') ?? [],
  ).filter((item) => item.closest('[role="menu"]') === menu);

// focusItem focuses an item without scrolling the page behind the menu.
const focusItem = (item?: HTMLElement) => item?.focus({ preventScroll: true });

// Menu is the band's menu button (FH-223): a button that opens a menu of
// actions and choices below it, right-aligned. It follows the menu-button
// pattern: opening focuses the first item; the arrow keys, Home and End
// move; Enter or Space chooses; Escape closes a submenu, then the menu,
// back to what opened it; a click outside or Tab closes it. A submenu
// opens beside its item, or below it on a phone, where there is no room.
export function Menu<T extends string>({
  label,
  button,
  entries,
}: MenuProps<T>) {
  const [open, setOpen] = useState(false);
  // submenu is the label of the choice whose submenu is open.
  const [submenu, setSubmenu] = useState<string>();
  const root = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const menu = useRef<HTMLDivElement>(null);
  const id = useId();

  const show = () => {
    setSubmenu(undefined);
    setOpen(true);
  };
  const close = () => {
    setOpen(false);
    trigger.current?.focus();
  };

  useEffect(() => {
    if (open) focusItem(itemsIn(menu.current)[0]);
  }, [open]);

  useEffect(() => {
    if (submenu === undefined) return;
    const list = menu.current?.querySelector('[role="menu"]') ?? null;
    const items = itemsIn(list);
    focusItem(
      items.find((item) => item.getAttribute("aria-checked") === "true") ??
        items[0],
    );
  }, [submenu]);

  useEffect(() => {
    if (!open) return;
    const away = (event: PointerEvent) => {
      if (!root.current?.contains(event.target as Node)) setOpen(false);
    };
    // Escape is claimed wherever focus is, so a ticket panel underneath
    // stays open.
    const onEscape = (event: KeyboardEvent) => {
      if (event.key !== "Escape" || event.defaultPrevented) return;
      event.preventDefault();
      if (submenu === undefined) {
        setOpen(false);
        trigger.current?.focus();
        return;
      }
      focusItem(
        itemsIn(menu.current).find(
          (item) => item.getAttribute("aria-expanded") === "true",
        ),
      );
      setSubmenu(undefined);
    };
    document.addEventListener("pointerdown", away);
    document.addEventListener("keydown", onEscape, true);
    return () => {
      document.removeEventListener("pointerdown", away);
      document.removeEventListener("keydown", onEscape, true);
    };
  }, [open, submenu]);

  const onKeyDown = (event: ReactKeyboardEvent) => {
    const item = (event.target as Element).closest<HTMLElement>(
      '[role^="menuitem"]',
    );
    const list = item?.closest('[role="menu"]') ?? menu.current;
    const items = itemsIn(list);
    const at = item ? items.indexOf(item) : -1;
    const inSubmenu = list !== menu.current;
    switch (event.key) {
      case "ArrowDown":
        focusItem(items[(at + 1) % items.length]);
        break;
      case "ArrowUp":
        focusItem(items[(Math.max(at, 0) - 1 + items.length) % items.length]);
        break;
      case "Home":
        focusItem(items[0]);
        break;
      case "End":
        focusItem(items[items.length - 1]);
        break;
      // The submenu opens to the left, or below: either arrow opens it
      // and either returns.
      case "ArrowLeft":
      case "ArrowRight":
        if (inSubmenu) {
          focusItem(
            itemsIn(menu.current).find(
              (parent) => parent.getAttribute("aria-expanded") === "true",
            ),
          );
          setSubmenu(undefined);
        } else if (item?.getAttribute("aria-haspopup") === "menu")
          setSubmenu(item.dataset.choice);
        break;
      case "Tab":
        // Focus goes on from the button, as if the menu were not there.
        trigger.current?.focus();
        setOpen(false);
        return;
      default:
        return;
    }
    event.preventDefault();
  };

  return (
    <div ref={root} className="relative">
      <button
        ref={trigger}
        type="button"
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? id : undefined}
        aria-label={label}
        title={label}
        onClick={() => (open ? close() : show())}
        onKeyDown={(event) => {
          if (open || event.key !== "ArrowDown") return;
          event.preventDefault();
          show();
        }}
        className={`flex h-9 items-center rounded-control px-2 text-on-band transition-colors hover:bg-band-field focus-visible:outline-on-band ${
          open ? "bg-band-field" : ""
        }`}
      >
        {button}
      </button>
      {open ? (
        <div
          ref={menu}
          id={id}
          role="menu"
          aria-label={label}
          tabIndex={-1}
          onKeyDown={onKeyDown}
          className={`absolute top-full right-0 z-30 mt-1.5 w-64 ${surface}`}
        >
          {entries.map((entry) => {
            if (entry.kind === "rule")
              return (
                <hr
                  key={entry.id}
                  className="mx-1 my-1.5 border-t border-rule"
                />
              );
            if (entry.kind === "action")
              return (
                <button
                  key={entry.label}
                  type="button"
                  role="menuitem"
                  tabIndex={-1}
                  aria-disabled={entry.disabled || undefined}
                  onClick={() => {
                    if (entry.disabled) return;
                    // Focus returns to the button first, so a dialog the
                    // action opens gives it back there.
                    close();
                    entry.onSelect();
                  }}
                  className={itemClass}
                >
                  <Icon name={entry.icon} className="text-ink-muted" />
                  {entry.label}
                </button>
              );
            const expanded = submenu === entry.label;
            return (
              <div key={entry.label} role="none" className="relative">
                <button
                  type="button"
                  role="menuitem"
                  tabIndex={-1}
                  aria-haspopup="menu"
                  aria-expanded={expanded}
                  data-choice={entry.label}
                  onClick={() => setSubmenu(expanded ? undefined : entry.label)}
                  className={`${itemClass} ${expanded ? "bg-well" : ""}`}
                >
                  <Icon name={entry.icon} className="text-ink-muted" />
                  {entry.label}
                  <span className="ml-auto text-xs text-ink-muted">
                    {
                      entry.options.find((item) => item.value === entry.value)
                        ?.label
                    }
                  </span>
                  <Icon
                    name="chevronDown"
                    size={14}
                    className="text-ink-muted sm:rotate-90"
                  />
                </button>
                {expanded ? (
                  <div
                    role="menu"
                    aria-label={entry.label}
                    className={`pl-6 sm:absolute sm:-top-1.5 sm:right-full sm:mr-2.5 sm:w-40 sm:rounded-control sm:bg-popover sm:p-1.5 sm:shadow-popover`}
                  >
                    {entry.options.map((option) => (
                      <button
                        key={option.value}
                        type="button"
                        role="menuitemradio"
                        tabIndex={-1}
                        aria-checked={option.value === entry.value}
                        onClick={() => entry.onChange(option.value)}
                        className={itemClass}
                      >
                        <Icon
                          name="check"
                          className={
                            option.value === entry.value ? "" : "invisible"
                          }
                        />
                        {option.label}
                      </button>
                    ))}
                  </div>
                ) : null}
              </div>
            );
          })}
        </div>
      ) : null}
    </div>
  );
}

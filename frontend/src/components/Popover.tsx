import {
  type ReactNode,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from "react";

interface PopoverProps {
  // label is the button's accessible name ("Type: 2 chosen").
  label: string;
  // iconOnly also shows label as the button's tooltip.
  iconOnly?: boolean;
  button: ReactNode;
  // active highlights the button, as an applied filter.
  active?: boolean;
  // badge draws nothing of its own, for a button that is a badge (the page
  // header's Project image menu, FH-151). rail fills a row of the project
  // rail and opens beside it, level with the row where the window allows
  // (FH-230).
  variant?: "field" | "badge" | "rail";
  align?: "start" | "end";
  // onOpenChange hears each opening and closing.
  onOpenChange?(open: boolean): void;
  // children receives close, for choices that finish with one pick.
  children(close: () => void): ReactNode;
}

// Popover is a disclosure: a button that shows a panel of controls below it
// (FH-39). Escape, a click outside and tabbing away close it; Escape returns
// focus to the button.
export function Popover({
  label,
  iconOnly,
  button,
  active,
  variant = "field",
  align = "start",
  onOpenChange,
  children,
}: PopoverProps) {
  const [open, setOpen] = useState(false);
  const root = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const panel = useId();
  const box = useRef<HTMLDivElement>(null);
  const beside = variant === "rail";
  // Beside the rail, the panel is centred on its button, then moved to stay
  // between the band and the window's foot.
  useLayoutEffect(() => {
    if (!open || !beside || !box.current || !trigger.current) return;
    const button = trigger.current.getBoundingClientRect();
    const height = box.current.offsetHeight;
    const centred = button.top + button.height / 2 - height / 2;
    const top = Math.max(
      64,
      Math.min(centred, window.innerHeight - height - 8),
    );
    box.current.style.top = `${top - button.top}px`;
  }, [open, beside]);
  const heard = useRef(onOpenChange);
  heard.current = onOpenChange;
  const wasOpen = useRef(false);
  // Before the paint, so what gives way to the panel goes as it opens.
  useLayoutEffect(() => {
    if (open !== wasOpen.current) heard.current?.(open);
    wasOpen.current = open;
  }, [open]);
  // Going away while open is a closing too.
  useEffect(
    () => () => {
      if (wasOpen.current) heard.current?.(false);
      wasOpen.current = false;
    },
    [],
  );
  useEffect(() => {
    if (!open) return;
    const away = (event: PointerEvent) => {
      if (!root.current?.contains(event.target as Node)) setOpen(false);
    };
    // Escape closes it wherever focus is (Safari does not focus a clicked
    // button), and is claimed so the card panel underneath stays open.
    const onEscape = (event: KeyboardEvent) => {
      if (event.key !== "Escape" || event.defaultPrevented) return;
      event.preventDefault();
      setOpen(false);
      trigger.current?.focus();
    };
    document.addEventListener("pointerdown", away);
    document.addEventListener("keydown", onEscape, true);
    return () => {
      document.removeEventListener("pointerdown", away);
      document.removeEventListener("keydown", onEscape, true);
    };
  }, [open]);
  const close = () => {
    setOpen(false);
    trigger.current?.focus();
  };
  return (
    // biome-ignore lint/a11y/noStaticElementInteractions: focus leaving closes the disclosure; the button inside is the control.
    <div
      ref={root}
      className={beside ? "relative h-full" : "relative"}
      // Tabbing to a control outside closes it; a click on something that
      // takes no focus (a segment's label) blurs with no related target and
      // leaves it open for that click, while the pointerdown handler closes
      // it for clicks outside.
      onBlur={(event) => {
        const next = event.relatedTarget as Node | null;
        if (open && next && !root.current?.contains(next)) setOpen(false);
      }}
    >
      <button
        ref={trigger}
        type="button"
        aria-expanded={open}
        aria-controls={open ? panel : undefined}
        aria-label={label}
        title={iconOnly ? label : undefined}
        onClick={() => setOpen(!open)}
        className={
          beside
            ? `block size-full focus-visible:-outline-offset-2 ${
                open ? "bg-on-rail/8" : "hover:bg-on-rail/5"
              }`
            : variant === "badge"
              ? `flex shrink-0 rounded-control transition-shadow hover:ring-2 hover:ring-ink-muted/40 ${
                  open ? "ring-2 ring-ink-muted/40" : ""
                }`
              : `flex h-8 items-center gap-1.5 rounded-control border px-2.5 text-xs font-medium whitespace-nowrap transition-colors ${
                  active
                    ? "border-select bg-select-surface text-ink ring-1 ring-select"
                    : open
                      ? "border-ink-muted bg-card text-ink"
                      : "border-rule bg-card text-ink hover:border-ink-muted"
                }`
        }
      >
        {button}
      </button>
      {open ? (
        <div
          ref={box}
          id={panel}
          className={`absolute z-30 min-w-48 rounded-control bg-popover p-1.5 text-ink shadow-popover ${
            beside
              ? "left-full ml-1.5 max-h-[calc(100vh-4.5rem)] overflow-y-auto"
              : `top-full mt-1.5 ${align === "end" ? "right-0" : "left-0"}`
          }`}
        >
          {children(close)}
        </div>
      ) : null}
    </div>
  );
}

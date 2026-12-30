import {
  type FocusEvent,
  type PointerEvent as ReactPointerEvent,
  type RefObject,
  useEffect,
  useRef,
  useState,
} from "react";

// How long the mouse rests on the rail before the list slides out, so that
// passing over does not open it, and how long it may stray before it closes.
const OPEN_DELAY = 90;
const CLOSE_DELAY = 200;

const rowOf = (target: EventTarget) =>
  (target as Element).closest("[data-rail-row]");

// useSlideOut says when the rail's list of names is out (FH-232): while the
// mouse rests on it, the keyboard's focus is in it or one of its pop-outs is
// open. dismiss closes it, after a choice or Escape, until the mouse reaches
// another row or focus moves. A finger never opens it: it taps the marks.
export function useSlideOut(
  rail: RefObject<HTMLElement | null>,
  { enabled, popoutOpen }: { enabled: boolean; popoutOpen: boolean },
) {
  const [hovering, setHovering] = useState(false);
  const [focused, setFocused] = useState(false);
  const [dismissed, setDismissed] = useState(false);
  const timer = useRef<number>(undefined);
  // under is the row the mouse is on; left is the one it was on when the
  // list was dismissed.
  const under = useRef<Element>(null);
  const left = useRef<Element>(null);
  const quiet = useRef(false);
  const open = enabled && (popoutOpen || (!dismissed && (hovering || focused)));

  useEffect(() => () => window.clearTimeout(timer.current), []);
  const after = (delay: number, run: () => void) => {
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(run, delay);
  };

  const dismiss = () => {
    window.clearTimeout(timer.current);
    left.current = under.current;
    setFocused(false);
    setDismissed(true);
  };
  // focusQuietly moves the keyboard to a row without opening the list.
  const focusQuietly = (element: HTMLElement | null | undefined) => {
    quiet.current = true;
    element?.focus();
    quiet.current = false;
  };

  const handlers = {
    onPointerOver: (event: ReactPointerEvent) => {
      if (event.pointerType === "touch") return;
      under.current = rowOf(event.target);
      if (dismissed && under.current === left.current) return;
      after(hovering && !dismissed ? 0 : OPEN_DELAY, () => {
        setHovering(true);
        setDismissed(false);
      });
    },
    onPointerLeave: () => {
      under.current = null;
      left.current = null;
      after(CLOSE_DELAY, () => setHovering(false));
    },
    onFocus: (event: FocusEvent) => {
      if (quiet.current || !event.target.matches(":focus-visible")) return;
      setFocused(true);
      setDismissed(false);
    },
    onBlur: (event: FocusEvent) => {
      if (!rail.current?.contains(event.relatedTarget as Node | null))
        setFocused(false);
    },
  };
  return { open, dismiss, focusQuietly, handlers };
}

import { type RefObject, useEffect, useRef, useState } from "react";

import {
  crestWidth,
  nameOpacity,
  nameScale,
  nearestRow,
  outline,
  REACH,
  spread,
} from "./wave";

export interface WaveRow {
  id: string;
  name: string;
  // code is the project's key, shown beside its name when an image covers
  // it on the mark.
  code?: string;
}

interface NameWaveProps {
  // rail holds the rows, each marked data-rail-row, in the order of rows.
  rail: RefObject<HTMLElement | null>;
  rows: WaveRow[];
  // paused keeps the names away while the older projects are open.
  paused: boolean;
  onPick(id: string): void;
}

const reducedMotion = "(prefers-reduced-motion: reduce)";

function useReducedMotion(): boolean {
  const [reduced, setReduced] = useState(
    () => window.matchMedia?.(reducedMotion).matches ?? false,
  );
  useEffect(() => {
    const media = window.matchMedia?.(reducedMotion);
    if (!media) return;
    const update = () => setReduced(media.matches);
    update();
    media.addEventListener("change", update);
    return () => media.removeEventListener("change", update);
  }, []);
  return reduced;
}

// NameWave shows full project names beside the rail as the mouse or the
// keyboard's focus passes its rows (FH-230): a wave pushed out of the rail,
// with the names around the nearest one readable too, or that one name on a
// still plate with reduced motion. The rows never move. The wave can be
// pointed at and clicked; Escape hides it. It is drawn for the eye only:
// each row's button carries its whole name.
export function NameWave({ rail, rows, paused, onPick }: NameWaveProps) {
  const still = useReducedMotion();
  const [near, setNear] = useState<{ index: number; y: number }>();
  const overlay = useRef<HTMLDivElement>(null);
  const refresh = useRef<() => void>(undefined);

  useEffect(() => {
    const nav = rail.current;
    if (!nav || paused) return;
    // y, strength and width follow their goals a little each frame.
    const wave = { y: 0, strength: 0, width: 90 };
    const goal = { y: 0, strength: 0 };
    let centres: number[] = [];
    let reach = 0;
    let frame = 0;
    let last = 0;
    let hovering = false;

    const rowElements = () => [
      ...nav.querySelectorAll<HTMLElement>("[data-rail-row]"),
    ];
    const measure = () => {
      const top = nav.getBoundingClientRect().top;
      const boxes = rowElements().map((row) => row.getBoundingClientRect());
      centres = boxes.map((box) => box.top - top + box.height / 2);
      reach = (boxes[0]?.height ?? 0) * REACH;
    };
    const scaleMarks = (scale: (index: number) => number) => {
      rowElements().forEach((row, index) => {
        const mark = row.querySelector<HTMLElement>("[data-rail-mark]");
        const size = scale(index);
        if (mark) mark.style.transform = size > 1.002 ? `scale(${size})` : "";
      });
    };
    const hide = () => {
      cancelAnimationFrame(frame);
      frame = 0;
      wave.strength = 0;
      goal.strength = 0;
      if (!still) scaleMarks(() => 1);
      setNear(undefined);
    };
    const schedule = () => {
      if (frame) return;
      last = performance.now();
      frame = requestAnimationFrame(draw);
    };
    const draw = (time: number) => {
      frame = 0;
      const elapsed = Math.max(1, Math.min(40, time - last));
      last = time;
      wave.y += (goal.y - wave.y) * (1 - Math.exp(-elapsed / 45));
      wave.strength +=
        (goal.strength - wave.strength) * (1 - Math.exp(-elapsed / 60));
      if (Math.abs(goal.strength - wave.strength) < 0.01)
        wave.strength = goal.strength;
      if (wave.strength === 0) {
        hide();
        return;
      }
      const left = nav.clientWidth;
      const height = nav.clientHeight;
      const names = [
        ...(overlay.current?.querySelectorAll<HTMLElement>(
          "[data-wave-name]",
        ) ?? []),
      ];
      const width = crestWidth(
        names.map((name, index) => ({
          distance: (centres[index] ?? 0) - wave.y,
          width: name.offsetWidth,
        })),
        reach,
      );
      wave.width += (width - wave.width) * (1 - Math.exp(-elapsed / 45));
      names.forEach((name, index) => {
        const y = centres[index] ?? 0;
        const share = spread(y - wave.y, reach);
        const inside = y > 0 && y < height;
        name.style.opacity = String(
          inside ? nameOpacity(share) * wave.strength ** 2 : 0,
        );
        name.style.transform = `translate(${left + 6 - 10 * (1 - wave.strength)}px, ${y}px) translateY(-50%) scale(${nameScale(share)})`;
      });
      scaleMarks(
        (index) =>
          1 +
          0.12 * spread((centres[index] ?? 0) - wave.y, reach) * wave.strength,
      );
      overlay.current
        ?.querySelector("path")
        ?.setAttribute(
          "d",
          outline(wave.y, reach, wave.width * wave.strength, left, height),
        );
      const settled =
        Math.abs(goal.y - wave.y) < 0.2 &&
        wave.strength === goal.strength &&
        Math.abs(width - wave.width) < 0.5 &&
        names.length > 0;
      if (!settled) frame = requestAnimationFrame(draw);
    };

    const release = () => {
      if (still || wave.strength === 0) hide();
      else {
        goal.strength = 0;
        schedule();
      }
    };
    const track = (y: number) => {
      measure();
      const index = nearestRow(centres, y);
      if (index < 0) {
        release();
        return;
      }
      const at = { index, y: centres[index] ?? 0 };
      setNear((now) => (now?.index === at.index && now.y === at.y ? now : at));
      goal.y = y;
      if (goal.strength === 0 && wave.strength === 0) wave.y = y;
      goal.strength = 1;
      if (!still) schedule();
    };
    // trackFocus names the row the keyboard is on, if it is on one.
    const trackFocus = () => {
      const focused = document.activeElement;
      const row = focused?.closest("[data-rail-row]");
      if (!row || !nav.contains(row) || !focused?.matches(":focus-visible"))
        return false;
      measure();
      track(centres[rowElements().indexOf(row as HTMLElement)] ?? -1);
      return true;
    };

    const onMove = (event: PointerEvent) => {
      if (event.pointerType === "touch") return;
      hovering = true;
      track(event.clientY - nav.getBoundingClientRect().top);
    };
    const onLeave = () => {
      hovering = false;
      if (!trackFocus()) release();
    };
    const onFocusOut = () => {
      if (!hovering) release();
    };
    const onScroll = () => {
      if (goal.strength > 0) track(goal.y);
    };
    const onEscape = (event: KeyboardEvent) => {
      if (event.key === "Escape") hide();
    };
    refresh.current = onScroll;
    nav.addEventListener("pointermove", onMove);
    nav.addEventListener("pointerleave", onLeave);
    nav.addEventListener("focusin", trackFocus);
    nav.addEventListener("focusout", onFocusOut);
    // Scroll does not bubble; the rows' list scrolls inside the rail.
    nav.addEventListener("scroll", onScroll, true);
    document.addEventListener("keydown", onEscape, true);
    return () => {
      refresh.current = undefined;
      nav.removeEventListener("pointermove", onMove);
      nav.removeEventListener("pointerleave", onLeave);
      nav.removeEventListener("focusin", trackFocus);
      nav.removeEventListener("focusout", onFocusOut);
      nav.removeEventListener("scroll", onScroll, true);
      document.removeEventListener("keydown", onEscape, true);
      hide();
    };
  }, [rail, still, paused]);

  // A live update can add, drop or reorder the rows under an open wave.
  const order = rows.map((row) => row.id).join("\n");
  // biome-ignore lint/correctness/useExhaustiveDependencies: a new order is what the refresh is for.
  useEffect(() => refresh.current?.(), [order]);

  const nearest = near && rows[near.index];
  if (paused || !near || !nearest) return null;
  const pick = () => onPick(nearest.id);
  if (still)
    return (
      <span
        aria-hidden="true"
        data-wave-name
        data-near
        onClick={pick}
        style={{ top: near.y }}
        className="absolute left-full ml-1 -translate-y-1/2 cursor-pointer rounded-control bg-popover px-2.5 py-1 text-base font-bold whitespace-nowrap text-ink shadow-popover"
      >
        <RowName row={nearest} />
      </span>
    );
  return (
    <div
      ref={overlay}
      aria-hidden="true"
      className="pointer-events-none absolute inset-y-0 left-0"
    >
      <svg
        aria-hidden="true"
        className="absolute inset-y-0 left-0 h-full w-96 overflow-visible [filter:var(--fh-shadow-wave)]"
      >
        {/* biome-ignore lint/a11y/noStaticElementInteractions: a larger mouse target for the row's own button. */}
        <path
          className="pointer-events-auto cursor-pointer fill-popover"
          onClick={pick}
        />
      </svg>
      {rows.map((row, index) => (
        <span
          key={row.id}
          data-wave-name
          data-near={index === near.index ? "" : undefined}
          style={{ opacity: 0 }}
          className="absolute top-0 left-0 origin-left text-md leading-5 font-semibold whitespace-nowrap text-ink data-near:font-extrabold"
        >
          <RowName row={row} />
        </span>
      ))}
    </div>
  );
}

function RowName({ row }: { row: WaveRow }) {
  return (
    <span className="flex max-w-72 items-center gap-1.5">
      <span className="truncate">{row.name}</span>
      {row.code ? (
        <span className="text-2xs font-semibold text-ink-muted">
          {row.code}
        </span>
      ) : null}
    </span>
  );
}

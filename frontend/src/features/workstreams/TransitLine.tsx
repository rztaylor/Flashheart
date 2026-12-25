import {
  DndContext,
  type DragEndEvent,
  PointerSensor,
  useSensor,
  useSensors,
} from "@dnd-kit/core";
import {
  rectSortingStrategy,
  SortableContext,
  useSortable,
} from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import {
  type KeyboardEvent,
  type ReactNode,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";

import type { TicketRef, Workstream, WorkstreamTicket } from "../../api/board";
import { Icon } from "../../components/Icon";
import { Pill, StatusPill } from "../../components/Pill";
import { TicketLink } from "../../components/TicketLink";
import {
  focusItem,
  focusList,
  useKeepFocus,
} from "../../components/useKeepFocus";
import type { Line } from "../../model/lines";
import { statusOf } from "../../model/status";
import { type GraphTicket, layoutGraph, moveFree } from "./graph";
import { LANE, routeTracks } from "./tracks";

interface TransitLineProps {
  workstream: Workstream;
  line?: Line;
  onOpen(ticket: TicketRef): void;
  // onReorder saves a new ticket order (EDIT-4); absent when read-only. Only
  // independent stations move: the graph's shape comes from depends-on.
  onReorder?(ids: string[]): void;
}

// A bridge cuts the track beneath GAP either side of the one passing over.
const STROKE = 6;
const GAP = 4;

const served = (ticket: WorkstreamTicket) =>
  ticket.column === "review" ||
  ticket.column === "done" ||
  ticket.column === "archived";

// A check means finished (Done or Archived); a rejected ticket is finished
// but crossed, and Ready to review is served but never checked
// (ui-layout.md §4). An unfinished ticket that can start is a next stop; one
// held by something outside the line is the no-entry sign.
function stationState(ticket: WorkstreamTicket, suspended: boolean) {
  if (ticket.missing) return "missing";
  if (ticket.column === "done" && ticket.rejected) return "rejected";
  if (ticket.column === "done" || ticket.column === "archived") return "done";
  if (served(ticket)) return "served";
  if (ticket.held || suspended) return "held";
  if (!ticket.blocked) return "next";
  return "ahead";
}
type State = ReturnType<typeof stationState>;

const columnTitle = (ticket: WorkstreamTicket) =>
  statusOf(ticket.column, ticket.rejected).label;

type Track = "served" | "ahead" | "suspended";

// TransitLine draws a workstream as a railway graph (VIEW-4, ui-layout.md
// §4). Tickets are stations, each with its title, id and status pill; a
// depends-on link between two of them is track. A chain runs along one
// line, independent work runs on parallel tracks, and a ticket that depends
// on several others is where their tracks join. Track into a served station
// is solid line colour and every other track is lighter. A station on
// suspended service (the line's own workstream dependencies are unmet, or
// it is held from outside the line) carries the no-entry sign. Tickets that can start are the
// larger interchange rings. Tickets with no links on the line wait below as
// independent stations. Stations sit on the route card's surface
// (--route-surface).
export function TransitLine({
  workstream,
  line,
  onOpen,
  onReorder,
}: TransitLineProps) {
  const colour = line ? `var(--fh-line-${line.colour})` : "var(--fh-ink-faint)";
  // The map depends only on the tickets' links, so a board refresh that
  // changes none of them does not order its rows again (FH-228).
  const links = JSON.stringify(
    workstream.tickets.map(({ id, dependsOn }) => ({ id, dependsOn })),
  );
  const layout = useMemo(
    () => layoutGraph(JSON.parse(links) as GraphTicket[]),
    [links],
  );
  const byID = useMemo(() => {
    const map = new Map<string, WorkstreamTicket>();
    for (const ticket of workstream.tickets)
      if (!map.has(ticket.id)) map.set(ticket.id, ticket);
    return map;
  }, [workstream.tickets]);

  if (workstream.tickets.length === 0) {
    return (
      <p className="py-4 text-xs text-ink-faint">
        No tickets on this line yet.
      </p>
    );
  }

  const station = (
    ticket: WorkstreamTicket,
    drag?: Record<string, unknown>,
  ) => (
    <StationButton
      ticket={ticket}
      state={stationState(ticket, workstream.suspended)}
      colour={colour}
      titles={byID}
      onOpen={onOpen}
      drag={drag}
    />
  );
  const free = layout.free.flatMap((id) => byID.get(id) ?? []);
  return (
    <div className="flex flex-col gap-2">
      {layout.stations.length > 0 ? (
        <Graph
          workstream={workstream}
          layout={layout}
          byID={byID}
          colour={colour}
          station={station}
        />
      ) : null}
      {free.length > 0 ? (
        <FreeStations
          workstream={workstream}
          tickets={free}
          separated={layout.stations.length > 0}
          station={station}
          onReorder={onReorder}
        />
      ) : null}
    </div>
  );
}

// Graph lays the linked stations out on their tracks, scrolling sideways
// with an edge fade and a "more" hint when wider than the card.
function Graph({
  workstream,
  layout,
  byID,
  colour,
  station,
}: {
  workstream: Workstream;
  layout: ReturnType<typeof layoutGraph>;
  byID: Map<string, WorkstreamTicket>;
  colour: string;
  station(ticket: WorkstreamTicket): ReactNode;
}) {
  const scroller = useRef<HTMLDivElement>(null);
  const [more, setMore] = useState(false);
  useEffect(() => {
    const element = scroller.current;
    if (!element) return;
    const update = () =>
      setMore(
        element.scrollLeft + element.clientWidth < element.scrollWidth - 4,
      );
    update();
    const observer = new ResizeObserver(update);
    observer.observe(element);
    element.addEventListener("scroll", update, { passive: true });
    return () => {
      observer.disconnect();
      element.removeEventListener("scroll", update);
    };
  }, []);

  const tracks = useMemo(() => routeTracks(layout), [layout]);
  const { width, height } = tracks;
  const trackInto = (ticket: WorkstreamTicket | undefined): Track => {
    if (!ticket) return "ahead";
    if (served(ticket)) return "served";
    if (workstream.suspended || ticket.held || ticket.missing)
      return "suspended";
    return "ahead";
  };
  const style = (to: string) => {
    const track = trackInto(byID.get(to));
    return {
      track,
      stroke: colour,
      strokeWidth: STROKE,
      // Track on hold looks like any track ahead; its station carries the
      // no-entry sign (FH-200).
      strokeOpacity: track === "served" ? 1 : 0.35,
    };
  };
  const half = STROKE / 2 + GAP;
  // Reading order: by layer, then track, so Tab follows the line.
  const ordered = [...layout.stations].sort(
    (a, b) => a.layer - b.layer || a.lane - b.lane,
  );
  return (
    <div className="relative">
      <div ref={scroller} className="overflow-x-auto pt-1 pb-2">
        <div className="relative" style={{ width, height }}>
          <svg
            aria-hidden="true"
            className="absolute inset-0"
            width={width}
            height={height}
            fill="none"
          >
            {tracks.routes.map(({ edge, pieces }) => {
              const { track, ...stroke } = style(edge.to);
              return (
                <g
                  key={`${edge.from}>${edge.to}`}
                  data-track={track}
                  {...stroke}
                >
                  {pieces.map((piece) => (
                    <path key={piece.d} d={piece.d} />
                  ))}
                </g>
              );
            })}
            {tracks.cuts.map((cut) => (
              <rect
                key={`${cut.x1},${cut.y}`}
                data-bridge=""
                x={cut.x1 - half}
                y={cut.y - half}
                width={cut.x2 - cut.x1 + 2 * half}
                height={2 * half}
                fill="var(--route-surface)"
              />
            ))}
            {tracks.bridges.flatMap((bridge) =>
              bridge.edges.map((key) => {
                const { track: _, ...stroke } = style(key.split(">")[1] ?? "");
                return (
                  <path
                    key={`${key}@${bridge.y}`}
                    d={`M ${bridge.x} ${bridge.y - half} V ${bridge.y + half}`}
                    {...stroke}
                  />
                );
              }),
            )}
          </svg>
          <ol aria-label={`${workstream.title} stations`}>
            {ordered.map((item) => {
              const ticket = byID.get(item.id);
              if (!ticket) return null;
              return (
                <li
                  key={item.id}
                  className="absolute flex w-44 flex-col items-center px-2"
                  style={{
                    left: tracks.columns[item.layer] ?? 0,
                    top: item.lane * LANE,
                  }}
                >
                  {station(ticket)}
                </li>
              );
            })}
          </ol>
        </div>
      </div>
      {more ? (
        <div
          aria-hidden="true"
          className="pointer-events-none absolute inset-y-0 right-0 z-20 flex w-24 items-start justify-end bg-linear-to-l from-(--route-surface) to-transparent"
        >
          <span className="mt-0.5 flex items-center gap-1 rounded-control bg-(--route-surface) px-1 text-2xs text-ink-muted">
            more
            <Icon name="next" size={11} />
          </span>
        </div>
      ) : null}
    </div>
  );
}

// FreeStations are the tickets with no links on the line, wrapped in rows;
// their order is display order and can be changed (EDIT-4).
function FreeStations({
  workstream,
  tickets,
  separated,
  station,
  onReorder,
}: {
  workstream: Workstream;
  tickets: WorkstreamTicket[];
  separated: boolean;
  station(ticket: WorkstreamTicket, drag?: Record<string, unknown>): ReactNode;
  onReorder?(ids: string[]): void;
}) {
  // A station moved with the keyboard keeps focus at its new place (FH-84).
  const keepFocus = useKeepFocus();
  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 6 } }),
  );
  const ids = tickets.map((ticket) => ticket.id);

  const save = (from: number, to: number) =>
    onReorder?.(
      moveFree(
        workstream.tickets.map((ticket) => ticket.id),
        ids,
        from,
        to,
      ),
    );
  const onKey = (index: number) => (event: KeyboardEvent<HTMLElement>) => {
    if (!onReorder || !event.shiftKey) return;
    const step =
      event.key === "ArrowLeft" ? -1 : event.key === "ArrowRight" ? 1 : 0;
    const to = index + step;
    if (step === 0 || to < 0 || to >= ids.length) return;
    event.preventDefault();
    save(index, to);
  };
  const onDragEnd = (event: DragEndEvent) => {
    const from = ids.indexOf(String(event.active.id));
    const to = event.over ? ids.indexOf(String(event.over.id)) : -1;
    if (from >= 0 && to >= 0 && from !== to) save(from, to);
  };

  return (
    <div ref={keepFocus}>
      {separated ? <hr className="mt-1 mb-3 border-rule" /> : null}
      <DndContext
        sensors={sensors}
        onDragEnd={onDragEnd}
        accessibility={{
          screenReaderInstructions: {
            draggable:
              "Press Shift with the left or right arrow to move this station earlier or later, or drag it with the pointer.",
          },
        }}
      >
        <SortableContext
          items={ids}
          strategy={rectSortingStrategy}
          disabled={!onReorder}
        >
          <ul
            {...focusList(workstream.slug)}
            aria-label={`${workstream.title} stations with no dependencies on the line`}
            className="flex flex-wrap gap-y-4 pt-1 pb-2"
          >
            {tickets.map((ticket, index) => (
              <SortableStation
                key={ticket.id}
                id={ticket.id}
                enabled={!!onReorder}
                onKeyDown={onKey(index)}
              >
                {(drag) => station(ticket, drag)}
              </SortableStation>
            ))}
          </ul>
        </SortableContext>
      </DndContext>
    </div>
  );
}

// SortableStation is one independent station that can be dragged.
function SortableStation({
  id,
  enabled,
  onKeyDown,
  children,
}: {
  id: string;
  enabled: boolean;
  onKeyDown(event: KeyboardEvent<HTMLElement>): void;
  children(drag: Record<string, unknown>): ReactNode;
}) {
  const {
    setNodeRef,
    listeners,
    attributes,
    transform,
    transition,
    isDragging,
  } = useSortable({ id, disabled: !enabled });
  return (
    <li
      ref={setNodeRef}
      {...focusItem(id)}
      onKeyDown={onKeyDown}
      style={{ transform: CSS.Translate.toString(transform), transition }}
      className={`relative flex w-44 shrink-0 flex-col items-center px-2 ${isDragging ? "z-30 opacity-80" : ""}`}
    >
      {children(
        enabled
          ? { ...listeners, "aria-describedby": attributes["aria-describedby"] }
          : {},
      )}
    </li>
  );
}

// StationButton is one station: its mark, title, id and status pill, with a
// pill above naming an unfinished dependency outside the line.
function StationButton({
  ticket,
  state,
  colour,
  titles,
  onOpen,
  drag,
}: {
  ticket: WorkstreamTicket;
  state: State;
  colour: string;
  titles: Map<string, WorkstreamTicket>;
  onOpen(ticket: TicketRef): void;
  drag?: Record<string, unknown>;
}) {
  const needs = [...ticket.dependsOn, ...ticket.outside];
  const label = [
    ticket.title,
    columnTitle(ticket),
    ticket.blocked ? "blocked" : "",
    state === "next" ? "next stop" : "",
    needs.length > 0
      ? `needs ${needs.map((id) => titles.get(id)?.title ?? id).join(" and ")}`
      : "",
  ]
    .filter(Boolean)
    .join(", ");
  return (
    <>
      <span className="flex h-7 items-start">
        {ticket.outside.length > 0 ? (
          <Pill tone="blocked">
            {`Needs ${ticket.outside[0]}${ticket.outside.length > 1 ? ` +${ticket.outside.length - 1}` : ""}`}
          </Pill>
        ) : null}
      </span>
      {/* One button covers the station's drawing, as on a board card; only
          the id, a link to the ticket's full page, sits above it. */}
      <div className="group relative z-10 flex flex-col items-center gap-1.5 px-1 pb-1 text-center">
        <button
          {...drag}
          type="button"
          data-station={ticket.id}
          data-station-state={state}
          disabled={ticket.missing}
          onClick={() => !ticket.missing && onOpen({ id: ticket.id })}
          aria-label={label}
          className="absolute inset-0 z-[1] rounded-control disabled:cursor-default"
        />
        <span aria-hidden="true" className="grid h-9 place-items-center">
          <Mark state={state} colour={colour} />
        </span>
        <span
          aria-hidden="true"
          className={`line-clamp-2 text-sm leading-snug font-semibold text-ink ${ticket.missing ? "" : "group-hover:underline"}`}
        >
          {ticket.title}
        </span>
        <span
          aria-hidden="true"
          className="max-w-full truncate text-2xs font-semibold tracking-[0.02em] tabular-nums text-ink-muted"
        >
          {ticket.missing ? (
            ticket.id
          ) : (
            <TicketLink
              id={ticket.id}
              tabIndex={-1}
              className="relative z-[2] hover:text-ink"
            />
          )}
        </span>
        <span aria-hidden="true">
          {state === "missing" ? (
            <span className="text-2xs text-ink-muted">Does not exist</span>
          ) : (
            <StatusPill column={ticket.column} rejected={ticket.rejected} />
          )}
        </span>
      </div>
    </>
  );
}

function Mark({ state, colour }: { state: State; colour: string }) {
  switch (state) {
    case "done":
    case "rejected":
      return (
        <span
          className="grid size-8 place-items-center rounded-full"
          style={{
            background: colour,
            color: "var(--route-ink)",
            boxShadow:
              "inset 0 0 0 1px var(--fh-casing), 0 0 0 3px var(--route-surface)",
          }}
        >
          <Icon
            name={state === "rejected" ? "close" : "check"}
            size={16}
            className="[stroke-width:3]"
          />
        </span>
      );
    case "served":
      return (
        <span
          className="grid size-8 place-items-center rounded-full"
          style={{
            background: colour,
            boxShadow:
              "inset 0 0 0 1px var(--fh-casing), 0 0 0 3px var(--route-surface)",
          }}
        >
          <span className="size-2.5 rounded-full bg-(--route-surface)" />
        </span>
      );
    case "next":
      return (
        <span
          className="grid size-9 place-items-center rounded-full border-[5px] bg-(--route-surface) shadow-[0_0_0_4px_var(--route-surface)]"
          style={{ borderColor: colour }}
        >
          <span
            className="size-2.5 rounded-full"
            style={{ background: colour }}
          />
        </span>
      );
    case "held":
      return (
        <span
          className="grid size-8 place-items-center rounded-full bg-(--route-surface) shadow-[0_0_0_3px_var(--route-surface)]"
          style={{ color: colour }}
        >
          <Icon name="blocked" size={32} />
        </span>
      );
    case "missing":
      return (
        <span className="size-7 rounded-full border-2 border-dashed border-ink-faint bg-(--route-surface)" />
      );
    default:
      return (
        <span
          className="size-7 rounded-full border-4 bg-(--route-surface) shadow-[0_0_0_3px_var(--route-surface)]"
          style={{ borderColor: colour }}
        />
      );
  }
}

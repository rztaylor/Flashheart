import type { ReactNode } from "react";

// RailMark is the cell of a row's mark: as wide as the closed rail, 3rem
// less its rule, so that the mark never moves as the list slides out.
export function RailMark({ children }: { children: ReactNode }) {
  return (
    <span className="grid h-full w-[calc(3rem-1px)] place-items-center">
      {children}
    </span>
  );
}

// ListName is a row's name beside its mark while the list is out (FH-232).
// It lies over the row's button, which is as wide as the list and carries
// the name for assistive technology, rather than in it: there it would read
// as a second, different label (WCAG 2.5.3). The current project's is bold.
export function ListName({
  current,
  children,
}: {
  current?: boolean;
  children: ReactNode;
}) {
  return (
    <span
      aria-hidden="true"
      data-list-name
      className={`pointer-events-none absolute inset-y-0 right-3 left-13 flex items-center text-sm ${
        current ? "font-extrabold" : "font-semibold"
      }`}
    >
      {children}
    </span>
  );
}

// RowName is a project's name, with its key when an image covers it on the
// mark.
export function RowName({ name, code }: { name: string; code?: string }) {
  return (
    <span className="flex max-w-72 min-w-0 items-center gap-1.5">
      <span className="truncate">{name}</span>
      {code ? (
        <span className="text-2xs font-semibold text-ink-muted">{code}</span>
      ) : null}
    </span>
  );
}

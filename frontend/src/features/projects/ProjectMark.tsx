const sizes = {
  // A long key takes a smaller cut so that five letters fit.
  sm: { box: "h-5.5", wide: "w-9", square: "w-5.5", text: "text-xs" },
  lg: { box: "h-9", wide: "w-11", square: "w-9", text: "text-md" },
};

export interface ProjectMarkProps {
  code: string;
  // image is the project's own image, shown in place of its key (FH-151).
  image?: string;
  // colour is the project's colour index (model/projectRail).
  colour: number;
  repair?: boolean;
  size?: keyof typeof sizes;
}

// ProjectMark is a project on the rail and in its pop-out (FH-230): its key
// on the project's own colour, or its image. Decorative: the button around
// it carries the name.
export function ProjectMark({
  code,
  image,
  colour,
  repair,
  size = "sm",
}: ProjectMarkProps) {
  const { box, wide, square, text } = sizes[size];
  return (
    <span className={`relative block ${box} ${image ? square : wide}`}>
      <span
        className={`grid size-full place-items-center overflow-hidden rounded-inner leading-none display-cut ${
          code.length > 3 && size === "sm" ? "text-[0.625rem]" : text
        }`}
        style={
          image
            ? undefined
            : {
                background: `var(--fh-project-${colour})`,
                color: `var(--fh-project-ink-${colour})`,
              }
        }
      >
        {image ? (
          <img
            src={image}
            alt=""
            data-badge-image
            className="size-full object-cover"
          />
        ) : (
          code
        )}
      </span>
      {repair ? <RepairMark /> : null}
    </span>
  );
}

// RepairMark is a dashed ink outline around a mark: something needs repair.
export function RepairMark() {
  return (
    <span
      aria-hidden="true"
      data-mark="repair"
      className="absolute -inset-[3px] rounded-control border-[1.5px] border-dashed border-on-rail"
    />
  );
}

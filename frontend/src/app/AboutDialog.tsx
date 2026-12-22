import type { ServerInfo } from "../api/info";
import { Button } from "../components/Button";
import { Dialog } from "../components/Dialog";
import type { ServerInfoState } from "./useServerInfo";

// build is the commit, with the build date when the binary has one (a
// development build says "unknown").
const build = ({ commit, buildDate }: ServerInfo) =>
  buildDate && buildDate !== "unknown" ? `${commit}, ${buildDate}` : commit;

// AboutDialog says which Flashheart this is and where its board is
// (FH-223): version, build, agent protocol and board root.
export function AboutDialog({
  root,
  info,
  onClose,
}: {
  root: string;
  info: ServerInfoState;
  onClose(): void;
}) {
  const facts: [string, string, boolean][] =
    info.status === "ready"
      ? [
          ["Version", info.info.version, false],
          ["Build", build(info.info), false],
          ["Agent protocol", String(info.info.protocolVersion), false],
        ]
      : [];
  if (root) facts.push(["Board root", root, true]);
  return (
    <Dialog
      title="About Flashheart"
      onClose={onClose}
      actions={<Button onClick={onClose}>Close</Button>}
    >
      {info.status === "loading" ? (
        <p className="mb-3 text-ink-muted">Reading the version…</p>
      ) : null}
      {info.status === "error" ? (
        <p role="alert" className="mb-3 text-danger">
          The version could not be read: {info.message}
        </p>
      ) : null}
      <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-6 gap-y-2">
        {facts.map(([term, value, path]) => (
          <div key={term} className="contents">
            <dt className="text-ink-muted">{term}</dt>
            <dd className={path ? "font-mono text-xs leading-5 break-all" : ""}>
              {value}
            </dd>
          </div>
        ))}
      </dl>
    </Dialog>
  );
}

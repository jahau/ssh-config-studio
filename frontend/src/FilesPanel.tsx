import { useEffect, useMemo, useRef } from "react";
import type { Pos, View } from "./api";
import { place } from "./text";

/** Lines drawn on each side of the chosen line. Files can have many thousands. */
const AROUND = 400;

interface Props {
  view: View;
  labels: string[];
  target: Pos;
  onTarget: (pos: Pos) => void;
}

export function FilesPanel({ view, labels, target, onTarget }: Props) {
  const file = view.files[target.file] ?? view.files[0]!;
  const id = view.files.indexOf(file);
  const marked = useRef<HTMLLIElement>(null);
  const marks = useMemo(() => {
    const m = new Map<number, string>();
    for (const f of [...view.findings].reverse()) if (f.pos?.file === id) m.set(f.pos.line, f.severity);
    return m;
  }, [view, id]);

  useEffect(() => {
    marked.current?.scrollIntoView?.({ block: "center" });
    marked.current?.focus({ preventScroll: true });
  }, [target]);

  const middle = Math.max(target.line, 1);
  const first = Math.max(0, middle - AROUND);
  const lines = file.lines.slice(first, middle + AROUND);
  return (
    <div className="split">
      <nav className="side" aria-label="Files">
        <ul className="hosts">
          {view.files.map((f, i) => (
            <li key={i}>
              <button type="button" title={f.path} aria-current={i === id ? "true" : undefined} onClick={() => onTarget({ file: i, line: 0 })}>
                <strong>{labels[i]}</strong>
                <span>{f.includedFrom ? `included from ${place(labels, f.includedFrom)}` : "main file"}</span>
              </button>
            </li>
          ))}
        </ul>
      </nav>
      <section className="detail" aria-label="File contents">
        <h2 className="file">{file.path}</h2>
        {file.lines.length === 0 && <p className="empty">The file is empty or was not evaluated.</p>}
        {first > 0 && (
          <button type="button" onClick={() => onTarget({ file: id, line: Math.max(1, first - AROUND) })}>
            Show earlier lines
          </button>
        )}
        <ol className="code" start={first + 1}>
          {lines.map((text, i) => {
            const n = first + i + 1;
            const chosen = n === target.line;
            return (
              <li
                key={n}
                ref={chosen ? marked : undefined}
                tabIndex={chosen ? -1 : undefined}
                className={`${chosen ? "chosen" : ""} ${marks.get(n) ?? ""} ${text.trimStart().startsWith("#") ? "comment" : ""}`}
              >
                <span className="number" aria-hidden="true">
                  {n}
                </span>
                <code>{text || " "}</code>
              </li>
            );
          })}
        </ol>
        {first + lines.length < file.lines.length && (
          <button type="button" onClick={() => onTarget({ file: id, line: first + lines.length + AROUND })}>
            Show later lines
          </button>
        )}
      </section>
    </div>
  );
}

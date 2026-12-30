import { useState } from "react";
import type { View } from "./api";
import { Source, type SourceProps } from "./Source";
import { severityCounts } from "./text";

const KINDS = [
  { id: "error", label: "Errors", one: "Error" },
  { id: "warning", label: "Warnings", one: "Warning" },
  { id: "notice", label: "Not evaluated or checked", one: "Notice" },
] as const;

export function FindingsPanel({ view, labels, onSource }: SourceProps & { view: View }) {
  const [hidden, setHidden] = useState<string[]>([]);
  const counts = severityCounts(view);
  const shown = view.findings.filter((f) => !hidden.includes(f.severity));
  if (view.findings.length === 0) return <p className="empty">No problems found.</p>;
  return (
    <>
      <fieldset className="filters">
        <legend>Show</legend>
        {KINDS.map((k) => (
          <label key={k.id}>
            <input
              type="checkbox"
              checked={!hidden.includes(k.id)}
              onChange={(e) => setHidden(e.target.checked ? hidden.filter((x) => x !== k.id) : [...hidden, k.id])}
            />
            {k.label} ({counts[k.id]})
          </label>
        ))}
      </fieldset>
      {shown.length === 0 ? (
        <p className="empty">All findings are hidden by the filter.</p>
      ) : (
        <ul className="findings">
          {shown.map((f, i) => (
            <li key={i} className={f.severity}>
              <span className={`tag ${f.severity}`}>{KINDS.find((k) => k.id === f.severity)?.one}</span>
              <p>{f.message}</p>
              {f.pos && <Source pos={f.pos} labels={labels} onSource={onSource} />}
            </li>
          ))}
        </ul>
      )}
    </>
  );
}

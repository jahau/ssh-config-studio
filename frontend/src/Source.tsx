import type { Pos } from "./api";
import { place } from "./text";

export interface SourceProps {
  labels: string[];
  onSource: (pos: Pos) => void;
}

/** A button that shows a line in the Files view. */
export function Source({ pos, labels, onSource }: SourceProps & { pos: Pos }) {
  return (
    <button type="button" className="source" onClick={() => onSource(pos)}>
      <span className="sr">Show line </span>
      {place(labels, pos)}
    </button>
  );
}

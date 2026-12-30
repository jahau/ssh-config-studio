import { useMemo, useRef, useState, type KeyboardEvent } from "react";
import type { View } from "./api";
import { curve, layout, NODE, START, type PlacedNode } from "./layout";
import { Source, type SourceProps } from "./Source";

interface Props extends SourceProps {
  view: View;
  onHost: (name: string) => void;
}

const kindText = { host: "", external: "not in the configuration", pattern: "pattern" } as Record<string, string>;
const shorten = (s: string, max: number) => (s.length > max ? `${s.slice(0, max - 1)}…` : s);

export function GraphPanel({ view, labels, onHost, onSource }: Props) {
  const placed = useMemo(() => layout(view.graph), [view]);
  const [focus, setFocus] = useState(START);
  const svg = useRef<SVGSVGElement>(null);

  if (view.graph.nodes.length === 0) {
    return <p className="empty">No host uses ProxyJump. ssh connects to all of them directly.</p>;
  }

  const names = new Set(placed.nodes.map((n) => n.name));
  const current = names.has(focus) ? focus : START;

  const move = (e: KeyboardEvent, from: PlacedNode) => {
    const inColumn = (c: number) => placed.nodes.filter((n) => n.column === c);
    let to: PlacedNode | undefined;
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      to = inColumn(from.column).find((n) => n.row === from.row + (e.key === "ArrowDown" ? 1 : -1));
    } else if (e.key === "ArrowRight" || e.key === "ArrowLeft") {
      const next = inColumn(from.column + (e.key === "ArrowRight" ? 1 : -1));
      to = next[Math.min(from.row, next.length - 1)];
    } else if ((e.key === "Enter" || e.key === " ") && from.node && from.node.kind !== "pattern") {
      e.preventDefault();
      onHost(from.name);
      return;
    } else return;
    e.preventDefault();
    if (to) {
      setFocus(to.name);
      svg.current?.querySelector<SVGGElement>(`[data-node="${placed.nodes.indexOf(to)}"]`)?.focus();
    }
  };

  return (
    <div className="graph">
      <p className="quiet">
        Connections go from left to right. Use the arrow keys to move between hosts and Enter to open one.
        {view.graph.truncated && " The graph is too large to show completely."}
      </p>
      <div className="canvas">
        <svg ref={svg} width={placed.width} height={placed.height} role="group" aria-label="ProxyJump graph">
          <defs>
            {["arrow", "arrow-loop"].map((id) => (
              <marker key={id} id={id} viewBox="0 0 8 8" refX="1" refY="4" markerWidth="7" markerHeight="7" orient="auto">
                <path d="M0 0 8 4 0 8z" />
              </marker>
            ))}
          </defs>
          {placed.edges.map((e) => (
            <path
              key={`${e.from.name}\n${e.to.name}`}
              className={e.loop ? "edge loop" : "edge"}
              d={curve(e)}
              markerEnd={`url(#${e.loop ? "arrow-loop" : "arrow"})`}
            />
          ))}
          {placed.nodes.map((n, i) => {
            const note = n.node ? kindText[n.node.kind] || (n.node.hostName !== n.name ? n.node.hostName : "") : "";
            const looped = placed.edges.some((e) => e.loop && (e.from === n || e.to === n));
            return (
              <g
                key={n.name}
                data-node={i}
                className={`node ${n.node?.kind ?? "start"} ${looped ? "looped" : ""}`}
                transform={`translate(${n.x} ${n.y})`}
                role={n.node && n.node.kind !== "pattern" ? "button" : "img"}
                aria-label={[n.name, note, looped ? "part of a loop" : ""].filter(Boolean).join(", ")}
                tabIndex={n.name === current ? 0 : -1}
                onFocus={() => setFocus(n.name)}
                onKeyDown={(e) => move(e, n)}
                onClick={() => n.node && n.node.kind !== "pattern" && onHost(n.name)}
              >
                <title>{note ? `${n.name} – ${note}` : n.name}</title>
                <rect width={NODE.width} height={NODE.height} rx={n.node ? 6 : 24} />
                <text x={NODE.width / 2} y={note ? 20 : 29} className="name">
                  {shorten(n.name, 21)}
                </text>
                {note && (
                  <text x={NODE.width / 2} y={37} className="address">
                    {shorten(note, 26)}
                  </text>
                )}
              </g>
            );
          })}
        </svg>
      </div>
      <h2>Connections</h2>
      <ul className="connections">
        {view.graph.edges.map((e) => (
          <li key={`${e.from}\n${e.to}`}>
            <span>
              <strong>{e.to}</strong> is reached through <strong>{e.from}</strong>
            </span>
            {e.loop && <span className="tag bad">loop</span>}
            <Source pos={e.pos} labels={labels} onSource={onSource} />
          </li>
        ))}
      </ul>
    </div>
  );
}

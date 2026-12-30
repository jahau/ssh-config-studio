import type { Graph, GraphNode } from "./api";

/** The name of the start node. It contains a space, so it cannot be a host name. */
export const START = "This computer";

export const NODE = { width: 168, height: 48, gapX: 76, gapY: 22, margin: 20 };

export interface PlacedNode {
  name: string;
  node: GraphNode | null; // null for this computer
  column: number;
  row: number;
  x: number;
  y: number;
}

export interface PlacedEdge {
  from: PlacedNode;
  to: PlacedNode;
  loop: boolean;
}

export interface Layout {
  nodes: PlacedNode[];
  edges: PlacedEdge[];
  width: number;
  height: number;
}

/**
 * Places jump hosts to the left of the hosts behind them. Connections that belong to a loop do not
 * count for the columns, which keeps the calculation finite.
 */
export function layout(graph: Graph): Layout {
  const byName = new Map(graph.nodes.map((n) => [n.name, n]));
  const edges = graph.edges.filter((e) => byName.has(e.from) && byName.has(e.to));
  const incoming = new Set(edges.map((e) => e.to));

  const next = new Map<string, string[]>();
  for (const e of edges) next.set(e.from, [...(next.get(e.from) ?? []), e.to]);

  // Depth-first search without recursion. It finds the connections that lead back.
  const back = new Set<string>();
  const state = new Map<string, "open" | "done">();
  const finished: string[] = [];
  const starts = [...graph.nodes].sort((a, b) => Number(incoming.has(a.name)) - Number(incoming.has(b.name)));
  for (const start of starts) {
    if (state.has(start.name)) continue;
    const stack = [{ name: start.name, i: 0 }];
    state.set(start.name, "open");
    while (stack.length > 0) {
      const top = stack[stack.length - 1]!;
      const to = next.get(top.name)?.[top.i++];
      if (to === undefined) {
        state.set(top.name, "done");
        finished.push(top.name);
        stack.pop();
      } else if (state.get(to) === "open") back.add(`${top.name}\n${to}`);
      else if (!state.has(to)) {
        state.set(to, "open");
        stack.push({ name: to, i: 0 });
      }
    }
  }

  const column = new Map(graph.nodes.map((n) => [n.name, 1]));
  for (const name of finished.reverse()) {
    for (const to of next.get(name) ?? []) {
      if (!back.has(`${name}\n${to}`)) column.set(to, Math.max(column.get(to)!, column.get(name)! + 1));
    }
  }

  // Loops go below the working routes, where the line that leads back has room.
  const looped = new Set(edges.filter((e) => e.loop).flatMap((e) => [e.from, e.to]));
  const placed = new Map<string, PlacedNode>();
  const place = (name: string, node: GraphNode | null, col: number, row: number) => {
    placed.set(name, {
      name,
      node,
      column: col,
      row,
      x: NODE.margin + col * (NODE.width + NODE.gapX),
      y: NODE.margin + row * (NODE.height + NODE.gapY),
    });
  };
  const columns: string[][] = [];
  for (const n of graph.nodes) (columns[column.get(n.name)!] ??= []).push(n.name);
  for (let c = 1; c < columns.length; c++) {
    const rowOf = (name: string) => {
      const rows = edges.filter((e) => e.to === name && placed.has(e.from)).map((e) => placed.get(e.from)!.row);
      return rows.length > 0 ? rows.reduce((a, b) => a + b, 0) / rows.length : Number.MAX_SAFE_INTEGER;
    };
    const order = (columns[c] ?? []).map((name) => ({ name, row: rowOf(name) }));
    order.sort((a, b) => Number(looped.has(a.name)) - Number(looped.has(b.name)) || a.row - b.row || a.name.localeCompare(b.name));
    order.forEach(({ name }, row) => place(name, byName.get(name)!, c, row));
  }
  if (graph.nodes.length > 0) place(START, null, 0, 0);

  const all = [...placed.values()].sort((a, b) => a.column - b.column || a.row - b.row);
  const direct = graph.nodes
    .filter((n) => !incoming.has(n.name))
    .map((n) => ({ from: placed.get(START)!, to: placed.get(n.name)!, loop: false }));
  return {
    nodes: all,
    edges: [...direct, ...edges.map((e) => ({ from: placed.get(e.from)!, to: placed.get(e.to)!, loop: e.loop }))],
    width: Math.max(0, ...all.map((n) => n.x + NODE.width)) + NODE.margin,
    height: Math.max(0, ...all.map((n) => n.y + NODE.height)) + NODE.margin + 28,
  };
}

/** The curve of a connection. One that leads back goes around below the nodes. */
export function curve(e: PlacedEdge): string {
  const { width, height } = NODE;
  if (e.to.column > e.from.column) {
    const [x1, y1, x2, y2] = [e.from.x + width, e.from.y + height / 2, e.to.x - 7, e.to.y + height / 2];
    const bend = (x2 - x1) / 2;
    return `M${x1} ${y1} C${x1 + bend} ${y1} ${x2 - bend} ${y2} ${x2} ${y2}`;
  }
  const x1 = e.from.x + width * (e.from === e.to ? 0.75 : 0.5);
  const x2 = e.to.x + width * (e.from === e.to ? 0.25 : 0.5);
  const [y1, y2] = [e.from.y + height, e.to.y + height + 7];
  const low = Math.max(y1, y2) + 30;
  return `M${x1} ${y1} C${x1} ${low} ${x2} ${low} ${x2} ${y2}`;
}

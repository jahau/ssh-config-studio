import { describe, expect, it } from "vitest";
import type { Graph } from "../src/api";
import { curve, layout, START } from "../src/layout";
import { fileLabels } from "../src/text";

const pos = { file: 0, line: 1 };
function graph(...edges: [string, string, boolean?][]): Graph {
  const names = [...new Set(edges.flatMap(([a, b]) => [a, b]))];
  return {
    nodes: names.map((name) => ({ name, kind: "host", hostName: name, pos })),
    edges: edges.map(([from, to, loop = false]) => ({ from, to, loop, pos })),
    truncated: false,
  } as Graph;
}
const columns = (g: Graph) => Object.fromEntries(layout(g).nodes.map((n) => [n.name, n.column]));

describe("layout", () => {
  it("puts each host behind all of its jump hosts", () => {
    expect(columns(graph(["a", "b"], ["b", "c"], ["a", "c"]))).toEqual({ [START]: 0, a: 1, b: 2, c: 3 });
  });

  it("connects this computer only to hosts without a jump host", () => {
    const direct = layout(graph(["a", "b"], ["c", "b"])).edges.filter((e) => e.from.name === START);
    expect(direct.map((e) => e.to.name).sort()).toEqual(["a", "c"]);
  });

  it.each([
    ["itself", graph(["a", "a", true])],
    ["two hosts", graph(["a", "b", true], ["b", "a", true])],
    ["a host behind a loop", graph(["a", "b", true], ["b", "a", true], ["a", "c"])],
  ])("ends for a loop of %s", (_, g) => {
    const l = layout(g);
    expect(l.nodes).toHaveLength(g.nodes.length + 1);
    expect(l.edges.some((e) => e.from.name === START)).toBe(false);
    for (const e of l.edges) expect(curve(e)).not.toMatch(/NaN|undefined/);
  });

  it("never puts two hosts in the same place", () => {
    const edges = Array.from({ length: 400 }, (_, i): [string, string] => [`h${Math.floor(i / 3)}`, `h${i + 1}`]);
    const l = layout(graph(...edges));
    expect(new Set(l.nodes.map((n) => `${n.x},${n.y}`)).size).toBe(l.nodes.length);
  });

  it("handles the longest chain that the application sends", () => {
    const g = graph(...Array.from({ length: 499 }, (_, i): [string, string] => [`h${i}`, `h${i + 1}`]));
    expect(layout(g).nodes).toHaveLength(501);
  });

  it("is empty without connections", () => {
    expect(layout(graph()).nodes).toEqual([]);
  });
});

describe("fileLabels", () => {
  it("uses as much of the path as needed", () => {
    expect(fileLabels(["/h/.ssh/config", "/h/a/x.conf", "/h/b/x.conf"])).toEqual(["config", "a/x.conf", "b/x.conf"]);
    expect(fileLabels(["C:\\Users\\a\\.ssh\\config", "C:\\x.conf"])).toEqual(["config", "x.conf"]);
    // The same file, included twice.
    expect(fileLabels(["/a/config", "/a/config"])).toEqual(["config", "config"]);
  });
});

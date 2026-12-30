import type { Host, Pos, View } from "./api";

/** Error messages from Go start with a small letter, or with a path. */
export const sentence = (s: string) => (/^[a-z]+ /.test(s) ? s.charAt(0).toUpperCase() + s.slice(1) : s);

export const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`;

/** The last part of a path, for either kind of separator. */
export const baseName = (path: string) => path.split(/[\\/]/).pop() || path;

/** A short name for each file that is different from the others. */
export function fileLabels(paths: string[]): string[] {
  return paths.map((path) => {
    const parts = path.split(/[\\/]/);
    for (let n = 1; n < parts.length; n++) {
      const label = parts.slice(-n).join("/");
      if (paths.every((p) => p === path || !`/${p.split(/[\\/]/).join("/")}`.endsWith(`/${label}`))) return label;
    }
    return path;
  });
}

export const place = (labels: string[], pos: Pos) => `${labels[pos.file] ?? "?"}:${pos.line}`;

export const identityText: Record<string, string> = {
  present: "File exists",
  missing: "Missing",
  folder: "Is a folder",
  "too-open": "Readable by others",
  unchecked: "Not checked",
  none: "No key files",
};

export const isUncertain = (h: Host) => h.settings.some((s) => s.possible.length > 0);

export const routeText = (h: Host) => ["This computer", ...h.route.hops.map((x) => x.name), h.name].join(" → ");

export const problemText: Record<string, string> = {
  loop: "ProxyJump leads back to a host that is already part of the route.",
  "too-long": "The route has too many hops and was not followed to its start.",
  malformed: "A ProxyJump value on this route is not valid.",
};

export function severityCounts(view: View) {
  const count = (s: string) => view.findings.filter((f) => f.severity === s).length;
  return { error: count("error"), warning: count("warning"), notice: count("notice") };
}

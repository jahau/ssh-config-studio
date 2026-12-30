/**
 * Checks the licences of all npm packages, and that docs/license-review.md lists every Go module of
 * the application. Then it writes the notices for everything that is part of the built program.
 */
import { execFileSync } from "node:child_process";
import { readFileSync, readdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const ALLOWED = new Set([
  "MIT", "MIT-0", "ISC", "0BSD", "BSD-2-Clause", "BSD-3-Clause", "Apache-2.0", "BlueOak-1.0.0",
  "CC0-1.0", "CC-BY-4.0", "Python-2.0", "Unlicense", "MPL-2.0",
]);
/** Copyleft or attribution terms are fine for build tools, but not in what is distributed. */
const DISTRIBUTED = new Set(["MIT", "ISC", "0BSD", "BSD-2-Clause", "BSD-3-Clause", "Apache-2.0"]);

const root = fileURLToPath(new URL("../../", import.meta.url));
const frontend = join(root, "frontend");
const problems: string[] = [];
let notices = "SSH Config Studio includes the following third-party software.\n";
const unix = (s: string) => s.replaceAll("\r\n", "\n").trim();
const add = (title: string, dir: string) => {
  const files = readdirSync(dir).filter((f) => /^(licen[cs]e|copying|notice)/i.test(f)).sort();
  if (files.length === 0) problems.push(`${title}: no licence file`);
  notices += `\n${"=".repeat(72)}\n${title}\n\n${files.map((f) => unix(readFileSync(join(dir, f), "utf8"))).join("\n\n")}\n`;
};
const go = (args: string[], env: NodeJS.ProcessEnv = {}) =>
  execFileSync("go", args, { cwd: root, encoding: "utf8", env: { ...process.env, ...env } }).trim();

add(`Go standard library ${go(["env", "GOVERSION"])} (BSD-3-Clause)`, go(["env", "GOROOT"]));

const review = readFileSync(join(root, "docs/license-review.md"), "utf8");
const modules = new Map<string, string>();
for (const [GOOS, tags] of Object.entries({
  linux: "desktop,production,webkit2_41",
  windows: "desktop,production",
  darwin: "desktop,production",
})) {
  const format = "{{with .Module}}{{if not .Main}}{{.Path}}@{{.Version}}\t{{.Dir}}{{end}}{{end}}";
  const list = go(["list", "-tags", tags, "-deps", "-f", format, "."], { GOOS, GOARCH: "amd64", CGO_ENABLED: "1" });
  for (const line of list.split(/\r?\n/)) {
    const [name, dir] = line.split("\t");
    if (name && dir) modules.set(name, dir);
  }
}
for (const [name, dir] of [...modules].sort(([a], [b]) => (a < b ? -1 : 1))) {
  const row = review.split("\n").find((l) => l.includes(`\`${name}\``));
  const license = row?.split("|")[2]?.trim();
  if (!license) problems.push(`${name}: not in docs/license-review.md`);
  add(`${name} (${license})`, dir);
}

interface Entry {
  version?: string;
  license?: string;
  dev?: boolean;
  devOptional?: boolean;
}
const lock = JSON.parse(readFileSync(join(frontend, "package-lock.json"), "utf8")) as { packages: Record<string, Entry> };
const accepts = (allowed: Set<string>, expression = "") => {
  const text = expression.replace(/[()]/g, "");
  return text.includes(" AND ")
    ? text.split(" AND ").every((l) => allowed.has(l))
    : text.split(" OR ").some((l) => allowed.has(l));
};
for (const [path, entry] of Object.entries(lock.packages)) {
  if (!path) continue;
  const name = path.replace(/^.*node_modules\//, "");
  const distributed = !entry.dev && !entry.devOptional;
  if (!accepts(distributed ? DISTRIBUTED : ALLOWED, entry.license)) {
    problems.push(`${name}: ${entry.license ?? "no licence"}`);
  }
  if (distributed) add(`${name} ${entry.version} (${entry.license})`, join(frontend, path));
}

if (problems.length > 0) {
  console.error(`Licences to review:\n${problems.join("\n")}`);
  process.exit(1);
}
const target = join(root, "THIRD-PARTY-NOTICES.txt");
if (process.argv.includes("--check")) {
  if (readFileSync(target, "utf8").replaceAll("\r\n", "\n") !== notices) {
    console.error("THIRD-PARTY-NOTICES.txt is out of date. Run npm run licenses in the frontend folder.");
    process.exit(1);
  }
} else writeFileSync(target, notices);
console.log(`${modules.size} Go modules and ${Object.keys(lock.packages).length - 1} npm packages checked.`);

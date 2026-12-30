import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { Api, Comparison, Pos, View } from "./api";
import { ComparePanel } from "./ComparePanel";
import { FilesPanel } from "./FilesPanel";
import { FindingsPanel } from "./FindingsPanel";
import { GraphPanel } from "./GraphPanel";
import { HostsPanel } from "./HostsPanel";
import { ReportPanel } from "./ReportPanel";
import { Tabs } from "./Tabs";
import { fileLabels, plural, sentence, severityCounts } from "./text";

const TABS = ["hosts", "graph", "findings", "files", "compare", "report"] as const;
type Tab = (typeof TABS)[number];

export function App({ api }: { api: Api }) {
  const [started, setStarted] = useState(false);
  const [version, setVersion] = useState("");
  const [view, setView] = useState<View | null>(null);
  const [comparison, setComparison] = useState<Comparison | null>(null);
  const [tab, setTab] = useState<Tab>("hosts");
  const [selected, setSelected] = useState<string | null>(null);
  const [target, setTarget] = useState<Pos>({ file: 0, line: 0 });
  const [error, setError] = useState("");
  const [status, setStatus] = useState("");
  const [busy, setBusy] = useState(false);
  const running = useRef(false);

  /** Runs one action at a time and shows its error. */
  const run = useCallback(async (action: () => Promise<void>) => {
    if (running.current) return;
    running.current = true;
    setBusy(true);
    setError("");
    setStatus("");
    try {
      await action();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      running.current = false;
      setBusy(false);
    }
  }, []);

  const show = useCallback((next: View | null, keep = false) => {
    if (!next) return;
    setView(next);
    setSelected((old) =>
      keep && next.hosts.some((h) => h.name === old) ? old : (next.hosts[0]?.name ?? null),
    );
    setTarget({ file: 0, line: 0 });
    if (!keep) setTab("hosts");
    setStatus(`${plural(next.hosts.length, "host")} in ${plural(next.files.length, "file")}`);
  }, []);

  useEffect(() => {
    let current = true;
    api.start().then(
      (s) => {
        if (!current) return;
        setVersion(s.version);
        if (s.error) setError(s.error);
        if (s.view) show(s.view);
        if (s.comparison) {
          setComparison(s.comparison);
          setTab("compare");
        }
        setStarted(true);
      },
      (e: unknown) => {
        if (!current) return;
        setError(String(e));
        setStarted(true);
      },
    );
    return () => {
      current = false;
    };
  }, [api, show]);

  // After the first real screen, so that the smoke test also covers the drawing.
  useEffect(() => {
    if (started) void api.ready(view?.hosts.length ?? 0);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [started]);

  const choose = useCallback(() => run(async () => show(await api.chooseConfig())), [api, run, show]);
  const reload = useCallback(() => run(async () => show(await api.reload(), true)), [api, run, show]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const mod = e.ctrlKey || e.metaKey;
      if (mod && e.key.toLowerCase() === "o") {
        e.preventDefault();
        void choose();
      } else if (e.key === "F5" || (mod && e.key.toLowerCase() === "r")) {
        e.preventDefault();
        if (view) void reload();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [choose, reload, view]);

  // The button that opened the first file is gone then, so the focus moves to the view.
  const isOpen = view !== null || comparison !== null;
  useEffect(() => {
    if (isOpen) document.querySelector<HTMLElement>('[role="tab"][aria-selected="true"]')?.focus();
  }, [isOpen]);

  const labels = useMemo(() => fileLabels(view?.files.map((f) => f.path) ?? []), [view]);
  const openSource = useCallback((pos: Pos) => {
    setTarget({ ...pos });
    setTab("files");
  }, []);
  const openHost = useCallback((name: string) => {
    setSelected(name);
    setTab("hosts");
  }, []);

  if (!started) return <main className="welcome" aria-busy="true" />;

  const counts = view ? severityCounts(view) : null;
  const tabs = TABS.filter((t) => view !== null || t === "compare").map((id) => ({
    id,
    label: { hosts: "Hosts", graph: "Jump graph", findings: "Findings", files: "Files", compare: "Compare", report: "Report" }[id],
    count: id === "findings" && counts ? counts.error + counts.warning : 0,
  }));

  return (
    <div className="shell">
      <header className="bar">
        <div className="where">
          <h1>SSH Config Studio</h1>
          {view && (
            <p>
              <span className="path" title={view.path}>
                {view.sample ? "Sample configuration" : view.path}
              </span>
              <span className="home">
                ~ is {view.home}
                {!view.sample && (
                  <button type="button" className="link" disabled={busy} onClick={() => run(async () => show(await api.chooseHome(), true))}>
                    Change
                    <span className="sr"> the home folder</span>
                  </button>
                )}
              </span>
            </p>
          )}
        </div>
        {isOpen && (
          <div className="actions">
            <button type="button" disabled={busy} onClick={choose}>
              Open…
            </button>
            {view && (
              <>
                <button type="button" disabled={busy} onClick={reload}>
                  Reload
                </button>
                <button
                  type="button"
                  disabled={busy}
                  title="Contains names, addresses and commands in clear text"
                  onClick={() =>
                    run(async () => {
                      const path = await api.saveSnapshot();
                      if (path) setStatus(`Private snapshot saved to ${path}`);
                    })
                  }
                >
                  Save snapshot…
                </button>
              </>
            )}
          </div>
        )}
      </header>

      {error && (
        <p className="alert" role="alert">
          {sentence(error)}
          <button type="button" className="link" onClick={() => setError("")}>
            Dismiss
          </button>
        </p>
      )}
      <p className={isOpen ? "status" : "sr"} role="status">
        {status}
      </p>
      {view?.incomplete && (
        <p className="note">
          Some parts could not be read or evaluated, so results may be incomplete.{" "}
          <button type="button" className="link" onClick={() => setTab("findings")}>
            See the findings
          </button>
        </p>
      )}

      {!isOpen ? (
        <main className="welcome">
          <h2>See what your SSH configuration does</h2>
          <p>
            Files are read on this computer. No host is contacted, no command is run, and no private key is opened.
          </p>
          <div className="choices">
            <button type="button" className="primary" disabled={busy} onClick={choose}>
              Open a configuration…
            </button>
            <button type="button" disabled={busy} onClick={() => run(async () => show(await api.openDefault()))}>
              Open my ~/.ssh/config
            </button>
            <button type="button" disabled={busy} onClick={() => run(async () => show(await api.openSample()))}>
              Try the sample
            </button>
          </div>
          <p>
            <button type="button" className="link" onClick={() => setComparison({ before: "", after: "" })}>
              Compare two files or snapshots
            </button>
          </p>
          <p className="version">Version {version}</p>
        </main>
      ) : (
        <Tabs tabs={tabs} active={view ? tab : "compare"} onChange={setTab}>
          {(id) => {
            if (id === "compare" || !view) {
              return <ComparePanel api={api} run={run} busy={busy} view={view} value={comparison} onChange={setComparison} />;
            }
            switch (id) {
              case "hosts":
                return (
                  <HostsPanel api={api} view={view} labels={labels} selected={selected} onSelect={setSelected} onSource={openSource} />
                );
              case "graph":
                return <GraphPanel view={view} labels={labels} onHost={openHost} onSource={openSource} />;
              case "findings":
                return <FindingsPanel view={view} labels={labels} onSource={openSource} />;
              case "files":
                return <FilesPanel view={view} labels={labels} target={target} onTarget={setTarget} />;
              case "report":
                return <ReportPanel api={api} run={run} busy={busy} view={view} onSaved={(p) => setStatus(`Report saved to ${p}`)} />;
            }
          }}
        </Tabs>
      )}
    </div>
  );
}

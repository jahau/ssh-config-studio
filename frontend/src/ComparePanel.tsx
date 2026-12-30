import type { Api, Comparison, EntryDiff, Side, View } from "./api";
import { plural } from "./text";

interface Props {
  api: Api;
  run: (action: () => Promise<void>) => Promise<void>;
  busy: boolean;
  view: View | null;
  value: Comparison | null;
  onChange: (c: Comparison) => void;
}

export function ComparePanel({ api, run, busy, view, value, onChange }: Props) {
  const act = (action: () => Promise<Comparison | null>) =>
    run(async () => {
      const c = await action();
      if (c) onChange(c);
    });
  const diff = value?.diff;
  return (
    <>
      <div className="sides">
        {(["before", "after"] as Side[]).map((side) => (
          <section key={side} aria-labelledby={`side-${side}`}>
            <h2 id={`side-${side}`}>{side === "before" ? "Before" : "After"}</h2>
            <p className="path">{value?.[side] || "Nothing chosen"}</p>
            <button type="button" disabled={busy} onClick={() => act(() => api.chooseSide(side))}>
              Choose a file…
            </button>
            {view && (
              <button type="button" disabled={busy} onClick={() => act(() => api.useOpen(side))}>
                Use the open configuration
              </button>
            )}
          </section>
        ))}
      </div>
      {(!view || view.sample) && !diff && (
        <p>
          <button type="button" className="link" disabled={busy} onClick={() => act(() => api.compareSample())}>
            Compare two versions of the sample
          </button>
        </p>
      )}
      {!diff ? (
        <p className="quiet">
          Choose two snapshots, two configuration files, or one of each. The comparison shows how the settings of each host
          change, not only which lines are different.
        </p>
      ) : (
        <div aria-live="polite">
          {diff.incomplete && (
            <p className="note">At least one side could not be read or evaluated completely. A difference may be missing here.</p>
          )}
          <Entries title="Hosts" entries={diff.hosts} none="All hosts have the same settings." />
          <p className="quiet">{plural(diff.unchanged, "host")} without changes.</p>
          <Entries title="General sections" entries={diff.sections} none="The general sections are the same." />
        </div>
      )}
    </>
  );
}

const order = ["changed", "removed", "added"];
const sign = { added: "+", removed: "−", changed: "~" } as Record<string, string>;

function Entries({ title, entries, none }: { title: string; entries: EntryDiff[]; none: string }) {
  return (
    <section>
      <h2>{title}</h2>
      {entries.length === 0 && <p className="empty">{none}</p>}
      {[...entries].sort((a, b) => order.indexOf(a.kind) - order.indexOf(b.kind)).map((e) => (
        <article key={e.name} className="diff">
          <h3>
            {e.name} <span className={`tag ${e.kind}`}>{e.kind}</span>
          </h3>
          {e.changes.length > 0 && (
            <table>
              <thead>
                <tr>
                  <th scope="col">Setting</th>
                  <th scope="col">Before</th>
                  <th scope="col">After</th>
                </tr>
              </thead>
              <tbody>
                {e.changes.map((c) => (
                  <tr key={c.name}>
                    <th scope="row">
                      <span aria-hidden="true">{sign[c.kind]} </span>
                      {c.name}
                      {c.uncertain && <span className="tag">uncertain</span>}
                    </th>
                    <td>{c.before.length > 0 ? c.before.map((v, i) => <code key={i}>{v}</code>) : <span className="quiet">not set</span>}</td>
                    <td>{c.after.length > 0 ? c.after.map((v, i) => <code key={i}>{v}</code>) : <span className="quiet">not set</span>}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </article>
      ))}
    </section>
  );
}

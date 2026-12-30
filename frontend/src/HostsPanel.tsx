import { useEffect, useId, useState, type FormEvent } from "react";
import type { Api, Host, View } from "./api";
import { Source, type SourceProps } from "./Source";
import { identityText, isUncertain, problemText, routeText, sentence } from "./text";

interface Props extends SourceProps {
  api: Api;
  view: View;
  selected: string | null;
  onSelect: (name: string) => void;
}

export function HostsPanel({ api, view, labels, selected, onSelect, onSource }: Props) {
  const [filter, setFilter] = useState("");
  const [name, setName] = useState("");
  const [found, setFound] = useState<Host | null>(null);
  const [error, setError] = useState("");
  const id = useId();

  const listed = view.hosts.find((h) => h.name === selected);
  const shown = listed ?? (found?.name === selected ? found : undefined);

  // The graph can ask for a jump host that is not in the list, and a reload makes old results stale.
  useEffect(() => {
    if (!selected || listed) return;
    let current = true;
    api.lookup(selected).then(
      (h) => current && setFound(h),
      (e: unknown) => current && setError(String(e)),
    );
    return () => {
      current = false;
    };
  }, [api, listed, selected, view]);

  const lookup = async (e: FormEvent) => {
    e.preventDefault();
    setError("");
    try {
      const h = await api.lookup(name);
      setFound(h);
      onSelect(h.name);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };
  const needle = filter.trim().toLowerCase();
  const hosts = view.hosts.filter((h) => `${h.name} ${h.hostName} ${h.user}`.toLowerCase().includes(needle));

  return (
    <div className="split">
      <section className="side" aria-label="Host list">
        <label htmlFor={`${id}f`}>Filter</label>
        <input id={`${id}f`} type="search" value={filter} onChange={(e) => setFilter(e.target.value)} autoComplete="off" />
        <ul className="hosts">
          {hosts.map((h) => (
            <li key={h.name}>
              <button type="button" aria-current={h.name === selected ? "true" : undefined} onClick={() => onSelect(h.name)}>
                <strong>{h.name}</strong>
                <span>{h.hostName === h.name ? "same address" : h.hostName}</span>
                {h.route.problem && <span className="tag bad">route problem</span>}
              </button>
            </li>
          ))}
        </ul>
        {hosts.length === 0 && (
          <p className="empty">{view.hosts.length === 0 ? "No Host line names a single host. Look up a name below." : "No host matches the filter."}</p>
        )}
        <form onSubmit={lookup} className="lookup">
          <label htmlFor={`${id}n`}>Settings for any name</label>
          <div>
            <input
              id={`${id}n`}
              value={name}
              placeholder="web.example.com"
              onChange={(e) => setName(e.target.value)}
              autoComplete="off"
              spellCheck={false}
              aria-describedby={error ? `${id}e` : undefined}
              aria-invalid={error !== ""}
            />
            <button type="submit">Look up</button>
          </div>
          {error && (
            <p id={`${id}e`} className="field-error" role="alert">
              {sentence(error)}
            </p>
          )}
        </form>
      </section>
      <section className="detail" aria-label="Host settings">
        {shown ? <HostDetail host={shown} listed={shown === listed} labels={labels} onSource={onSource} /> : <p className="empty">Choose a host.</p>}
      </section>
    </div>
  );
}

function HostDetail({ host, listed, labels, onSource }: SourceProps & { host: Host; listed: boolean }) {
  const source = { labels, onSource };
  return (
    <article>
      <h2>{host.name}</h2>
      {!listed && <p className="quiet">Looked up by name. No Host line lists it literally.</p>}
      <dl className="facts">
        <div>
          <dt>Address</dt>
          <dd>{host.hostName}</dd>
        </div>
        <div>
          <dt>User</dt>
          <dd>{host.user || "your local user name"}</dd>
        </div>
        <div>
          <dt>Port</dt>
          <dd>{host.port}</dd>
        </div>
      </dl>

      <h3>Route</h3>
      <p className={host.route.problem ? "route broken" : "route"}>
        {host.route.problem === "loop" ? host.route.loopNames.join(" → ") : routeText(host)}
      </p>
      {host.route.problem && <p className="problem">{problemText[host.route.problem]}</p>}

      {isUncertain(host) && (
        <p className="note">
          A Match section that was not evaluated could change the settings marked “possible”. Section:{" "}
          {host.unevaluated.map((p) => (
            <Source key={`${p.file}:${p.line}`} pos={p} {...source} />
          ))}
        </p>
      )}

      {host.identity.length > 0 && (
        <>
          <h3>Key files</h3>
          <ul className="keys">
            {host.identity.map((i) => (
              <li key={i.value}>
                <span className={`tag ${i.status === "present" ? "good" : i.status === "unchecked" || i.status === "none" ? "" : "bad"}`}>
                  {identityText[i.status] ?? i.status}
                </span>
                <code>{i.path}</code>
                <Source pos={i.pos} {...source} />
                <span className="quiet">{i.note}</span>
              </li>
            ))}
          </ul>
        </>
      )}

      <h3>Settings</h3>
      {host.settings.length === 0 ? (
        <p className="empty">No section applies, so ssh uses its defaults.</p>
      ) : (
        <table>
          <thead>
            <tr>
              <th scope="col">Setting</th>
              <th scope="col">Value</th>
              <th scope="col">Source</th>
            </tr>
          </thead>
          {host.settings.map((s) => (
            <tbody key={s.keyword}>
              {[
                ...s.possible.map((v) => ({ v, kind: "possible" })),
                ...s.values.map((v) => ({ v, kind: "" })),
                ...s.ignored.map((v) => ({ v, kind: "ignored" })),
              ].map(({ v, kind }, i) => (
                <tr key={`${v.pos.file}:${v.pos.line}`} className={kind}>
                  {i === 0 && (
                    <th scope="rowgroup" rowSpan={s.values.length + s.ignored.length + s.possible.length}>
                      {s.name}
                    </th>
                  )}
                  <td>
                    <code>{v.value}</code>
                    {kind && <span className="tag">{kind}</span>}
                  </td>
                  <td>
                    <Source pos={v.pos} {...source} />
                  </td>
                </tr>
              ))}
            </tbody>
          ))}
        </table>
      )}
    </article>
  );
}

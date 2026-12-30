import { useEffect, useState } from "react";
import type { Api, Format, ReportOptions, View } from "./api";

interface Props {
  api: Api;
  run: (action: () => Promise<void>) => Promise<void>;
  busy: boolean;
  view: View;
  onSaved: (path: string) => void;
}

const CHOICES = [
  { id: "names", label: "Host names" },
  { id: "addresses", label: "Addresses and user names" },
  { id: "paths", label: "File paths" },
] as const;

export function ReportPanel({ api, run, busy, view, onSaved }: Props) {
  const [options, setOptions] = useState<ReportOptions>({ names: false, addresses: false, paths: false });
  const [format, setFormat] = useState<Format>("markdown");
  const [preview, setPreview] = useState("");

  useEffect(() => {
    let current = true;
    api.previewReport(options, format).then(
      (text) => current && setPreview(text),
      (e: unknown) => current && setPreview(String(e)),
    );
    return () => {
      current = false;
    };
  }, [api, options, format, view]);

  return (
    <div className="split report">
      <section className="side" aria-label="Report settings">
        <fieldset>
          <legend>Include in clear text</legend>
          {CHOICES.map((c) => (
            <label key={c.id}>
              <input type="checkbox" checked={options[c.id]} onChange={(e) => setOptions({ ...options, [c.id]: e.target.checked })} />
              {c.label}
            </label>
          ))}
        </fieldset>
        <p className="quiet">
          Everything that is not selected becomes a placeholder such as host-1. Commands and environment values are never
          included.
        </p>
        <fieldset>
          <legend>Format</legend>
          {(["markdown", "json"] as const).map((f) => (
            <label key={f}>
              <input type="radio" name="format" checked={format === f} onChange={() => setFormat(f)} />
              {f === "json" ? "JSON" : "Markdown"}
            </label>
          ))}
        </fieldset>
        <button
          type="button"
          className="primary"
          disabled={busy}
          onClick={() =>
            run(async () => {
              const path = await api.saveReport(options, format);
              if (path) onSaved(path);
            })
          }
        >
          Save report…
        </button>
      </section>
      <section className="detail" aria-label="Preview">
        <h2>Preview</h2>
        <pre tabIndex={0}>{preview}</pre>
      </section>
    </div>
  );
}

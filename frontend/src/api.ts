/** The functions of the Go side. Those that open a dialog return null when the user cancels. */
import * as go from "../wailsjs/go/app/App";
import type { app, diag, report, resolve, snapshot } from "../wailsjs/go/models";

/** Plain data without the helper methods of the generated classes. */
type Plain<T> = T extends (infer U)[]
  ? Plain<U>[]
  : T extends object
    ? { [K in keyof T as K extends "convertValues" ? never : K]: Plain<T[K]> }
    : T;

export type Pos = Plain<diag.Pos>;
export type Finding = Plain<diag.Finding>;
export type Host = Plain<resolve.Host>;
export type Setting = Plain<resolve.Setting>;
export type Graph = Plain<resolve.Graph>;
export type GraphNode = Plain<resolve.Node>;
export type EntryDiff = Plain<snapshot.EntryDiff>;
export type ReportOptions = Plain<report.Options>;
export type View = Plain<app.View>;
export type Start = Omit<Plain<app.Start>, "view" | "comparison"> & {
  view?: View | null;
  comparison?: Comparison | null;
};
export type Comparison = Omit<Plain<app.Comparison>, "diff"> & { diff?: Plain<snapshot.Diff> | null };
export type Side = "before" | "after";
export type Format = "markdown" | "json";

export interface Api {
  start(): Promise<Start>;
  ready(hosts: number): Promise<void>;
  chooseConfig(): Promise<View | null>;
  openDefault(): Promise<View | null>;
  openSample(): Promise<View | null>;
  reload(): Promise<View | null>;
  chooseHome(): Promise<View | null>;
  lookup(name: string): Promise<Host>;
  saveSnapshot(): Promise<string>;
  chooseSide(side: Side): Promise<Comparison | null>;
  useOpen(side: Side): Promise<Comparison | null>;
  compareSample(): Promise<Comparison | null>;
  previewReport(options: ReportOptions, format: Format): Promise<string>;
  saveReport(options: ReportOptions, format: Format): Promise<string>;
}

export const api: Api = {
  start: go.Start,
  ready: go.Ready,
  chooseConfig: go.ChooseConfig,
  openDefault: go.OpenDefault,
  openSample: go.OpenSample,
  reload: go.Reload,
  chooseHome: go.ChooseHome,
  lookup: go.Lookup,
  saveSnapshot: go.SaveSnapshot,
  chooseSide: go.ChooseSide,
  useOpen: go.UseOpen,
  compareSample: go.CompareSample,
  previewReport: go.PreviewReport,
  saveReport: go.SaveReport,
};

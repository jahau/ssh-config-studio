import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import type { Api, Comparison, Host, View } from "../src/api";
import { App } from "../src/App";
// Written by the Go tests, so that both sides are tested with the same data.
import comparisonJson from "./fixtures/comparison.json";
import viewJson from "./fixtures/view.json";

const view = viewJson as unknown as View;
const comparison = comparisonJson as unknown as Comparison;

function fake(over: Partial<Api> = {}): Api {
  return {
    start: vi.fn(async () => ({ version: "1.2.3", error: "" })),
    ready: vi.fn(async () => undefined),
    chooseConfig: vi.fn(async () => null),
    openDefault: vi.fn(async () => view),
    openSample: vi.fn(async () => view),
    reload: vi.fn(async () => view),
    chooseHome: vi.fn(async () => null),
    lookup: vi.fn(async (name: string) => ({ ...view.hosts[0]!, name, hostName: name }) as Host),
    saveSnapshot: vi.fn(async () => "/tmp/x.json"),
    chooseSide: vi.fn(async () => null),
    useOpen: vi.fn(async () => comparison),
    compareSample: vi.fn(async () => comparison),
    previewReport: vi.fn(async (o, f) => `${f} ${JSON.stringify(o)}`),
    saveReport: vi.fn(async () => "/tmp/r.md"),
    ...over,
  };
}

async function openSample(over: Partial<Api> = {}) {
  const user = userEvent.setup();
  const api = fake(over);
  render(<App api={api} />);
  await user.click(await screen.findByRole("button", { name: "Try the sample" }));
  await screen.findByRole("tablist");
  return { user, api };
}

const tab = (name: RegExp) => screen.getByRole("tab", { name });

describe("App", () => {
  it("opens nothing by itself", async () => {
    const api = fake();
    render(<App api={api} />);
    await screen.findByRole("button", { name: "Try the sample" });
    for (const f of [api.openDefault, api.chooseConfig, api.openSample]) expect(f).not.toHaveBeenCalled();
    expect(api.ready).toHaveBeenCalledWith(0);
  });

  it("stays as it is when a dialog is cancelled, and shows errors", async () => {
    const user = userEvent.setup();
    const api = fake({ openDefault: async () => Promise.reject("the file does not exist") });
    render(<App api={api} />);
    await user.click(await screen.findByRole("button", { name: /Open a configuration/ }));
    expect(screen.queryByRole("tablist")).toBeNull();
    await user.click(screen.getByRole("button", { name: /Open my/ }));
    expect((await screen.findByRole("alert")).textContent).toContain("The file does not exist");
  });

  it("can be used with the keyboard only", async () => {
    const user = userEvent.setup();
    render(<App api={fake()} />);
    await screen.findByRole("button", { name: "Try the sample" });
    await user.tab();
    await user.tab();
    await user.tab();
    await user.keyboard("{Enter}");
    await waitFor(() => expect(document.activeElement).toBe(tab(/Hosts/)));
    await user.keyboard("{ArrowRight}");
    expect(document.activeElement).toBe(tab(/Jump graph/));
    await user.tab();
    expect(document.activeElement?.getAttribute("aria-label")).toBe("This computer");
    await user.keyboard("{ArrowRight}");
    expect(document.activeElement?.getAttribute("aria-label")).toContain("gateway");
    await user.keyboard("{Enter}");
    expect(await screen.findByRole("heading", { name: "gateway", level: 2 })).toBeTruthy();
  });

  it("shows where each setting comes from", async () => {
    const { user } = await openSample();
    await user.click(screen.getByRole("button", { name: /^wiki/ }));
    const row = screen.getByText("editor").closest("tr")!;
    expect(row.className).toBe("ignored");
    await user.click(within(row).getByRole("button", { name: /config:51/ }));
    expect(tab(/Files/).getAttribute("aria-selected")).toBe("true");
    const line = document.querySelector(".code li.chosen")!;
    expect(line.textContent).toContain("User editor");
    expect(document.activeElement).toBe(line);
  });

  it("marks settings from unevaluated sections as possible", async () => {
    const { user } = await openSample();
    await user.click(screen.getByRole("button", { name: /^gateway/ }));
    expect(screen.getByText(/not evaluated could change/)).toBeTruthy();
    expect(screen.getByText("possible")).toBeTruthy();
  });

  it("looks up a name and reports a bad one", async () => {
    const lookup = vi.fn(async (name: string) => {
      if (name.startsWith("-")) throw new Error("this is not a host name");
      return { ...view.hosts[0]!, name } as Host;
    });
    const { user } = await openSample({ lookup });
    const input = screen.getByRole("textbox", { name: "Settings for any name" });
    await user.type(input, "pc7.lab{Enter}");
    expect(await screen.findByRole("heading", { name: "pc7.lab" })).toBeTruthy();
    await user.clear(input);
    await user.type(input, "-x{Enter}");
    expect((await screen.findByRole("alert")).textContent).toBe("This is not a host name");
  });

  it("opens a jump host that no section names", async () => {
    const graph = { ...view.graph, nodes: view.graph.nodes.map((n) => (n.name === "relay" ? { ...n, name: "far", kind: "external" } : n)), edges: [{ ...view.graph.edges[0]!, from: "far", to: "shop", loop: false }] };
    const { user, api } = await openSample({ openSample: async () => ({ ...view, graph }) as View });
    await user.click(tab(/Jump graph/));
    await user.click(screen.getByRole("button", { name: /^far, not in the configuration/ }));
    expect(await screen.findByRole("heading", { name: "far" })).toBeTruthy();
    expect(api.lookup).toHaveBeenCalledWith("far");
  });

  it("filters hosts and findings", async () => {
    const { user } = await openSample();
    await user.type(screen.getByRole("searchbox", { name: "Filter" }), "198.51");
    expect(within(screen.getByRole("region", { name: "Host list" })).getAllByRole("listitem")).toHaveLength(2);
    await user.click(tab(/Findings/));
    expect(screen.getAllByText("Notice")).toHaveLength(2);
    await user.click(screen.getByRole("checkbox", { name: /Not evaluated/ }));
    expect(screen.queryByText("Notice")).toBeNull();
  });

  it("describes the loop in the graph without relying on color", async () => {
    const { user } = await openSample();
    await user.click(tab(/Jump graph/));
    expect(screen.getByRole("button", { name: /^blue, .*part of a loop/ })).toBeTruthy();
    expect(screen.getAllByText("loop")).toHaveLength(2);
  });

  it("compares two versions", async () => {
    const { user } = await openSample();
    await user.click(tab(/Compare/));
    await user.click(screen.getByRole("button", { name: /two versions of the sample/ }));
    expect(await screen.findByRole("heading", { name: /legacy removed/ })).toBeTruthy();
    expect(screen.getByText("192.0.2.10")).toBeTruthy();
    expect(screen.getByText("192.0.2.20")).toBeTruthy();
  });

  it("includes nothing in clear text until it is chosen", async () => {
    const { user, api } = await openSample();
    await user.click(tab(/Report/));
    await screen.findByText(/"names":false,"addresses":false,"paths":false/);
    await user.click(screen.getByRole("checkbox", { name: "Host names" }));
    await screen.findByText(/"names":true,"addresses":false,"paths":false/);
    await user.click(screen.getByRole("radio", { name: "JSON" }));
    await user.click(screen.getByRole("button", { name: /Save report/ }));
    expect(api.saveReport).toHaveBeenCalledWith({ names: true, addresses: false, paths: false }, "json");
    expect((await screen.findByText(/Report saved to/)).textContent).toContain("/tmp/r.md");
  });

  it("shows text from a configuration as text", async () => {
    const evil = '<img src=x onerror="document.title=1">';
    const hosts = [{ ...view.hosts[0]!, name: evil, hostName: evil }];
    await openSample({ openSample: async () => ({ ...view, hosts }) as View });
    expect(screen.getByRole("heading", { name: evil })).toBeTruthy();
    expect(document.querySelector("img")).toBeNull();
  });

  it("opens the comparison from the command line", async () => {
    render(<App api={fake({ start: async () => ({ version: "1", error: "", comparison }) })} />);
    expect(await screen.findByRole("heading", { name: /legacy/ })).toBeTruthy();
    expect(screen.getAllByRole("tab")).toHaveLength(1);
  });
});

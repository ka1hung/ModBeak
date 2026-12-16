import { Events } from "@wailsio/runtime";
import { create } from "zustand";
import * as api from "../bindings/github.com/ka1hung/modbeak/internal/app/service";
import type { State as Config, Update } from "../bindings/github.com/ka1hung/modbeak/internal/app/models";
import type { Conn, Error as LogEntry, View } from "../bindings/github.com/ka1hung/modbeak/internal/live/models";
import type { Device, Simulator, UI, Watch } from "../bindings/github.com/ka1hung/modbeak/internal/store/models";
import { arrange, cascade, keepVisible, type Layout, type Rect, type Size } from "./layout";

export { api };
export type { Conn, Device, LogEntry, Simulator, UI, View, Watch };

export type Tab = "TABLE" | "COMM" | "ERRORS";
export type Mode = "normal" | "min" | "max" | "hidden";
export interface Pane { mode: Mode; tab: Tab; z: number; rect: Rect | null }

/** A device or simulator as the sidebar and header show it. */
export interface Owner { id: string; name: string; tag: string; ep: string; sim: boolean; pollMs: number }

export type Dialog =
  | { kind: "device"; edit?: Device }
  | { kind: "simulator"; edit?: Simulator }
  | { kind: "watch"; edit?: Watch; owner?: string }
  | { kind: "value"; watch: Watch; addr: number; text: string; auto: string }
  | { kind: "about" };

export interface Toast { text: string; bad: boolean; n: number }

interface Store {
  version: string;
  instance: number;
  ready: boolean;
  devices: Device[];
  simulators: Simulator[];
  watches: Watch[];
  conns: Record<string, Conn>;
  views: Record<string, View>;
  errors: LogEntry[];
  packets: number;
  ui: UI;
  selected: string; // device or simulator id
  focus: string; // watch id
  open: Record<string, boolean>; // expanded in the sidebar
  panes: Record<string, Pane>;
  layout: Layout | null;
  area: Size;
  dialog: Dialog | null;
  toast: Toast | null;
}

const MAX_ERRORS = 500;

export const useApp = create<Store>(() => ({
  version: "", instance: 1, ready: false, devices: [], simulators: [], watches: [], conns: {}, views: {}, errors: [],
  packets: 0, ui: { theme: "dark", sidebarWidth: 260, sidebarCollapsed: false, allDevices: false }, selected: "", focus: "",
  open: {}, panes: {}, layout: null, area: { w: 0, h: 0 }, dialog: null, toast: null,
}));

const get = useApp.getState;
const set = useApp.setState;

// --- events from Go ---------------------------------------------------------

function applyConfig(c: Config) {
  const watches = c.watches ?? [], devices = c.devices ?? [], simulators = c.simulators ?? [];
  set((s) => {
    const owners = new Set([...devices, ...simulators].map((d) => d.id));
    const panes: Record<string, Pane> = {};
    let z = topZ(s.panes);
    for (const w of watches) panes[w.id] = s.panes[w.id] ?? { mode: "normal", tab: "TABLE", z: ++z, rect: null };
    return {
      devices, simulators, watches, panes,
      conns: (c.conns ?? {}) as Record<string, Conn>, views: (c.views ?? {}) as Record<string, View>,
      errors: s.errors.filter((e) => owners.has(e.deviceId)),
      selected: owners.has(s.selected) ? s.selected : "",
      focus: panes[s.focus] ? s.focus : "",
    };
  });
  place();
}

function applyUpdate(u: Update) {
  set((s) => ({
    conns: { ...s.conns, ...u.conns } as Record<string, Conn>,
    views: { ...s.views, ...u.views } as Record<string, View>,
    errors: u.errors?.length ? [...s.errors, ...u.errors].slice(-MAX_ERRORS) : s.errors,
    packets: u.packets,
  }));
}

export async function start() {
  Events.On("config", (e) => applyConfig(e.data));
  Events.On("update", (e) => applyUpdate(e.data));
  Events.On("notice", (e) => toast(e.data, true));
  const s = await api.Startup();
  set({ version: s.version, instance: s.instance, ui: s.ui, errors: s.errors ?? [], ready: true });
  applyConfig(s.state);
  if (s.notice) toast(s.notice);
}

// --- selectors --------------------------------------------------------------

export const isSim = (id: string) => get().simulators.some((s) => s.id === id);

export function owners(devices: Device[], simulators: Simulator[]): Owner[] {
  const line = (d: Device | Simulator, sim: boolean): Owner => ({
    id: d.id, name: d.name, sim, pollMs: "pollIntervalMs" in d ? d.pollIntervalMs : 0,
    tag: d.transport.toUpperCase(),
    ep: d.transport === "rtu"
      ? `${d.serialPort || "(no port)"} @ ${d.baudRate} ${d.dataBits}${d.parity[0].toUpperCase()}${d.stopBits}`
      : `${d.host}:${d.port}`,
  });
  return [...devices.map((d) => line(d, false)), ...simulators.map((d) => line(d, true))];
}

/** Watches of the workspace in sidebar order: those of the selected device, or all. */
export const inScope = (s: Store) =>
  (s.ui.allDevices ? [...s.devices, ...s.simulators].map((d) => d.id) : [s.selected])
    .flatMap((id) => s.watches.filter((w) => w.deviceId === id));

// --- panes ------------------------------------------------------------------

const topZ = (p: Record<string, Pane>) => Math.max(0, ...Object.values(p).map((x) => x.z));

export function setPane(id: string, change: Partial<Pane>) {
  set((s) => (s.panes[id] ? { panes: { ...s.panes, [id]: { ...s.panes[id], ...change } } } : {}));
  if (change.mode) place();
}

/** Gives every visible window a place: the active layout, or a cascade for new ones. */
export function place() {
  set((s) => {
    const { area, layout } = s;
    if (!area.w || !area.h) return {};
    const ids = inScope(s).map((w) => w.id).filter((id) => s.panes[id]?.mode === "normal" || s.panes[id]?.mode === "max");
    if (!ids.length) return {};
    const panes = { ...s.panes };
    if (layout) {
      arrange(layout, ids.length, area).forEach((rect, i) => { panes[ids[i]] = { ...panes[ids[i]], rect }; });
    } else {
      ids.forEach((id, i) => {
        const old = panes[id].rect;
        panes[id] = { ...panes[id], rect: old ? keepVisible(old, area) : cascade(i, { w: 620, h: 360 }, area) };
      });
    }
    return { panes };
  });
}

export function setArea(area: Size) {
  set({ area });
  place();
}

export function setLayout(layout: Layout) {
  set((s) => {
    const panes = { ...s.panes };
    for (const w of inScope(s)) if (panes[w.id].mode !== "hidden") panes[w.id] = { ...panes[w.id], mode: "normal" };
    return { layout, panes };
  });
  place();
}

export function setAll(mode: "normal" | "hidden") {
  set((s) => {
    const panes = { ...s.panes };
    for (const w of inScope(s)) panes[w.id] = { ...panes[w.id], mode };
    return { panes };
  });
  place();
}

/** Moving or resizing by hand ends the active layout. */
export const moved = (id: string, rect: Rect) =>
  set((s) => ({ layout: null, panes: { ...s.panes, [id]: { ...s.panes[id], rect: keepVisible(rect, s.area) } } }));

// --- selection --------------------------------------------------------------

export function select(id: string) {
  set((s) => {
    const mine = s.watches.filter((w) => w.deviceId === id);
    return {
      selected: id, open: { ...s.open, [id]: true },
      focus: mine.some((w) => w.id === s.focus) ? s.focus : (mine[0]?.id ?? ""),
    };
  });
  place();
}

/** Brings a window to the front and selects its device. */
export function focus(id: string, restore = false) {
  const s = get(), w = s.watches.find((x) => x.id === id), p = s.panes[id];
  if (!w || !p) return;
  if (s.focus === id && s.selected === w.deviceId && !restore) return;
  const back = restore && (p.mode === "min" || p.mode === "hidden");
  const panes = { ...s.panes, [id]: { ...p, z: topZ(s.panes) + 1, mode: back ? ("normal" as const) : p.mode } };
  // A maximised window would cover the one that was asked for.
  if (restore) for (const k in panes) if (k !== id && panes[k].mode === "max") panes[k] = { ...panes[k], mode: "normal" };
  set({ focus: id, selected: w.deviceId, open: { ...s.open, [w.deviceId]: true }, panes });
  if (back || s.selected !== w.deviceId) place();
}

// --- actions ----------------------------------------------------------------

let toastN = 0;
export const toast = (text: string, bad = false) => set({ toast: { text, bad, n: ++toastN } });

/** The plain message of an error thrown by a Go method. */
export function message(e: unknown): string {
  const m = e instanceof Error ? e.message : String(e);
  try {
    return (JSON.parse(m) as { message?: string }).message ?? m;
  } catch {
    return m;
  }
}

export const run = (what: string, p: Promise<unknown>) => p.catch((e) => toast(`${what}: ${message(e)}`, true));

export const openDialog = (dialog: Dialog | null) => set({ dialog });

export function saveUI(change: Partial<UI>) {
  const ui = { ...get().ui, ...change };
  set({ ui });
  if ("allDevices" in change) place();
  void api.SaveUI(ui);
}

export const toggleConn = (id: string, on: boolean) => void run(on ? "Connect failed" : "Disconnect failed", on ? api.Connect(id) : api.Disconnect(id));

export function resetCounters() {
  void api.ResetCounters(inScope(get()).map((w) => w.id));
}

export async function clearErrors(device: string) {
  await api.ClearErrors(device);
  set((s) => ({ errors: s.errors.filter((e) => e.deviceId !== device) }));
}

export function saveWatch(w: Watch) {
  return run("Could not save", api.SaveWatch(w));
}

export async function transfer(kind: "Import" | "Export") {
  try {
    const m = await (kind === "Import" ? api.Import() : api.Export());
    if (m) toast(m);
  } catch (e) {
    toast(`${kind} failed: ${message(e)}`, true);
  }
}

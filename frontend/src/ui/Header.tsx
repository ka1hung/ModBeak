import type { Layout } from "../layout";
import { inScope, owners, resetCounters, saveUI, setAll, setLayout, toggleConn, useApp } from "../state";
import { addWatch } from "./TopBar";

export function Header() {
  const { devices, simulators, selected, conns, ui } = useApp();
  const d = owners(devices, simulators).find((x) => x.id === selected);
  const c = conns[selected] ?? { state: "offline", error: "", clients: 0 };
  const on = c.state === "online", failed = c.state === "error";
  const label = on ? (d?.sim ? "RUNNING" : "ONLINE") : failed ? "ERROR" : c.state === "connecting" ? "CONNECTING" : d?.sim ? "STOPPED" : "OFFLINE";
  return (
    <div className="flex h-[50px] flex-none items-center gap-3 pr-3.5 pl-2">
      <button type="button" aria-label="Toggle sidebar" aria-pressed={!ui.sidebarCollapsed} title={`${ui.sidebarCollapsed ? "Show" : "Hide"} sidebar (Ctrl+B)`}
        onClick={() => saveUI({ sidebarCollapsed: !ui.sidebarCollapsed })}
        className="quiet flex h-[30px] w-[30px] flex-none items-center justify-center text-muted">
        <svg width="16" height="14" viewBox="0 0 16 14" aria-hidden="true"><path d="M1 1H15V13H1ZM5.5 1V13" fill="none" stroke="currentColor" strokeWidth="1.3" /></svg>
      </button>
      {d ? (
        <>
          <h2 className="max-w-[40%] truncate text-lg font-semibold">{d.name}</h2>
          <span className={`text-xs font-semibold ${on ? "text-ok" : failed ? "text-bad" : "text-muted"}`}>{label}</span>
          <span className="truncate font-mono text-xs text-muted">{d.tag} {d.ep}</span>
          {d.sim && on && <span className="flex-none text-xs text-muted">{c.clients} client{c.clients === 1 ? "" : "s"}</span>}
          <span className="min-w-0 flex-1 truncate text-xs text-bad" title={c.error}>{c.error}</span>
          {(on || (failed && !d.sim)) && (
            <button type="button" className="h-[30px] flex-none rounded-[5px] border border-line px-3.5 font-semibold hover:bg-text/8"
              title={failed ? "Stop reconnecting" : undefined} onClick={() => toggleConn(d.id, false)}>{d.sim ? "Stop" : "Disconnect"}</button>
          )}
          {!on && (
            <button type="button" disabled={c.state === "connecting"} onClick={() => toggleConn(d.id, true)}
              className="h-[30px] flex-none rounded-[5px] bg-accent px-3.5 font-semibold text-onaccent hover:opacity-85">
              {c.state === "connecting" ? "Connecting…" : d.sim ? "Start" : "Connect"}
            </button>
          )}
        </>
      ) : <span className="text-muted">{ui.allDevices ? "All devices" : ""}</span>}
    </div>
  );
}

export function Toolbar() {
  const all = useApp((s) => s.ui.allDevices);
  const layout = useApp((s) => s.layout);
  const count = useApp((s) => inScope(s).length);
  const b = (name: string, run: () => void, on?: boolean, gap?: boolean) => (
    <button type="button" key={name} aria-pressed={on} onClick={run}
      className={`h-[26px] flex-none rounded px-[9px] text-xs font-medium ${gap ? "ml-3.5" : ""} ${on ? "bg-accentbg" : "hover:bg-text/8"}`}>{name}</button>
  );
  return (
    <div className="flex h-9 flex-none items-center gap-0.5 overflow-x-auto overflow-y-hidden border-y border-line bg-panel pr-2.5 pl-3.5 text-xs">
      <span className="mr-2.5 flex-none text-muted">Watches <b className="font-semibold text-text">{count}</b></span>
      {b("This device", () => saveUI({ allDevices: false }), !all)}
      {b("All devices", () => saveUI({ allDevices: true }), all)}
      {(["Cascade", "Rows", "Cols", "Grid"] as Layout[]).map((l, i) => b(l, () => setLayout(l), layout === l, i === 0))}
      {b("Show all", () => setAll("normal"), undefined, true)}
      {b("Close all", () => setAll("hidden"))}
      {b("Reset counters", resetCounters)}
      <span className="flex-1" />
      <button type="button" className="h-[26px] flex-none rounded border border-line px-[11px] font-semibold hover:bg-text/8" onClick={() => addWatch()}>+ New watch</button>
    </div>
  );
}

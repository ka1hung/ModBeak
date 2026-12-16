import type { Layout } from "../layout";
import { inScope, owners, resetCounters, saveUI, setAll, setLayout, toggleConn, useApp } from "../state";
import { CASCADE, COLS, GRID, Icon, ROWS } from "./icons";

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

const LAYOUTS: [Layout, string][] = [["Cascade", CASCADE], ["Rows", ROWS], ["Cols", COLS], ["Grid", GRID]];
const GROUP = "flex flex-none gap-0.5 rounded-[5px] bg-raised p-0.5";
const segment = (on: boolean) =>
  `flex h-[22px] flex-none items-center justify-center rounded-[3px] font-medium ${on ? "bg-panel ring-1 ring-line" : "text-muted hover:bg-text/8 hover:text-text"}`;

export function Toolbar() {
  const all = useApp((s) => s.ui.allDevices);
  const layout = useApp((s) => s.layout);
  const count = useApp((s) => inScope(s).length);
  const scope = (name: string, value: boolean) => (
    <button type="button" aria-pressed={all === value} onClick={() => saveUI({ allDevices: value })} className={`${segment(all === value)} px-2.5`}>{name}</button>
  );
  const action = (name: string, run: () => void) => (
    <button type="button" onClick={run} className="h-[26px] flex-none rounded px-2 font-medium text-muted hover:bg-text/8 hover:text-text">{name}</button>
  );
  return (
    <div className="flex h-9 flex-none items-center gap-0.5 overflow-x-auto overflow-y-hidden border-y border-line bg-panel px-2.5 text-xs">
      <div role="group" aria-label="Scope" className={GROUP}>
        {scope("This device", false)}
        {scope("All devices", true)}
      </div>
      <span className="ml-2 flex-none text-muted">{count} watch{count === 1 ? "" : "es"}</span>
      <span className="min-w-3 flex-1" />
      <div role="group" aria-label="Layout" className={GROUP}>
        {LAYOUTS.map(([name, icon]) => (
          <button type="button" key={name} title={name} aria-label={name} aria-pressed={layout === name} onClick={() => setLayout(name)}
            className={`${segment(layout === name)} w-7`}><Icon d={icon} size={13} width={1} /></button>
        ))}
      </div>
      <span className="mx-2 h-4 w-px flex-none bg-line" />
      {action("Show all", () => setAll("normal"))}
      {action("Close all", () => setAll("hidden"))}
      {action("Reset counters", resetCounters)}
    </div>
  );
}

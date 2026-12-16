import { useEffect, useRef, useState, type PointerEvent } from "react";
import { FC, formatName, range } from "../format";
import { api, focus, openDialog, owners, run, saveUI, select, toggleConn, useApp, type Conn, type Owner, type View } from "../state";
import { addWatch } from "./TopBar";

const DEFAULT = 260;

/** Status colour of a watch: read ok, failed, or not connected. */
export function watchDot(conn: Conn | undefined, view: View | undefined, sim: boolean) {
  if (conn?.state !== "online") return "bg-muted";
  if (sim) return "bg-ok";
  return view?.error ? "bg-bad" : view?.cells ? "bg-ok" : "bg-muted";
}

function ownerDot(c?: Conn) {
  switch (c?.state) {
    case "online": return "border-ok bg-ok";
    case "error": return "border-bad bg-bad";
    case "connecting": return "animate-pulse border-warn bg-warn";
  }
  return "border-muted";
}

interface MenuAt { x: number; y: number; items: [name: string, run: () => void][] }

export function Sidebar() {
  const { devices, simulators, watches, conns, views, selected, focus: focused, open, ui } = useApp();
  const [menu, setMenu] = useState<MenuAt | null>(null);
  const [live, setLive] = useState<{ w: number; shut: boolean } | null>(null); // while dragging
  const list = owners(devices, simulators);
  const shut = live ? live.shut : ui.sidebarCollapsed;
  const w = live?.w ?? ui.sidebarWidth;

  const drag = (e: PointerEvent<HTMLElement>) => {
    if (e.button) return;
    e.preventDefault();
    const x0 = e.clientX, w0 = shut ? 0 : w, el = e.currentTarget;
    let now = { w: ui.sidebarWidth, shut }, moved = false;
    el.setPointerCapture(e.pointerId);
    el.onpointermove = (m) => {
      if (Math.abs(m.clientX - x0) < 3 && !moved) return;
      moved = true;
      const v = w0 + m.clientX - x0;
      now = v < 120 ? { w: now.w, shut: true } : { w: Math.round(Math.min(480, Math.max(180, v))), shut: false };
      setLive(now);
    };
    el.onpointerup = el.onpointercancel = () => {
      el.onpointermove = el.onpointerup = el.onpointercancel = null;
      setLive(null);
      if (moved) saveUI({ sidebarWidth: now.w, sidebarCollapsed: now.shut });
    };
  };

  const showMenu = (x: number, y: number, items: MenuAt["items"]) => setMenu({ x, y, items });
  const ownerMenu = (d: Owner): MenuAt["items"] => {
    const on = conns[d.id]?.state === "online" || conns[d.id]?.state === "connecting", failed = conns[d.id]?.state === "error";
    const edit = () => {
      const s = useApp.getState();
      if (d.sim) openDialog({ kind: "simulator", edit: s.simulators.find((x) => x.id === d.id) });
      else openDialog({ kind: "device", edit: s.devices.find((x) => x.id === d.id) });
    };
    return [
      ...(!on ? [[d.sim ? "Start" : "Connect", () => toggleConn(d.id, true)] as [string, () => void]] : []),
      ...(on || (failed && !d.sim) ? [[d.sim ? "Stop" : "Disconnect", () => toggleConn(d.id, false)] as [string, () => void]] : []),
      ["Edit…", edit],
      ["Remove", () => void run("Remove failed", api.Remove(d.id))],
    ];
  };

  return (
    <nav aria-label="Devices and simulators" className={`relative flex-none bg-panel ${shut ? "" : "border-r border-line"}`} style={{ width: shut ? 0 : w }}>
      {!shut && (
        <div className="flex h-full flex-col gap-0.5 overflow-x-hidden overflow-y-auto px-1.5 py-2.5">
          {!list.length && <p className="px-2 py-1 text-muted">No devices.<br />Click + Device to add one.</p>}
          {[false, true].map((sim) => {
            const group = list.filter((d) => d.sim === sim);
            return group.length > 0 && (
              <section key={String(sim)} className="mb-3.5 flex flex-col gap-0.5">
                <h2 className="px-2 pt-0.5 pb-1.5 text-xs font-semibold text-muted">{sim ? "Simulators" : "Devices"}</h2>
                {group.map((d) => {
                  const expanded = ui.allDevices || !!open[d.id];
                  const menuAt = (x: number, y: number) => showMenu(x, y, ownerMenu(d));
                  return (
                    <div key={d.id} className="flex flex-col gap-px">
                      <div className={`flex items-center rounded ${d.id === selected ? "bg-accentbg" : "hover:bg-text/5"}`}
                        onContextMenu={(e) => { e.preventDefault(); menuAt(e.clientX, e.clientY); }}>
                        <button type="button" aria-expanded={expanded} title={conns[d.id]?.error || undefined}
                          onClick={() => (d.id === selected && !ui.allDevices ? useApp.setState({ open: { ...open, [d.id]: !expanded } }) : select(d.id))}
                          className="flex min-w-0 flex-1 items-center gap-[9px] px-2 py-[7px] text-left font-medium">
                          <span className={`h-[9px] w-[9px] flex-none rounded-full border-[1.5px] ${ownerDot(conns[d.id])}`} />
                          <span className="min-w-0">
                            <span className="block truncate">{d.name}</span>
                            <span className="block truncate font-mono text-[11px] font-normal text-muted">{d.tag} {d.ep}</span>
                          </span>
                        </button>
                        <button type="button" aria-label={`More actions for ${d.name}`} aria-haspopup="menu" className="quiet h-[30px] w-[26px] flex-none text-[15px] text-muted"
                          onClick={(e) => { const r = e.currentTarget.getBoundingClientRect(); menuAt(r.right, r.bottom); }}>⋮</button>
                      </div>
                      {expanded && watches.filter((x) => x.deviceId === d.id).map((x) => {
                        const at = (px: number, py: number) => showMenu(px, py, [
                          ["Edit…", () => openDialog({ kind: "watch", edit: x })],
                          ["Remove", () => void run("Remove failed", api.RemoveWatch(x.id))],
                        ]);
                        return (
                          <div key={x.id} className={`group flex h-[27px] items-center rounded ${x.id === focused ? "bg-raised" : "hover:bg-text/5"}`}
                            onContextMenu={(e) => { e.preventDefault(); at(e.clientX, e.clientY); }}>
                            <button type="button" onClick={() => focus(x.id, true)} className="flex h-full min-w-0 flex-1 items-center gap-2 pl-[25px] font-mono text-xs">
                              <span className={`h-[7px] w-[7px] flex-none rounded-full ${watchDot(conns[d.id], views[x.id], d.sim)}`} />
                              <span className="font-semibold">{FC[x.functionCode]}</span>
                              <span className="min-w-0 flex-1 truncate text-left text-muted">{range(x)}</span>
                              <span className="flex-none text-[11px] text-muted">{formatName(x)}</span>
                            </button>
                            <button type="button" aria-label={`More actions for ${FC[x.functionCode]} ${range(x)}`} aria-haspopup="menu" className="quiet h-full w-[26px] flex-none text-[15px] text-muted"
                              onClick={(e) => { const r = e.currentTarget.getBoundingClientRect(); at(r.right, r.bottom); }}>⋮</button>
                          </div>
                        );
                      })}
                      {expanded && <button type="button" className="h-[26px] self-start rounded pr-2 pl-[25px] text-xs text-muted hover:text-text" onClick={() => addWatch(d.id)}>+ New watch</button>}
                    </div>
                  );
                })}
              </section>
            );
          })}
        </div>
      )}
      <div role="separator" aria-orientation="vertical" aria-label="Resize sidebar" title={shut ? "Drag to show the sidebar" : "Drag to resize, double-click to reset"}
        onPointerDown={drag} onDoubleClick={() => saveUI({ sidebarWidth: DEFAULT, sidebarCollapsed: false })}
        className="absolute top-0 z-30 h-full w-2 cursor-col-resize hover:bg-accent/30" style={{ right: shut ? -8 : -4 }} />
      {menu && <Menu {...menu} close={() => setMenu(null)} />}
    </nav>
  );
}

function Menu({ x, y, items, close }: MenuAt & { close: () => void }) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const before = document.activeElement as HTMLElement | null;
    ref.current?.querySelector("button")?.focus();
    const out = (e: Event) => { if (!ref.current?.contains(e.target as Node)) close(); };
    window.addEventListener("pointerdown", out, true);
    window.addEventListener("blur", close);
    return () => {
      window.removeEventListener("pointerdown", out, true);
      window.removeEventListener("blur", close);
      before?.focus?.();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  const move = (by: number) => {
    const all = [...ref.current!.querySelectorAll("button")];
    all[(all.indexOf(document.activeElement as HTMLButtonElement) + by + all.length) % all.length].focus();
  };
  return (
    <div ref={ref} role="menu" className="fixed z-40 w-36 rounded-md border border-line bg-panel p-1 shadow-xl"
      style={{ left: Math.min(x, innerWidth - 152), top: Math.min(y, innerHeight - items.length * 30 - 16) }}
      onKeyDown={(e) => {
        if (e.key === "Escape" || e.key === "Tab") { e.preventDefault(); close(); }
        if (e.key === "ArrowDown" || e.key === "ArrowUp") { e.preventDefault(); move(e.key === "ArrowDown" ? 1 : -1); }
      }}>
      {items.map(([name, act]) => (
        <button key={name} type="button" role="menuitem" className={`quiet block h-[30px] w-full px-2.5 text-left ${name === "Remove" ? "text-bad" : ""}`}
          onClick={() => { close(); act(); }}>{name}</button>
      ))}
    </div>
  );
}

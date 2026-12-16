import { useLayoutEffect, useRef } from "react";
import { FC, range } from "../format";
import { focus, inScope, owners, setArea, useApp } from "../state";
import { addWatch } from "./TopBar";
import { Pane } from "./Pane";
import { watchDot } from "./Sidebar";
import { useShallow } from "zustand/react/shallow";

export function Workspace() {
  const ref = useRef<HTMLDivElement>(null);
  const { devices, simulators, panes, ui } = useApp();
  const watches = useApp(useShallow(inScope));
  const list = owners(devices, simulators);
  const owner = (id: string) => list.find((d) => d.id === id)!;
  const min = watches.filter((w) => panes[w.id]?.mode === "min");

  useLayoutEffect(() => {
    const el = ref.current!;
    const measure = () => setArea({ w: el.clientWidth, h: el.clientHeight });
    measure();
    const o = new ResizeObserver(measure);
    o.observe(el);
    return () => o.disconnect();
  }, []);

  const shown = watches.filter((w) => panes[w.id]?.mode === "normal" || panes[w.id]?.mode === "max");
  return (
    <>
      <div ref={ref} className="relative min-h-0 flex-1 overflow-hidden">
        {!shown.length && (
          <div className="flex h-full flex-col items-center justify-center gap-2 text-muted">
            {watches.length
              ? <span>All windows are closed. Click “Show all” or pick a watch on the left.</span>
              : <><span>{ui.allDevices ? "No watches yet." : "No watches on this device yet."}</span><button type="button" className="btn" onClick={() => addWatch()}>+ New watch</button></>}
          </div>
        )}
        {shown.map((w) => <Pane key={w.id} watch={w} owner={owner(w.deviceId)} />)}
      </div>
      {min.length > 0 && (
        <div className="flex h-8 flex-none items-center gap-1.5 border-t border-line bg-panel px-2.5">
          <div className="flex min-w-0 flex-1 gap-1.5 overflow-x-auto">
            {min.map((w) => <Chip key={w.id} id={w.id} name={`${ui.allDevices ? `${owner(w.deviceId).name} · ` : ""}${FC[w.functionCode]} · ${range(w)}`} sim={owner(w.deviceId).sim} device={w.deviceId} />)}
          </div>
          <span className="flex-none text-xs text-muted">{min.length} minimised</span>
        </div>
      )}
    </>
  );
}

function Chip({ id, name, sim, device }: { id: string; name: string; sim: boolean; device: string }) {
  const dot = useApp((s) => watchDot(s.conns[device], s.views[id], sim));
  return (
    <span className="flex h-[23px] flex-none items-center rounded border border-line font-mono text-xs">
      <button type="button" title="Restore" className="quiet flex h-full items-center gap-[7px] pr-1 pl-2.5" onClick={() => focus(id, true)}>
        <span className={`h-[7px] w-[7px] rounded-full ${dot}`} />{name}
      </button>
      <button type="button" aria-label={`Close ${name}`} className="quiet h-full px-1.5 text-muted" onClick={() => useApp.setState((s) => ({ panes: { ...s.panes, [id]: { ...s.panes[id], mode: "hidden" } } }))}>×</button>
    </span>
  );
}

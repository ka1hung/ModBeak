import { memo, useEffect, useRef, useState, type PointerEvent } from "react";
import { columnWidth, FC_NAME, FORMATS, isBit, parseField, range, width } from "../format";
import { resize, type Rect } from "../layout";
import {
  api, clearErrors, focus, message, moved, openDialog, run, saveWatch, setPane, toast, useApp, type Owner, type Tab, type Watch,
} from "../state";
import { CLOSE, EDIT, Icon, MAXIMISE, MINIMISE, RESTORE } from "./icons";
import { watchDot } from "./Sidebar";

const EDGES: [edges: string, cls: string][] = [
  ["e", "top-8 right-0 bottom-3 w-1.5 cursor-ew-resize"],
  ["w", "top-8 left-0 bottom-3 w-1.5 cursor-ew-resize"],
  ["s", "right-3 bottom-0 left-3 h-1.5 cursor-ns-resize"],
  ["sw", "bottom-0 left-0 h-3 w-3 cursor-nesw-resize"],
  ["se", "right-0 bottom-0 h-4 w-4 cursor-nwse-resize"],
];

export function Pane({ watch: w, owner }: { watch: Watch; owner: Owner }) {
  const pane = useApp((s) => s.panes[w.id]);
  const active = useApp((s) => s.focus === w.id);
  const all = useApp((s) => s.ui.allDevices);
  const conn = useApp((s) => s.conns[w.deviceId]);
  const view = useApp((s) => s.views[w.id]);
  const errors = useApp((s) => s.errors.reduce((n, e) => n + Number(e.deviceId === w.deviceId), 0));
  if (!pane?.rect) return null;
  const max = pane.mode === "max", rect = pane.rect, online = conn?.state === "online";
  const toggleMax = () => setPane(w.id, { mode: max ? "normal" : "max" });

  const drag = (edges: string) => (e: PointerEvent<HTMLElement>) => {
    if (e.button || max) return;
    const el = e.currentTarget, x0 = e.clientX, y0 = e.clientY;
    let started = false;
    el.setPointerCapture(e.pointerId);
    el.onpointermove = (m) => {
      const dx = m.clientX - x0, dy = m.clientY - y0;
      if (!started && Math.abs(dx) + Math.abs(dy) < 3) return;
      started = true;
      const next: Rect = edges ? resize(rect, edges, dx, dy) : { ...rect, x: rect.x + dx, y: rect.y + dy };
      moved(w.id, next);
    };
    el.onpointerup = el.onpointercancel = () => {
      el.onpointermove = el.onpointerup = el.onpointercancel = null;
    };
  };

  const title = `${owner.name} · ${FC_NAME[w.functionCode]} · ${range(w)}${owner.sim ? "" : ` · ${owner.pollMs}ms`}`;
  const [a = 0, b = 0, c = 0] = view?.counters ?? [];
  return (
    <section aria-label={title} onPointerDownCapture={() => focus(w.id)}
      className={`absolute flex flex-col overflow-hidden rounded-[5px] border bg-panel shadow-[0_3px_10px_rgba(0,0,0,.16)] ${active ? "border-accenttext" : "border-line"}`}
      style={max ? { inset: 3, zIndex: 100000 } : { left: rect.x, top: rect.y, width: rect.w, height: rect.h, zIndex: pane.z }}>
      <div className="@container flex h-8 flex-none items-center bg-raised pr-1 pl-2.5">
        <span className={`h-2 w-2 flex-none rounded-full ${watchDot(conn, view, owner.sim)}`} />
        {owner.sim && all && <span className="ml-2 flex-none rounded-[3px] border border-muted px-[5px] text-[10px]/[15px] font-semibold">SIM</span>}
        <span onPointerDown={drag("")} onDoubleClick={toggleMax} title={title}
          className="mx-2 min-w-0 flex-1 cursor-move touch-none truncate py-1.5 font-mono text-xs font-medium">{title}</span>
        {(["TABLE", "COMM", "ERRORS"] as Tab[]).map((t) => (
          <button key={t} type="button" aria-pressed={pane.tab === t} onClick={() => setPane(w.id, { tab: t })}
            className={`flex h-6 flex-none items-center gap-[5px] rounded px-2 text-xs font-medium @max-[400px]:px-1 ${pane.tab === t ? "bg-panel" : "hover:bg-text/8"}`}>
            {t}{t === "ERRORS" && errors > 0 && <span className="rounded-lg bg-bad px-[5px] font-mono text-[11px]/[15px] font-semibold text-panel">{errors > 99 ? "99+" : errors}</span>}
          </button>
        ))}
        <PaneButton name="Edit watch" d={EDIT} run={() => openDialog({ kind: "watch", edit: w })} />
        <PaneButton name="Minimise" d={MINIMISE} run={() => setPane(w.id, { mode: "min" })} />
        <PaneButton name={max ? "Restore" : "Maximise"} d={max ? RESTORE : MAXIMISE} run={toggleMax} />
        <PaneButton name="Close pane" d={CLOSE} run={() => setPane(w.id, { mode: "hidden" })} />
      </div>
      {pane.tab === "TABLE" && <><Params watch={w} live={online} sim={owner.sim} /><Table watch={w} owner={owner} /></>}
      {pane.tab === "COMM" && <Comm watch={w} />}
      {pane.tab === "ERRORS" && <Errors device={w.deviceId} />}
      <div className="flex h-6 flex-none items-center gap-3.5 bg-raised pr-5 pl-2.5 text-[11px] whitespace-nowrap text-muted">
        {owner.sim
          ? <><Stat k="REQ" v={a} c="text-ok" /><Stat k="WRITE" v={b} c="text-text" /><Stat k="EXC" v={c} c={c ? "text-bad" : "text-muted"} /></>
          : <><Stat k="OK" v={a} c="text-ok" /><Stat k="ERR" v={b} c={b ? "text-bad" : "text-muted"} /><Stat k="AVG" v={`${c}ms`} c="text-text" /></>}
        <span className="min-w-0 flex-1 truncate text-right text-bad" title={view?.error}>{online && view?.error}</span>
      </div>
      {!max && (
        <svg width="12" height="12" viewBox="0 0 12 12" aria-hidden="true" className="pointer-events-none absolute right-1 bottom-1.5 text-muted">
          <path d="M11 3L3 11M11 7.5L7.5 11" stroke="currentColor" strokeWidth="1.2" />
        </svg>
      )}
      {!max && EDGES.map(([edges, cls]) => <div key={edges} onPointerDown={drag(edges)} className={`absolute touch-none ${cls}`} />)}
    </section>
  );
}

const PaneButton = ({ name, d, run: act }: { name: string; d: string; run: () => void }) => (
  <button type="button" aria-label={name} title={name} onClick={act}
    className={`flex h-[26px] w-[23px] flex-none items-center justify-center rounded text-muted ${name === "Close pane" ? "hover:text-bad" : "hover:text-text @max-[400px]:hidden"}`}>
    <Icon d={d} />
  </button>
);

const Stat = ({ k, v, c }: { k: string; v: number | string; c: string }) => (
  <span>{k} <span className={`font-mono text-xs font-medium ${c}`}>{v}</span></span>
);

// --- parameters -------------------------------------------------------------

function Params({ watch: w, live, sim }: { watch: Watch; live: boolean; sim: boolean }) {
  const bit = isBit(w), save = (change: Partial<Watch>) => void saveWatch({ ...w, ...change });
  const num = (label: string, key: "startAddress" | "quantity" | "unitId" | "asciiCharsPerRow", lo: number, hi: number, px: number) => (
    <label className="param">{label}<NumField value={w[key]} lo={lo} hi={hi} px={px} commit={(v) => save({ [key]: v })} /></label>
  );
  return (
    <div className="@container flex h-[42px] flex-none items-center gap-2 px-2.5 text-[11px] whitespace-nowrap text-muted">
      <div className="no-bar flex h-full min-w-0 flex-1 items-center gap-2.5 overflow-x-auto overflow-y-hidden @max-[560px]:gap-1.5">
      {num("ADDR", "startAddress", 1, 65536, 54)}
      {num("QTY", "quantity", 1, bit ? 2000 : 125, 46)}
      {num("ID", "unitId", 0, 255, 38)}
      <label className="param"><span className="@max-[560px]:hidden">FC</span>
        <select className="field" aria-label="Function code" value={w.functionCode} onChange={(e) => save({ functionCode: Number(e.target.value) })}>
          {FC_NAME.slice(1).map((n, i) => <option key={n} value={i + 1}>{n}</option>)}
        </select>
      </label>
      {bit ? <span><span className="@max-[560px]:hidden">FORMAT </span><span className="font-mono text-xs text-text">Bool</span></span> : (
        <label className="param"><span className="@max-[560px]:hidden">FORMAT</span>
          <select className="field" aria-label="Format" value={w.format} onChange={(e) => save({ format: e.target.value })}>
            {FORMATS.map(([id, n]) => <option key={id} value={id}>{n}</option>)}
          </select>
        </label>
      )}
      {!bit && w.format === "ascii" && num("CHARS/ROW", "asciiCharsPerRow", 1, 250, 42)}
      </div>
      <span className={`flex-none font-semibold ${live ? "text-ok" : "text-muted"}`}>{live ? "LIVE" : sim ? "STOPPED" : "PAUSED"}</span>
    </div>
  );
}

interface NumFieldProps { value: number; lo: number; hi: number; px: number; commit: (v: number) => void }

/** A number that is applied on Enter or when the field loses focus. */
function NumField({ value, lo, hi, px, commit }: NumFieldProps) {
  const [text, setText] = useState(String(value));
  const cancelled = useRef(false);
  useEffect(() => setText(String(value)), [value]);
  const apply = () => {
    const v = cancelled.current ? value : parseField(text, lo, hi, value);
    cancelled.current = false;
    setText(String(v));
    if (v !== value) commit(v);
  };
  return (
    <input className="field" inputMode="numeric" style={{ width: px }} value={text}
      onChange={(e) => setText(e.target.value)} onFocus={(e) => e.target.select()} onBlur={apply}
      onKeyDown={(e) => {
        if (e.key === "Enter") apply();
        if (e.key === "Escape") { cancelled.current = true; e.currentTarget.blur(); }
      }} />
  );
}

// --- TABLE --------------------------------------------------------------------

const ROW = 26; // 23 px cell + 3 px gap

function Table({ watch: w, owner }: { watch: Watch; owner: Owner }) {
  const ref = useRef<HTMLDivElement>(null);
  const [rows, setRows] = useState(1);
  const [pending, setPending] = useState<Record<number, string>>({}); // coils waiting for the device
  const conn = useApp((s) => s.conns[w.deviceId]);
  const view = useApp((s) => s.views[w.id]);
  const online = conn?.state === "online", bit = isBit(w), step = width(w);
  const editable = owner.sim || w.functionCode === 1 || w.functionCode === 3;

  useEffect(() => {
    const el = ref.current!;
    const measure = () => setRows(Math.max(1, Math.floor((el.clientHeight + 3) / ROW)));
    measure();
    const o = new ResizeObserver(measure);
    o.observe(el);
    return () => o.disconnect();
  }, []);

  const toggle = async (addr: number, text: string) => {
    if (pending[addr]) return;
    const next = text === "TRUE" ? "FALSE" : "TRUE";
    const drop = () => setPending(({ [addr]: _, ...rest }) => rest);
    setPending((p) => ({ ...p, [addr]: next }));
    try {
      await api.Write(w.id, addr, next, "");
      setTimeout(drop, 150); // the update with the new value is on its way
    } catch (e) {
      drop();
      toast(`Toggle failed: ${message(e)}`, true);
    }
  };
  // Cells are memoised, so they get one stable handler that sees the latest state.
  const act = useRef<CellProps["act"]>(() => {});
  act.current = (addr, text, twice) => {
    if (!editable) return;
    if (bit) {
      if (!twice) void toggle(addr, text);
    } else if (twice) {
      openDialog({ kind: "value", watch: w, addr, text, auto: view?.auto?.[`${addr}`] ?? "" });
    }
  };
  const [handler] = useState<CellProps["act"]>(() => (addr: number, text: string, twice: boolean) => act.current(addr, text, twice));

  let hint: [title: string, text: string] | null = null;
  const state = conn?.state;
  if (!online) {
    if (owner.sim) hint = [state === "error" ? "Could not start" : "Stopped", conn?.error || "Press Start to serve this range"];
    else if (state === "connecting") hint = ["Connecting…", ""];
    else hint = [state === "error" ? "Connection error" : "Disconnected", conn?.error || "Connect this device first"];
  } else if (view?.error) {
    hint = ["", `Read error: ${view.error}`];
  } else if (!view?.cells) {
    hint = ["", "Waiting for first poll…"];
  }

  return (
    <div ref={ref} className="min-h-0 flex-1 overflow-x-auto overflow-y-hidden px-2.5">
      {hint ? (
        <div className={`flex h-full flex-col items-center justify-center gap-1 text-center ${online && view?.error ? "text-bad" : "text-muted"}`}>
          {hint[0] && <b className="font-semibold text-text">{hint[0]}</b>}
          <span className="selectable">{hint[1]}</span>
        </div>
      ) : (
        <div className="grid justify-start gap-x-[5px] gap-y-[3px]"
          style={{ gridAutoFlow: "column", gridTemplateRows: `repeat(${rows},23px)`, gridAutoColumns: columnWidth(w) }}>
          {view!.cells!.map((v, i) => {
            const addr = w.startAddress + i * step;
            return (
              <Cell key={addr} addr={addr} text={pending[addr] ?? v} bit={bit} dim={addr in pending} editable={editable}
                auto={view!.auto?.[`${addr}`]} act={handler} />
            );
          })}
        </div>
      )}
    </div>
  );
}

interface CellProps {
  addr: number;
  text: string;
  bit: boolean;
  dim: boolean;
  editable: boolean;
  auto?: string;
  act: (addr: number, text: string, twice: boolean) => void;
}

const Cell = memo(function Cell({ addr, text, bit, dim, editable, auto, act }: CellProps) {
  const on = text === "TRUE";
  const tip = !editable ? "Read-only" : bit ? "Click to toggle" : `Double-click to edit${auto ? ` · ${auto === "inc" ? "+1 / s" : "Random"}` : ""}`;
  return (
    <button type="button" title={tip} onClick={() => act(addr, text, false)} onDoubleClick={() => act(addr, text, true)}
      onKeyDown={(e) => { if (e.key === "Enter" && !bit) { e.preventDefault(); act(addr, text, true); } }}
      className="flex items-center justify-between rounded-[3px] bg-cell pr-[5px] pl-[7px] font-mono text-[13px] whitespace-pre">
      <span className="text-xs text-muted">{addr}{auto && <span className="text-accenttext">{auto === "inc" ? " ↑" : " ~"}</span>}</span>
      {bit
        ? <span className={`min-w-[54px] rounded-[3px] text-center text-[11px]/[18px] font-medium ${on ? "bg-accent text-onaccent" : "bg-raised text-muted"} ${dim ? "opacity-50" : ""}`}>{text}</span>
        : <span className="font-medium">{text}</span>}
    </button>
  );
});

// --- COMM ---------------------------------------------------------------------

type Row = NonNullable<Awaited<ReturnType<typeof api.Comm>>["rows"]>[number];

/** Scrolls to the end when content is added, unless the user scrolled up. */
function useStick(dep: unknown) {
  const ref = useRef<HTMLDivElement>(null), stick = useRef(true);
  useEffect(() => {
    if (stick.current && ref.current) ref.current.scrollTop = ref.current.scrollHeight;
  }, [dep]);
  const onScroll = () => {
    const e = ref.current!;
    stick.current = e.scrollHeight - e.scrollTop - e.clientHeight < 30;
  };
  return { ref, onScroll };
}

function Comm({ watch: w }: { watch: Watch }) {
  const packets = useApp((s) => s.packets);
  const [rows, setRows] = useState<Row[]>([]);
  const last = useRef(0), busy = useRef(false), again = useRef(false);
  const key = `${w.unitId}/${w.functionCode}/${w.startAddress}/${w.quantity}`;
  const current = useRef(key);

  useEffect(() => {
    if (current.current !== key) { // other range, other packets
      current.current = key;
      last.current = 0;
      setRows([]);
    }
    const load = async () => {
      if (busy.current) { again.current = true; return; }
      busy.current = true;
      const asked = current.current;
      try {
        const f = await api.Comm(w.id, last.current);
        if (asked === current.current) {
          const add = f.rows ?? [];
          if (add.length) last.current = add[add.length - 1].seq;
          setRows((old) => (add.length || (old.length && old[0].seq < f.first) ? [...old.filter((r) => r.seq >= f.first), ...add] : old));
        }
      } finally {
        busy.current = false;
        if (again.current) { again.current = false; void load(); }
      }
    };
    void load();
  }, [packets, key, w.id]);

  const stick = useStick(rows);
  return (
    <div {...stick} className="selectable min-h-0 flex-1 overflow-auto px-2.5 py-[5px] font-mono text-xs/[23px]">
      {!rows.length && <p className="flex h-full items-center justify-center font-sans text-muted">No packets yet for this watch.</p>}
      {rows.map((r) => <Frame key={r.seq} row={r} />)}
    </div>
  );
}

const Frame = memo(function Frame({ row: r }: { row: Row }) {
  return (
    <div className="flex gap-2.5 whitespace-nowrap">
      <span className="text-muted">{r.time}</span>
      <span className={`font-semibold ${r.tx ? "text-tx" : "text-ok"}`}>{r.tx ? "TX" : "RX"}</span>
      <span className={`min-w-[94px] ${r.exception ? "text-bad" : "text-muted"}`}>{r.summary}</span>
      <span className={r.exception ? "text-bad" : ""}>{r.hex}</span>
    </div>
  );
});

// --- ERRORS -------------------------------------------------------------------

function Errors({ device }: { device: string }) {
  const all = useApp((s) => s.errors), mine = all.filter((e) => e.deviceId === device);
  const stick = useStick(all);
  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="flex h-[30px] flex-none items-center px-2.5 text-xs text-muted">
        <span className="flex-1">{mine.length} error{mine.length === 1 ? "" : "s"}</span>
        {mine.length > 0 && <button type="button" className="quiet h-6 px-2 font-medium" onClick={() => void run("Clear failed", clearErrors(device))}>Clear</button>}
      </div>
      <div {...stick} className="selectable min-h-0 flex-1 overflow-auto px-2.5 pb-[5px] font-mono text-xs/[23px]">
        {!mine.length && <p className="flex h-full items-center justify-center font-sans text-muted">No errors logged for this device.</p>}
        {mine.map((e, i) => (
          <div key={i} className="flex gap-2.5">
            <span className="flex-none text-muted">{e.time}</span>
            <span className={`flex-none font-semibold ${e.source === "CONN" ? "text-warn" : "text-bad"}`}>{e.source}</span>
            {e.watch && <span className="flex-none text-muted">{e.watch}</span>}
            <span className="min-w-0 break-words">{e.message}</span>
          </div>
        ))}
      </div>
    </div>
  );
}

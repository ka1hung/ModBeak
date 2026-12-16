import { Browser, Clipboard } from "@wailsio/runtime";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { FORMATS, isBit, toBinary } from "../format";
import { api, focus, isSim, message, openDialog, select, toast, useApp, type Device, type Dialog, type Simulator, type Watch } from "../state";
import { Bird } from "./icons";

type Of<K extends Dialog["kind"]> = Extract<Dialog, { kind: K }>;

const close = () => openDialog(null);

export function Dialogs() {
  const d = useApp((s) => s.dialog);
  switch (d?.kind) {
    case "device": return <LineDialog key="device" sim={false} edit={d.edit} />;
    case "simulator": return <LineDialog key="simulator" sim edit={d.edit} />;
    case "watch": return <WatchDialog d={d} />;
    case "value": return d.watch.format === "bin" ? <BitsDialog d={d} /> : <ValueDialog d={d} />;
    case "about": return <About />;
  }
  return null;
}

interface ModalProps { title: string; sub?: string; w: number; children: ReactNode; submit: () => void; buttons: ReactNode }

function Modal({ title, sub, w, children, submit, buttons }: ModalProps) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => { if (!ref.current!.open) ref.current!.showModal(); }, []);
  return (
    <dialog ref={ref} aria-label={title} onClose={close} style={{ width: w, maxWidth: "calc(100vw - 24px)" }}
      className="dlg m-auto rounded-lg bg-panel p-5 text-text shadow-[0_12px_40px_rgba(0,0,0,.35)]">
      <form className="flex flex-col gap-3.5" onSubmit={(e) => { e.preventDefault(); submit(); }}>
        <div>
          <h2 className="mb-0.5 text-base font-semibold">{title}</h2>
          {sub && <span className="text-xs text-muted">{sub}</span>}
        </div>
        {children}
        <div className="flex items-center gap-1.5">{buttons}</div>
      </form>
    </dialog>
  );
}

const Cancel = () => <button type="button" className="btn" onClick={close}>Cancel</button>;

const Label = ({ text, children, className = "" }: { text: string; children: ReactNode; className?: string }) => (
  <label className={`flex min-w-0 flex-col gap-1 text-xs text-muted ${className}`}>{text}{children}</label>
);

const Problem = ({ text }: { text: string }) => <span role="alert" className="min-h-4 text-xs text-bad">{text}</span>;

interface ChoiceProps<T> { name: string; value: T; options: [T, string][]; pick: (v: T) => void }

function Choice<T extends string | number>({ name, value, options, pick }: ChoiceProps<T>) {
  return (
    <div role="radiogroup" aria-label={name} className="flex gap-1">
      {options.map(([v, text]) => (
        <button key={v} type="button" role="radio" aria-checked={v === value} onClick={() => pick(v)}
          className={`h-8 flex-1 rounded-[5px] px-3 text-xs font-medium ${v === value ? "bg-accent text-onaccent" : "bg-raised text-text hover:bg-text/12"}`}>{text}</button>
      ))}
    </div>
  );
}

type Limits<K extends string> = Record<K, [lo: number, hi: number, name: string]>;

/** Number fields keep their text while typing and are checked when saving. */
function useNumbers<K extends string>(initial: Record<K, number>, limits: Limits<K>) {
  const keys = Object.keys(limits) as K[];
  const [text, setText] = useState(() => Object.fromEntries(keys.map((k) => [k, String(initial[k])])) as Record<K, string>);
  const read = (used: K[] = keys) => {
    const out = { ...initial };
    for (const k of used) {
      const [lo, hi, name] = limits[k], v = /^\d+$/.test(text[k].trim()) ? Number(text[k]) : NaN;
      if (!(v >= lo && v <= hi)) throw new Error(`${name}: enter a number from ${lo} to ${hi}`);
      out[k] = v;
    }
    return out;
  };
  const input = (k: K) => (
    <input className="field" inputMode="numeric" value={text[k]} onFocus={(e) => e.target.select()} onChange={(e) => setText({ ...text, [k]: e.target.value })} />
  );
  return { read, input };
}

// --- devices and simulators ---------------------------------------------------

const BAUDS = [1200, 2400, 4800, 9600, 14400, 19200, 38400, 57600, 115200, 230400];
const DEVICE: Device = {
  id: "", name: "", transport: "tcp", host: "192.168.1.10", port: 502, serialPort: "", baudRate: 9600, dataBits: 8, stopBits: 1, parity: "none",
  timeoutMs: 2000, retries: 2, pollIntervalMs: 1000, serializeRequests: true, autoReconnect: true, minRequestGapMs: 100,
};

function LineDialog({ sim, edit }: { sim: boolean; edit?: Device | Simulator }) {
  const [d, setD] = useState<Device>({ ...DEVICE, ...(sim && { host: "127.0.0.1", port: 1502 }), ...edit });
  const [ports, setPorts] = useState<{ name: string; description: string }[] | null>(null);
  const [error, setError] = useState("");
  const [test, setTest] = useState<{ text: string; ok: boolean } | null>(null);
  const [busy, setBusy] = useState(false);
  const nums = useNumbers(
    { port: d.port, timeoutMs: d.timeoutMs, pollIntervalMs: d.pollIntervalMs, minRequestGapMs: d.minRequestGapMs },
    { port: [1, 65535, "Port"], timeoutMs: [1, 600000, "Timeout"], pollIntervalMs: [0, 600000, "Poll interval"], minRequestGapMs: [0, 60000, "Min request gap"] });
  const up = (c: Partial<Device>) => { setD({ ...d, ...c }); setTest(null); setError(""); };
  const rtu = d.transport === "rtu";

  const listPorts = () => void api.Ports().then((p) => setPorts(p ?? []), (e) => { setPorts([]); setError(message(e)); });
  useEffect(() => { if (rtu && !ports) listPorts(); }, [rtu]);

  const collect = (): Device => {
    const n = nums.read([...(rtu ? [] : ["port" as const]), ...(sim ? [] : ["timeoutMs", "pollIntervalMs", "minRequestGapMs"] as const)]);
    return { ...d, ...n, name: d.name.trim(), host: d.host.trim() };
  };
  const save = async () => {
    try {
      const { timeoutMs, retries, pollIntervalMs, serializeRequests, autoReconnect, minRequestGapMs, ...line } = collect();
      const id = await (sim
        ? api.SaveSimulator({ ...line, data: [] })
        : api.SaveDevice({ ...line, timeoutMs, retries, pollIntervalMs, serializeRequests, autoReconnect, minRequestGapMs }));
      close();
      if (!edit) select(id);
    } catch (e) {
      setError(message(e));
    }
  };
  const tryOut = async () => {
    setBusy(true);
    setTest(null);
    try {
      setTest({ text: await api.TestDevice(collect()), ok: true });
    } catch (e) {
      setTest({ text: `FAIL · ${message(e)}`, ok: false });
    }
    setBusy(false);
  };
  const missing = d.serialPort && !ports?.some((p) => p.name === d.serialPort);

  return (
    <Modal w={460} title={`${edit ? "Edit" : "New"} ${sim ? "Simulator" : "Device"}`} submit={() => void save()}
      buttons={<>
        {!sim && <button type="button" className="btn" disabled={busy} onClick={() => void tryOut()}>{busy ? "Testing…" : "Test"}</button>}
        <span role="status" className={`min-w-0 flex-1 text-xs break-words ${test?.ok ? "text-ok" : "text-bad"}`}>{test?.text}</span>
        <Cancel />
        <button type="submit" className="btn primary">Save</button>
      </>}>
      <Label text="Name">
        <input autoFocus className="field" value={d.name} placeholder={rtu ? "Same as the port" : "Same as the host"} onChange={(e) => up({ name: e.target.value })} />
      </Label>
      <Choice name="Transport" value={d.transport} options={[["tcp", "TCP"], ["rtu", "RTU"]]} pick={(transport) => up({ transport })} />
      {rtu ? (
        <>
          <div className="flex items-end gap-1.5">
            <Label text="Serial port" className="flex-1">
              <select className="field" value={d.serialPort} onChange={(e) => up({ serialPort: e.target.value })}>
                <option value="" disabled>{ports && !ports.length ? "No ports detected" : "Select port"}</option>
                {missing && <option value={d.serialPort}>{d.serialPort}{ports && " (not connected)"}</option>}
                {ports?.map((p) => <option key={p.name} value={p.name}>{p.name}{p.description && ` — ${p.description}`}</option>)}
              </select>
            </Label>
            <button type="button" className="btn" title="Refresh ports" onClick={listPorts}>Refresh</button>
          </div>
          <div className="grid grid-cols-4 gap-2.5">
            <Label text="Baud">
              <select className="field" value={d.baudRate} onChange={(e) => up({ baudRate: Number(e.target.value) })}>
                {(BAUDS.includes(d.baudRate) ? BAUDS : [...BAUDS, d.baudRate]).map((b) => <option key={b}>{b}</option>)}
              </select>
            </Label>
            <Label text="Data bits">
              <select className="field" value={d.dataBits} onChange={(e) => up({ dataBits: Number(e.target.value) })}><option>7</option><option>8</option></select>
            </Label>
            <Label text="Parity">
              <select className="field" value={d.parity} onChange={(e) => up({ parity: e.target.value })}>
                <option value="none">None</option><option value="even">Even</option><option value="odd">Odd</option>
              </select>
            </Label>
            <Label text="Stop bits">
              <select className="field" value={d.stopBits} onChange={(e) => up({ stopBits: Number(e.target.value) })}><option>1</option><option>2</option></select>
            </Label>
          </div>
        </>
      ) : (
        <div>
          <div className="grid grid-cols-[1fr_110px] gap-2.5">
            <Label text={sim ? "Listen address" : "Host / IP"}><input className="field" value={d.host} onChange={(e) => up({ host: e.target.value })} /></Label>
            <Label text="Port">{nums.input("port")}</Label>
          </div>
          {sim && <p className="mt-1.5 text-xs text-muted">127.0.0.1 serves this computer only. Use 0.0.0.0 to let other devices connect.</p>}
        </div>
      )}
      {!sim && (
        <>
          <div className="grid grid-cols-3 gap-2.5">
            <Label text="Timeout (ms)">{nums.input("timeoutMs")}</Label>
            <Label text="Poll interval (ms)">{nums.input("pollIntervalMs")}</Label>
            <Label text="Min request gap (ms)">{nums.input("minRequestGapMs")}</Label>
          </div>
          <p className="-mt-2 text-xs text-muted">Poll interval is the time for one round over all watches of this device.</p>
          <div className="flex flex-col gap-1.5">
            <Check text="Serialize requests" hint={rtu ? "RTU always sends one request at a time." : "One request at a time. Turn off only if the device can take several."}
              on={rtu || d.serializeRequests} disabled={rtu} set={(v) => up({ serializeRequests: v })} />
            <Check text="Auto-reconnect" on={d.autoReconnect} set={(v) => up({ autoReconnect: v })} />
          </div>
        </>
      )}
      <Problem text={error} />
    </Modal>
  );
}

const Check = ({ text, hint, on, disabled, set }: { text: string; hint?: string; on: boolean; disabled?: boolean; set: (v: boolean) => void }) => (
  <label className="flex items-start gap-2">
    <input type="checkbox" className="mt-0.5 h-4 w-4 accent-accent" checked={on} disabled={disabled} onChange={(e) => set(e.target.checked)} />
    <span>{text}{hint && <span className="block text-xs text-muted">{hint}</span>}</span>
  </label>
);

// --- watches --------------------------------------------------------------------

function WatchDialog({ d }: { d: Of<"watch"> }) {
  const { devices, simulators } = useApp();
  const list = [...devices, ...simulators];
  const [w, setW] = useState<Watch>(d.edit ?? {
    id: "", deviceId: d.owner ?? list[0]?.id ?? "", unitId: 1, functionCode: 3, startAddress: 1, quantity: 10, format: "u16", asciiCharsPerRow: 8, manualOnly: false,
  });
  const [error, setError] = useState("");
  const bit = isBit(w);
  const nums = useNumbers(
    { unitId: w.unitId, startAddress: w.startAddress, quantity: w.quantity, asciiCharsPerRow: w.asciiCharsPerRow },
    { unitId: [0, 255, "Unit ID"], startAddress: [1, 65536, "Start address"], quantity: [1, bit ? 2000 : 125, "Quantity"], asciiCharsPerRow: [1, 250, "ASCII chars per row"] });
  const save = async () => {
    try {
      const n = nums.read();
      if (n.startAddress + n.quantity > 65537) throw new Error("The range ends after address 65536");
      const id = await api.SaveWatch({ ...w, ...n });
      close();
      if (!d.edit) focus(id, true);
    } catch (e) {
      setError(message(e));
    }
  };
  return (
    <Modal w={440} title={d.edit ? "Edit Watch" : "New Watch"} submit={() => void save()}
      buttons={<><span className="flex-1" /><Cancel /><button type="submit" className="btn primary">{d.edit ? "Update" : "Add"}</button></>}>
      <Label text="Device">
        <select className="field" value={w.deviceId} onChange={(e) => setW({ ...w, deviceId: e.target.value })}>
          {list.map((x) => <option key={x.id} value={x.id}>{x.name}{isSim(x.id) ? " (simulator)" : ""}</option>)}
        </select>
      </Label>
      <Label text="Function code">
        <select className="field" value={w.functionCode} onChange={(e) => setW({ ...w, functionCode: Number(e.target.value) })}>
          <option value="3">FC 03 — Holding Registers</option>
          <option value="4">FC 04 — Input Registers</option>
          <option value="1">FC 01 — Coils</option>
          <option value="2">FC 02 — Discrete Inputs</option>
        </select>
      </Label>
      <div className="grid grid-cols-3 gap-2.5">
        <Label text="Unit ID">{nums.input("unitId")}</Label>
        <Label text="Start address (from 1)">{nums.input("startAddress")}</Label>
        <Label text="Quantity">{nums.input("quantity")}</Label>
      </div>
      {bit ? <p className="text-xs text-muted">Shown as TRUE and FALSE.</p> : (
        <div className="grid grid-cols-2 gap-2.5">
          <Label text="Format">
            <select className="field" value={w.format === "bool_" ? "u16" : w.format} onChange={(e) => setW({ ...w, format: e.target.value })}>
              {FORMATS.map(([id, n]) => <option key={id} value={id}>{n}</option>)}
            </select>
          </Label>
          {w.format === "ascii" && <Label text="ASCII chars per row">{nums.input("asciiCharsPerRow")}</Label>}
        </div>
      )}
      <Problem text={error} />
    </Modal>
  );
}

// --- values ---------------------------------------------------------------------

async function write(d: Of<"value">, text: string, auto: string) {
  close();
  try {
    await api.Write(d.watch.id, d.addr, text, auto);
  } catch (e) {
    toast(`Write failed: ${message(e)}`, true);
  }
}

const heading = (d: Of<"value">, sim: boolean) => `${sim ? "Set" : "Write to"} register ${d.addr}`;

function ValueDialog({ d }: { d: Of<"value"> }) {
  const sim = isSim(d.watch.deviceId), { format, asciiCharsPerRow: chars } = d.watch;
  const [text, setText] = useState(format === "ascii" ? d.text.replace(/\.+$/, "") : d.text); // padding is shown as dots
  const [auto, setAuto] = useState(d.auto);
  const [error, setError] = useState("");
  const latest = useRef(text);
  const [, name, hint] = FORMATS.find((f) => f[0] === format)!;
  const type = async (t: string) => {
    latest.current = t;
    setText(t);
    const e = await api.Check(format, chars, t);
    if (latest.current === t) setError(e);
  };
  const submit = async () => {
    const e = await api.Check(format, chars, text);
    if (e) setError(e);
    else void write(d, text, auto);
  };
  return (
    <Modal w={380} title={heading(d, sim)} sub={`${name} · ${hint || `up to ${chars} ASCII characters`}`} submit={() => void submit()}
      buttons={<><span className="flex-1" /><Cancel /><button type="submit" className="btn primary" disabled={!!error}>{sim ? "Set" : "Write"}</button></>}>
      <Label text="Value">
        <input autoFocus className="field" style={{ height: 36, fontSize: 15 }} value={text} aria-invalid={!!error}
          onFocus={(e) => e.target.select()} onChange={(e) => void type(e.target.value)} />
        <Problem text={error} />
      </Label>
      {sim && ["u16", "i16", "hex"].includes(format) && (
        <div className="flex items-center gap-2 text-xs text-muted">
          Auto<Choice name="Auto" value={auto} options={[["", "Fixed"], ["inc", "+1 / s"], ["rnd", "Random"]]} pick={setAuto} />
        </div>
      )}
    </Modal>
  );
}

function BitsDialog({ d }: { d: Of<"value"> }) {
  const sim = isSim(d.watch.deviceId), old = parseInt(d.text.replace(/ /g, ""), 2);
  const [v, setV] = useState(old);
  return (
    <Modal w={460} title={heading(d, sim)} sub={`${d.watch.functionCode === 4 ? "Input" : "Holding"} register · 16 bits (bit 15 … bit 0)`}
      submit={() => { if (v === old && !d.auto) close(); else void write(d, toBinary(v), ""); }}
      buttons={<>
        <button type="button" className="btn" onClick={() => setV(0)}>Clear all</button>
        <button type="button" className="btn" onClick={() => setV(0xffff)}>Set all</button>
        <button type="button" className="btn" onClick={() => setV(~v & 0xffff)}>Invert</button>
        <span className="flex-1" />
        <Cancel />
        <button type="submit" autoFocus className="btn primary">{sim ? "Set" : "Write"}</button>
      </>}>
      <div className="grid grid-cols-8 gap-[5px]">
        {Array.from({ length: 16 }, (_, i) => 15 - i).map((b) => {
          const on = (v >> b) & 1;
          return (
            <button key={b} type="button" aria-label={`Bit ${b}`} aria-pressed={!!on} onClick={() => setV(v ^ (1 << b))}
              className={`flex h-[46px] flex-col items-center justify-center rounded-[5px] font-mono text-[15px]/[18px] font-semibold ${on ? "bg-accent text-onaccent" : "bg-raised"}`}>
              <span className="text-[11px]/[14px] font-normal">{b}</span>{on}
            </button>
          );
        })}
      </div>
      <div className="selectable rounded-[5px] bg-cell px-2.5 py-2 font-mono text-sm/[21px]">
        <div>{toBinary(v)}</div>
        <div className="text-xs text-muted">0x{v.toString(16).toUpperCase().padStart(4, "0")} · dec {v}</div>
      </div>
    </Modal>
  );
}

// --- about ----------------------------------------------------------------------

const REPO = "https://github.com/ka1hung/ModBeak";

function About() {
  const version = useApp((s) => s.version);
  const copy = async () => {
    await Clipboard.SetText(`ModBeak ${version}`);
    toast("Version copied");
  };
  return (
    <Modal w={380} title="About ModBeak" submit={close}
      buttons={<>
        <span className="flex-1" />
        <button type="button" className="btn" onClick={() => void copy()}>Copy version</button>
        <button type="submit" autoFocus className="btn primary">Close</button>
      </>}>
      <div className="flex items-center gap-3">
        <Bird size={40} />
        <div>
          <div className="text-lg">Mod<b>Beak</b></div>
          <div className="selectable font-mono text-xs text-accenttext">Version {version}</div>
        </div>
      </div>
      <p className="text-muted">Reads, writes and simulates Modbus TCP and RTU devices.</p>
      <a href={REPO} className="text-accenttext hover:underline" onClick={(e) => { e.preventDefault(); void Browser.OpenURL(REPO); }}>{REPO}</a>
    </Modal>
  );
}

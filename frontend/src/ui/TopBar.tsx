import { System, Window } from "@wailsio/runtime";
import { openDialog, saveUI, toast, transfer, useApp } from "../state";
import { Bird, Icon } from "./icons";

export function addWatch(owner?: string) {
  const s = useApp.getState();
  if (!s.devices.length && !s.simulators.length) return toast("Add a device first");
  openDialog({ kind: "watch", owner: owner || s.selected || undefined });
}

const bar = "h-[30px] rounded-[5px] px-3 font-semibold";
const quiet = `${bar} hover:bg-text/8`;

export function TopBar() {
  const { version, instance } = useApp();
  const light = useApp((s) => s.ui.theme === "light");
  const win = System.IsWindows();
  return (
    <header className="drag flex h-11 flex-none items-center gap-1.5 bg-raised" style={{ paddingLeft: System.IsMac() ? 84 : 12, paddingRight: win ? 0 : 8 }}
      onDoubleClick={(e) => { if (win && e.target === e.currentTarget) void Window.ToggleMaximise(); }}>
      <Bird />
      <h1 className="mr-1 ml-0.5 text-base">Mod<b>Beak</b></h1>
      {instance > 1 && <span className="font-mono text-xs font-semibold" title="Another ModBeak is running. This one has its own config file.">#{instance}</span>}
      <button type="button" title="About ModBeak" className="mr-2 rounded px-1 font-mono text-xs text-muted hover:text-text" onClick={() => openDialog({ kind: "about" })}>{version}</button>
      <button type="button" className={`${bar} bg-text text-bg hover:opacity-85`} onClick={() => openDialog({ kind: "device" })}>+ Device</button>
      <button type="button" className={`${bar} bg-accent text-onaccent hover:opacity-85`} onClick={() => openDialog({ kind: "simulator" })}>+ Simulator</button>
      <button type="button" className={quiet} onClick={() => addWatch()}>+ Watch</button>
      <span className="flex-1 self-stretch" onDoubleClick={() => { if (win) void Window.ToggleMaximise(); }} />
      <button type="button" className={quiet} onClick={() => void transfer("Import")}>Import</button>
      <button type="button" className={quiet} onClick={() => void transfer("Export")}>Export</button>
      <button type="button" className={quiet} title={`Switch to ${light ? "dark" : "light"} theme`} onClick={() => saveUI({ theme: light ? "dark" : "light" })}>{light ? "Dark" : "Light"}</button>
      {win && (
        <div className="ml-2 flex self-stretch">
          <WinButton name="Minimise" d="M0 5.5H11" run={() => void Window.Minimise()} />
          <WinButton name="Maximise" d="M.5 .5H10.5V10.5H.5Z" run={() => void Window.ToggleMaximise()} />
          <WinButton name="Close" d="M0 0L11 11M11 0L0 11" run={() => void Window.Close()} />
        </div>
      )}
    </header>
  );
}

const WinButton = ({ name, d, run }: { name: string; d: string; run: () => void }) => (
  <button type="button" tabIndex={-1} aria-label={name} onClick={run}
    className={`flex w-[42px] items-center justify-center text-muted ${name === "Close" ? "hover:bg-[#c42b1c] hover:text-white" : "hover:bg-text/10 hover:text-text"}`}>
    <Icon d={d} width={1.1} />
  </button>
);

import { useEffect } from "react";
import { saveUI, useApp } from "../state";
import { Dialogs } from "./Dialogs";
import { Header, Toolbar } from "./Header";
import { Sidebar } from "./Sidebar";
import { Toasts } from "./Toasts";
import { TopBar } from "./TopBar";
import { Workspace } from "./Workspace";

export function App() {
  const ui = useApp((s) => s.ui);
  const idle = useApp((s) => !s.selected && !s.ui.allDevices);

  useEffect(() => { document.documentElement.dataset.theme = ui.theme; }, [ui.theme]);
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if (!(e.ctrlKey || e.metaKey) || e.altKey || e.shiftKey) return;
      const k = e.key.toLowerCase();
      if (k === "b") {
        e.preventDefault();
        saveUI({ sidebarCollapsed: !useApp.getState().ui.sidebarCollapsed });
      } else if (k === "a" && !(e.target instanceof HTMLInputElement)) {
        // Select one log, not the whole window.
        e.preventDefault();
        const sel = getSelection(), log = sel?.anchorNode?.parentElement?.closest(".selectable");
        if (log) sel!.selectAllChildren(log);
      }
    };
    window.addEventListener("keydown", key);
    return () => window.removeEventListener("keydown", key);
  }, []);

  return (
    <div className="flex h-full flex-col">
      <TopBar />
      <div className="flex min-h-0 flex-1">
        <Sidebar />
        <main className="flex min-w-0 flex-1 flex-col">
          <Header />
          {!idle && <Toolbar />}
          {idle
            ? <div className="flex flex-1 items-center justify-center border-t border-line text-muted">Select or add a device to start</div>
            : <Workspace />}
        </main>
      </div>
      <Dialogs />
      <Toasts />
    </div>
  );
}

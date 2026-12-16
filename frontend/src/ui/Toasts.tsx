import { useEffect } from "react";
import { useApp } from "../state";

export function Toasts() {
  const t = useApp((s) => s.toast);
  useEffect(() => {
    if (!t) return;
    const timer = setTimeout(() => useApp.setState({ toast: null }), t.bad ? 6000 : 3500);
    return () => clearTimeout(timer);
  }, [t]);
  return (
    <div role="status" aria-live="polite" className="pointer-events-none fixed inset-x-0 bottom-10 z-50 flex justify-center px-6">
      {t && (
        <button key={t.n} type="button" title="Dismiss" onClick={() => useApp.setState({ toast: null })}
          className={`pointer-events-auto max-w-full rounded-md border px-4 py-2 text-left whitespace-normal shadow-lg ${t.bad ? "border-bad bg-badbg text-text" : "border-line bg-raised"}`}>
          {t.text}
        </button>
      )}
    </div>
  );
}

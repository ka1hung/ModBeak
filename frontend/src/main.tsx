import "@fontsource/ibm-plex-mono/latin-400.css";
import "@fontsource/ibm-plex-mono/latin-500.css";
import "@fontsource/ibm-plex-mono/latin-600.css";
import "@fontsource/ibm-plex-sans/latin-400.css";
import "@fontsource/ibm-plex-sans/latin-500.css";
import "@fontsource/ibm-plex-sans/latin-600.css";
import "@fontsource/ibm-plex-sans/latin-700.css";
import { createRoot } from "react-dom/client";
import "./index.css";
import { message, start } from "./state";
import { App } from "./ui/App";

const root = createRoot(document.getElementById("root")!);
start().then(
  () => root.render(<App />),
  (e) => root.render(<p className="selectable p-6 text-bad">ModBeak could not start: {message(e)}</p>),
);

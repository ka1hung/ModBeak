// Window geometry of the workspace. Pure functions, no DOM.

export interface Rect { x: number; y: number; w: number; h: number }
export interface Size { w: number; h: number }
export type Layout = "Cascade" | "Rows" | "Cols" | "Grid";

export const MIN: Size = { w: 280, h: 140 };
const GAP = 3;
const STEP = 28;

/** Spreads n items over a length; they overlap once they would get too small. */
function slot(i: number, n: number, total: number, min: number): [pos: number, size: number] {
  const size = Math.min(total, Math.max(total / n, min));
  return [n > 1 ? (i * (total - size)) / (n - 1) : 0, size];
}

export function arrange(layout: Layout, n: number, area: Size): Rect[] {
  return Array.from({ length: n }, (_, i) => {
    if (layout === "Cascade") {
      const w = Math.max(MIN.w, area.w * 0.6), h = Math.max(MIN.h, area.h * 0.65);
      return cascade(i, { w, h }, area);
    }
    const cols = layout === "Rows" ? 1 : layout === "Cols" ? n : Math.ceil(Math.sqrt(n));
    const rows = Math.ceil(n / cols);
    const [x, w] = slot(i % cols, cols, area.w, MIN.w);
    const [y, h] = slot(Math.floor(i / cols), rows, area.h, MIN.h);
    return { x: x + GAP, y: y + GAP, w: w - 2 * GAP, h: h - 2 * GAP };
  });
}

/** Position of the i-th window of a cascade, starting over at the edge. */
export function cascade(i: number, size: Size, area: Size): Rect {
  const w = Math.min(size.w, area.w - 2 * GAP), h = Math.min(size.h, area.h - 2 * GAP);
  const room = Math.max(1, Math.floor(Math.min(area.w - w, area.h - h) / STEP));
  const k = i % room;
  return { x: GAP + k * STEP, y: GAP + k * STEP, w, h };
}

/** Keeps enough of the title bar inside the area to grab it. */
export function keepVisible(r: Rect, area: Size): Rect {
  return {
    ...r,
    x: Math.min(Math.max(r.x, 120 - r.w), Math.max(0, area.w - 80)),
    y: Math.min(Math.max(r.y, 0), Math.max(0, area.h - 32)),
  };
}

/** Moves the edges named in `edges` (n, e, s, w) by dx, dy. */
export function resize(r: Rect, edges: string, dx: number, dy: number): Rect {
  const o = { ...r };
  if (edges.includes("e")) o.w = Math.max(MIN.w, r.w + dx);
  if (edges.includes("s")) o.h = Math.max(MIN.h, r.h + dy);
  if (edges.includes("w")) { o.w = Math.max(MIN.w, r.w - dx); o.x = r.x + r.w - o.w; }
  return o;
}

import assert from "node:assert/strict";
import test from "node:test";
import { arrange, cascade, keepVisible, MIN, resize } from "./layout.ts";

const area = { w: 1200, h: 800 };

test("tiles fill the area without overlapping", () => {
  assert.deepEqual(arrange("Cols", 3, area).map((r) => r.x), [3, 403, 803]);
  assert.deepEqual(arrange("Rows", 2, area), [{ x: 3, y: 3, w: 1194, h: 394 }, { x: 3, y: 403, w: 1194, h: 394 }]);
  const g = arrange("Grid", 5, area);
  assert.deepEqual([g[3].x, g[3].y, g[0].w, g[0].h], [3, 403, 394, 394]);
});

test("too many tiles overlap but stay inside and readable", () => {
  for (const l of ["Rows", "Cols", "Grid"] as const) {
    for (const r of arrange(l, 40, area)) {
      assert.ok(r.h >= MIN.h - 6 && r.w >= MIN.w - 6);
      assert.ok(r.x + r.w <= area.w && r.y + r.h <= area.h, `${l} ${JSON.stringify(r)}`);
    }
  }
});

test("cascade starts over at the edge", () => {
  const size = { w: 620, h: 360 };
  for (let i = 0; i < 60; i++) {
    const r = cascade(i, size, area);
    assert.ok(r.x + r.w <= area.w && r.y + r.h <= area.h);
  }
  assert.equal(cascade(1, size, area).x - cascade(0, size, area).x, 28);
  assert.ok(cascade(0, size, { w: 400, h: 200 }).w <= 400);
});

test("dragging cannot lose the title bar", () => {
  const r = { x: 0, y: 0, w: 300, h: 200 };
  assert.equal(keepVisible({ ...r, x: -900 }, area).x, -180);
  assert.equal(keepVisible({ ...r, y: -50 }, area).y, 0);
  assert.equal(keepVisible({ ...r, y: 5000 }, area).y, 768);
});

test("resizing from the left keeps the right edge", () => {
  const r = resize({ x: 100, y: 0, w: 400, h: 200 }, "sw", 500, 10);
  assert.deepEqual(r, { x: 220, y: 0, w: 280, h: 210 });
});

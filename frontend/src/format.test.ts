import assert from "node:assert/strict";
import test from "node:test";
import { columnWidth, formatName, parseField, range, toBinary, width } from "./format.ts";

const w = { functionCode: 3, startAddress: 101, quantity: 8, format: "f32le", asciiCharsPerRow: 7 };

test("labels", () => {
  assert.equal(range(w), "101–108");
  assert.equal(formatName(w), "Float32 LE");
  assert.equal(formatName({ ...w, functionCode: 1 }), "Bool");
});

test("cell width in registers", () => {
  assert.equal(width(w), 2);
  assert.equal(width({ ...w, format: "ascii" }), 4);
  assert.equal(width({ ...w, functionCode: 2 }), 1);
  assert.ok(columnWidth({ ...w, format: "ascii", asciiCharsPerRow: 250 }) > 2000);
});

test("number fields", () => {
  assert.equal(parseField("12", 1, 125, 5), 12);
  assert.equal(parseField("999", 1, 125, 5), 125);
  assert.equal(parseField("0", 1, 125, 5), 1);
  for (const bad of ["", "x", "-3", "1.5"]) assert.equal(parseField(bad, 1, 125, 5), 5);
});

test("binary text", () => assert.equal(toBinary(0x1234), "0001 0010 0011 0100"));

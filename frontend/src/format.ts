// Labels and hints. Values themselves are formatted in Go.

export const FC = ["", "FC01", "FC02", "FC03", "FC04"];
export const FC_NAME = ["", "FC01 Coils", "FC02 DI", "FC03 HR", "FC04 IR"];

export const FORMATS: [id: string, name: string, hint: string][] = [
  ["u16", "UInt16", "0..65535"],
  ["i16", "Int16", "-32768..32767"],
  ["hex", "Hex", "0x0000..0xFFFF"],
  ["bin", "Binary", "16 bits"],
  ["u32be", "UInt32 BE", "0..4294967295"],
  ["u32le", "UInt32 LE", "0..4294967295"],
  ["i32be", "Int32 BE", "-2147483648..2147483647"],
  ["i32le", "Int32 LE", "-2147483648..2147483647"],
  ["f32be", "Float32 BE", "IEEE-754 float (e.g. 3.14, -1.5e3)"],
  ["f32le", "Float32 LE", "IEEE-754 float (e.g. 3.14, -1.5e3)"],
  ["ascii", "ASCII", ""],
];

interface Range { functionCode: number; startAddress: number; quantity: number; format: string; asciiCharsPerRow: number }

export const isBit = (w: { functionCode: number }) => w.functionCode < 3;
export const formatName = (w: Range) => (isBit(w) ? "Bool" : (FORMATS.find((f) => f[0] === w.format)?.[1] ?? w.format));
export const range = (w: Range) => `${w.startAddress}–${w.startAddress + w.quantity - 1}`;

/** Registers per cell, for the address next to each value. */
export const width = (w: Range) =>
  isBit(w) ? 1 : w.format === "ascii" ? Math.ceil(w.asciiCharsPerRow / 2) : w.format.includes("32") ? 2 : 1;

/** Column width in px that fits the longest value of a format. */
export function columnWidth(w: Range): number {
  if (isBit(w)) return 130;
  if (w.format === "bin") return 222;
  if (w.format === "hex") return 116;
  if (w.format === "ascii") return 72 + w.asciiCharsPerRow * 8;
  return w.format.includes("32") ? 172 : 106;
}

/** Commits a number field: the clamped value, or the old one for nonsense. */
export function parseField(text: string, lo: number, hi: number, old: number): number {
  const v = /^\s*\d+\s*$/.test(text) ? parseInt(text, 10) : NaN;
  return Number.isNaN(v) ? old : Math.min(hi, Math.max(lo, v));
}

export const toBinary = (v: number) => v.toString(2).padStart(16, "0").replace(/(....)(?=.)/g, "$1 ");

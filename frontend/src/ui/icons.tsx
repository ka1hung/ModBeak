export const Icon = ({ d, size = 11, width = 1.2 }: { d: string; size?: number; width?: number }) => (
  <svg width={size} height={size} viewBox="0 0 11 11" aria-hidden="true">
    <path d={d} fill="none" stroke="currentColor" strokeWidth={width} />
  </svg>
);

export const EDIT = "M1 10L1.5 7.5L8 1L10 3L3.5 9.5Z";
export const MINIMISE = "M1 9.5H10";
export const MAXIMISE = "M1 1H10V10H1Z";
export const RESTORE = "M1 3.5H7.5V10H1ZM3.5 3.5V1H10V7.5H7.5";
export const CLOSE = "M1 1L10 10M10 1L1 10";
export const CASCADE = "M3.5 3.5H10V10H3.5ZM3.5 7.5H1V1H7.5V3.5";
export const ROWS = "M1 1H10V10H1ZM1 5.5H10";
export const COLS = "M1 1H10V10H1ZM5.5 1V10";
export const GRID = "M1 1H10V10H1ZM1 5.5H10M5.5 1V10";

export const Bird = ({ size = 30 }: { size?: number }) => (
  <svg width={size} height={size} viewBox="8 2 92 86" aria-hidden="true">
    <path d="M56 24L74 6L64 32Z" fill="#FAD65B" />
    <path d="M64 26L90 10L72 36Z" fill="#F0C032" />
    <path d="M70 34L96 28L78 44Z" fill="#D9A519" />
    <path d="M30 50C30 30 44 22 56 22C72 22 82 34 82 52C82 72 70 84 54 84C38 84 28 74 28 62V56Z" fill="#FCE088" />
    <circle cx="44" cy="63" r="11" fill="#FF7C3D" />
    <circle cx="42" cy="46" r="4" fill="#1A0F08" />
    <path d="M28 50Q14 56 14 66Q16 71 24 70Q30 66 32 60Z" fill="#5A3A2A" />
  </svg>
);

// The toolbar's marks, drawn on a grid of 24 in the strokes of the screens'
// other icons (shared-web icons.tsx), which has none of these.
import type { ReactNode } from "react";
import { sheetFormats } from "./sheetLocale";
import type { ToolIcon } from "./types";

const lines = (...rows: [number, number, number][]) => rows.map(([y, from, to]) => <path key={y} d={`M${from} ${y}H${to}`} />);
const letter = (text: string, style: object = {}) => <text x="12" y="17" textAnchor="middle" fontSize="15" fill="currentColor" stroke="none" style={style}>{text}</text>;
/** The workbook's currency sign (sheetLocale.ts), one of more letters smaller so that it keeps within the mark's square. */
const currencySign = () => {
  const { symbol } = sheetFormats();
  const size = [...symbol].length > 2 ? 8 : [...symbol].length > 1 ? 11 : 15;
  return <text x="12" y={size === 15 ? 17 : 16} textAnchor="middle" fontSize={size} fill="currentColor" stroke="none">{symbol}</text>;
};

// A mark drawn anew each time is one that changes with where the person is.
const marks: Record<ToolIcon, ReactNode | (() => ReactNode)> = {
  undo: <path d="M8 5 4 9l4 4M4 9h10a5 5 0 0 1 0 10h-3" />,
  redo: <path d="m16 5 4 4-4 4M20 9H10a5 5 0 0 0 0 10h3" />,
  print: <path d="M7 9V4h10v5M7 17H5a1 1 0 0 1-1-1v-5a2 2 0 0 1 2-2h12a2 2 0 0 1 2 2v5a1 1 0 0 1-1 1h-2M7 14h10v6H7z" />,
  spell: <path d="m4 14 4-9 4 9M5.5 11h5M13 16l3 3 5-6" />,
  paint: <path d="M5 4h12v5H5zM17 6h3v6h-9v3M9.5 15h3v5h-3z" />,
  bold: letter("B", { fontWeight: 700 }),
  italic: letter("I", { fontStyle: "italic", fontFamily: "serif" }),
  underline: <>{letter("U")}<path d="M6 20.5h12" /></>,
  strike: <>{letter("S")}<path d="M5 12h14" /></>,
  textColour: <><text x="12" y="15" textAnchor="middle" fontSize="14" fill="currentColor" stroke="none">A</text><path d="M5 20h14" strokeWidth="3.5" /></>,
  highlight: <path d="m14 4 6 6-8 8H8l-2-2v-4zM11 7l6 6M4 21h7" />,
  fill: <path d="m10 4 8 8-6.5 6.5a1.5 1.5 0 0 1-2 0L4 13zM10 4 8 2M4.5 12.5h13M20 15s2 2.5 2 4a2 2 0 0 1-4 0c0-1.5 2-4 2-4z" />,
  link: <path d="M10 14a4 4 0 0 0 6 0l3-3a4 4 0 0 0-6-6l-1 1M14 10a4 4 0 0 0-6 0l-3 3a4 4 0 0 0 6 6l1-1" />,
  comment: <path d="M5 4h14a1 1 0 0 1 1 1v15l-4-4H5a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1zM12 7v6M9 10h6" />,
  share: <path d="M10 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM3 20v-1.5C3 16 6.5 15 10 15s7 1 7 3.5V20zM19 8v6M16 11h6" />,
  web: <path d="M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM3.5 9.5h17M3.5 14.5h17M12 3c-5 5-5 13 0 18 5-5 5-13 0-18z" />,
  image: <path d="M5 5h14v14H5zM5 16l4-4 3 3 3-3 4 4M9 9h.01" />,
  left: lines([6, 4, 20], [10, 4, 14], [14, 4, 20], [18, 4, 14]),
  center: lines([6, 4, 20], [10, 7, 17], [14, 4, 20], [18, 7, 17]),
  right: lines([6, 4, 20], [10, 10, 20], [14, 4, 20], [18, 10, 20]),
  justify: lines([6, 4, 20], [10, 4, 20], [14, 4, 20], [18, 4, 20]),
  checklist: <path d="m3 7 2 2 3-4M11 7h10M3 17l2 2 3-4M11 17h10" />,
  spacing: <path d="M11 6h9M11 12h9M11 18h9M6 5v14M3.5 7.5 6 5l2.5 2.5M3.5 16.5 6 19l2.5-2.5" />,
  bullets: <path d="M10 6h10M10 12h10M10 18h10M5 6h.01M5 12h.01M5 18h.01" strokeLinecap="round" />,
  numbering: <><path d="M10 6h10M10 12h10M10 18h10" />{[1, 2, 3].map((n) => <text key={n} x="5" y={2.5 + n * 6} textAnchor="middle" fontSize="7" fill="currentColor" stroke="none">{n}</text>)}</>,
  outdent: <path d="M4 5h16M11 10h9M11 14h9M4 19h16M8 9l-3 3 3 3" />,
  indent: <path d="M4 5h16M11 10h9M11 14h9M4 19h16M5 9l3 3-3 3" />,
  clear: <path d="M6 5h12M12 5l-2 8M4 4l16 16M9.5 15 9 19" />,
  currency: currencySign,
  percent: letter("%"),
  fewer: <text x="12" y="16" textAnchor="middle" fontSize="11" fill="currentColor" stroke="none">.0←</text>,
  further: <text x="12" y="16" textAnchor="middle" fontSize="11" fill="currentColor" stroke="none">.00→</text>,
  number: <text x="12" y="16" textAnchor="middle" fontSize="11" fill="currentColor" stroke="none">123</text>,
  borders: <path d="M4 4h16v16H4zM12 4v16M4 12h16" />,
  merge: <path d="M4 5h6v14H4zM14 5h6v14h-6zM6 12h5M18 12h-5M9 10l2 2-2 2M15 10l-2 2 2 2" />,
  middle: <path d="M4 12h16M12 3v6M9.5 6.5 12 9l2.5-2.5M12 21v-6M9.5 17.5 12 15l2.5 2.5" />,
  wrap: <path d="M4 6h16M4 12h13a3 3 0 0 1 0 6h-4M15 16l-2 2 2 2M4 18h5" />,
  rotate: <><text x="9" y="18" textAnchor="middle" fontSize="12" fill="currentColor" stroke="none" transform="rotate(-35 9 14)">A</text><path d="M14 20 21 13M21 17v-4h-4" /></>,
  chart: <path d="M5 4h14v16H5zM9 16v-4M12 16V8M15 16v-6" />,
  filter: <path d="M4 5h16l-6 8v6l-4-2v-4z" />,
  sum: <path d="M18 6V4H6l7 8-7 8h12v-2" />,
  layout: <path d="M4 5h16v14H4zM4 10h16M11 10v9" />,
  theme: <path d="M12 4a8 8 0 1 0 0 16c1.5 0 2-1 1.5-2-.7-1.5.3-3 2-3H18a2 2 0 0 0 2-2c0-5-3.6-9-8-9zM8 12h.01M10 8h.01M14.5 8h.01" strokeLinecap="round" />,
  transition: <path d="M4 6h10v12H4zM17 7v10M20 8.5v7" />,
  add: <path d="M12 5v14M5 12h14" />,
  select: <path d="m6 4 12 7-5 1.5L10.5 18z" />,
  textBox: <path d="M4 4h16v16H4zM8 9V8h8v1M12 8v8M10.5 16h3" />,
  shape: <path d="M4 4h10v10H4zM20 15a5.5 5.5 0 1 1-8-1" />,
  drawLine: <path d="M5 19 19 5" />,
  stroke: <><path d="m6 14 9-9 3 3-9 9H6z" /><path d="M5 20.5h14" strokeWidth="3" /></>,
  weight: <><path d="M4 6h16" strokeWidth="1" /><path d="M4 11h16" strokeWidth="2.5" /><path d="M4 17.5h16" strokeWidth="4.5" /></>,
  dash: <path d="M4 7h16M4 12h4M10 12h4M16 12h4M4 17h2M8 17h2M12 17h2M16 17h2" />,
  more: <path d="M12 6h.01M12 12h.01M12 18h.01" strokeWidth="3" strokeLinecap="round" />,
  search: <path d="M10.5 17a6.5 6.5 0 1 0 0-13 6.5 6.5 0 0 0 0 13ZM15.2 15.2 20 20" />,
  zoomIn: <path d="M10.5 17a6.5 6.5 0 1 0 0-13 6.5 6.5 0 0 0 0 13ZM15.2 15.2 20 20M10.5 8v5M8 10.5h5" />,
  // A letter with a plus by it: the font list's More fonts.
  fontAdd: <path d="M3 19 8.5 5h1L15 19M5.3 14h7.4M19 8v6M16 11h6" />,
  // A picture placeholder's shapes, as Insert › Placeholder › Image placeholder draws them.
  rectangle: <path d="M4 5h16v14H4z" />,
  roundedRectangle: <rect x="4" y="5" width="16" height="14" rx="3.5" />,
  ellipse: <circle cx="12" cy="12" r="8" />,
  // The modes, as the list of them marks each and its button shows the one it is in: a pencil, a pencil in a speech bubble, an eye.
  editing: <path d="M4 20h4L18.5 9.5a2.1 2.1 0 0 0-3-3L5 17zM13.5 8.5l2 2" />,
  suggesting: <path d="M4 4h16v12H8l-4 4zM8 12.5V11l4.5-4.5 1.5 1.5L9.5 12.5zM12.5 12.5H16" />,
  viewing: <path d="M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12zM12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6z" />,
  // The menus folded away and back: the arrow at the toolbar's end.
  hideMenus: <path d="m7 14.5 5-5 5 5" />,
  showMenus: <path d="m7 9.5 5 5 5-5" />,
  palette: <path d="M12 4a8 8 0 1 0 0 16c1.5 0 2-1 1.5-2-.7-1.5.3-3 2-3H18a2 2 0 0 0 2-2c0-5-3.6-9-8-9zM8 12h.01M10 8h.01M14.5 8h.01" />,
};

/** The marks of what is done to a line, as they are for one that reads from the right: its bullet, its number and its way in at the right. */
const rightwardMarks: Partial<Record<ToolIcon, ReactNode>> = {
  checklist: <path d="m16 7 2 2 3-4M3 7h10M16 17l2 2 3-4M3 17h10" />,
  bullets: <path d="M4 6h10M4 12h10M4 18h10M19 6h.01M19 12h.01M19 18h.01" strokeLinecap="round" />,
  numbering: <><path d="M4 6h10M4 12h10M4 18h10" />{[1, 2, 3].map((n) => <text key={n} x="19" y={2.5 + n * 6} textAnchor="middle" fontSize="7" fill="currentColor" stroke="none">{n}</text>)}</>,
  outdent: <path d="M4 5h16M4 10h9M4 14h9M4 19h16M16 9l3 3-3 3" />,
  indent: <path d="M4 5h16M4 10h9M4 14h9M4 19h16M19 9l-3 3 3 3" />,
};

/** `rightward`: the line the person is in reads from the right. Undo and redo turn over with the screen instead (readingSides.css). */
export const ToolMark = ({ name, size = 20, rightward }: { name: ToolIcon; size?: number; rightward?: boolean }) => {
  const mark = (rightward && rightwardMarks[name]) || marks[name];
  return (
    <svg data-leafen-icon-glyph={name === "undo" || name === "redo" ? name : undefined} width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinejoin="round" aria-hidden>
      {typeof mark === "function" ? mark() : mark}
    </svg>
  );
};

/** Everything is in the drive: a cloud with a check in it, which the shared icons haven't. */
export const SavedIcon = ({ size }: { size: number }) => (
  <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
    <path d="M6.8 18.8a4.3 4.3 0 0 1-.5-8.57 6 6 0 0 1 11.6 1.22 3.7 3.7 0 0 1-.5 7.35zM9 13.8l2.2 2.2 4-4.2" />
  </svg>
);

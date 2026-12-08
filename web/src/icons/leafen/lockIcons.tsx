import { LockSimpleOpen as PhosphorLockSimpleOpen } from "@phosphor-icons/react";
import { ICON_SIZES, IconSvg, PhosphorIconSvg, smallMark, type LeafenIconProps } from "./iconPrimitives";
import { LockFillIcon } from "./notionMarkIcons";

// Leafen's own plain lock, closed and open — a round-topped shackle half as
// wide as the body over a body with small outer corners, no keyhole — drawn
// where Notion paints its lock (read 2026-12-08 at 1440 in dark, dpr 1, in
// two tabs, its glyph names on its icons): its lock 12.05 across from 3.975
// and 1.95 down to 17.6 on its 20 box, the body from 7.35, in a 1.25 line,
// as a place button, a place menu's rows, the sidebar's customize list (at
// 22), the share button and a database's view settings row draw it; below
// 18px its small one on a 16 box, the same ink scaled (3.175, 1.6, 9.65 by
// 12.45) in a 1.25px line at 16, as a copied link's notice and the mark
// beside a private teamspace's name. Its open lock keeps the body, its
// shackle's right leg lifted off it (Notion's swings out to the right, 14.9
// across: the shape is Leafen's own).

/** The line in units of the 20-unit view: Notion's 1.25 at 20, and below 18px its small lock's 1.25 at 16. */
function lockLine(p: LeafenIconProps) {
  return smallMark(p.pixels ?? ICON_SIZES[p.size ?? "small"]) ? 1.5625 : 1.25;
}

const n = (value: number) => Math.round(value * 1000) / 1000;

function LockGlyph({ open, ...p }: LeafenIconProps & { open: boolean }) {
  const line = lockLine(p), half = line / 2;
  const left = n(6.9875 + half), right = n(13.0125 - half), radius = n((right - left) / 2);
  const bodyTop = n(7.35 + half), bend = n(1.95 + half + radius);
  return (
    <IconSvg {...p} viewBox="0 0 20 20" glyph={open ? "lock-open" : "lock"} strokeWidth={line}>
      <rect x={n(3.975 + half)} y={bodyTop} width={n(12.05 - line)} height={n(10.25 - line)} rx={n(1.25 - half)} />
      <path d={`M${left} ${bodyTop}V${bend}a${radius} ${radius} 0 0 1 ${n(2 * radius)} 0${open ? "" : `V${bodyTop}`}`} />
    </IconSvg>
  );
}

/** A closed lock; `weight="fill"` draws the filled one (LockFillIcon). */
export const LockIcon = (p: LeafenIconProps) => (p.weight === "fill" ? <LockFillIcon {...p} /> : <LockGlyph {...p} open={false} />);

/** An open lock; `weight="fill"` draws Phosphor's filled one. */
export const UnlockIcon = (p: LeafenIconProps) => (p.weight === "fill"
  ? <PhosphorIconSvg {...p} icon={PhosphorLockSimpleOpen} /> : <LockGlyph {...p} open />);

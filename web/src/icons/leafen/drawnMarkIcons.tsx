import { IconSvg, type LeafenIconProps } from "./iconPrimitives";

// Marks drawn here by hand, each on its 20 box, for the places no
// library mark fits.

/**
 * A page's verification run out: the verified seal and its check, the seal's
 * line dashed, a dash on each point and in each hollow of it.
 */
export const VerificationExpiredIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} glyph="verification-expired">
    <path pathLength="16" strokeDasharray=".6 .4" strokeDashoffset=".3" strokeLinecap="butt"
      d="M16.5 10c0 .78-1.11 1.37-1.42 2.11-.29.71.09 1.92-.49 2.49s-1.78.19-2.49.49C11.38 15.39 10.78 16.5 10 16.5s-1.38-1.11-2.11-1.42c-.71-.29-1.92.09-2.49-.49s-.19-1.78-.49-2.49C4.61 11.38 3.5 10.78 3.5 10s1.11-1.38 1.42-2.11C5.21 7.19 4.83 5.98 5.4 5.4S7.19 5.21 7.89 4.92C8.63 4.61 9.22 3.5 10 3.5S11.38 4.61 12.11 4.92c.71.29 1.92-.09 2.49.49s.19 1.78.49 2.49C15.39 8.63 16.5 9.22 16.5 10Z" />
    <path d="M7.6 10.4 9.2 12 12.6 8.4" />
  </IconSvg>
);

/**
 * A button's "버튼 클릭": a pointer, its head filled and its tail a line,
 * with six short rays round its tip (up, both upper corners, both sides and
 * the lower left); ink 2.5–17.5 across, 2.5–18 down.
 */
export const ButtonClickIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} viewBox="0 0 20 20" glyph="button-click" strokeWidth="1.4">
    <path d="M9.75 3.25V5.15M5.25 5.25 6.7 6.7M14.25 5.25 12.8 6.7M3.25 9.75H5.3M14.7 9.75H16.75M5.2 14.45 6.7 12.95" />
    <path d="M9.3 8.85V15.25L11.15 13.7 14.2 13.35Z" fill="currentColor" strokeWidth="0.8" />
    <path d="M11.9 14.1 13.4 17.15" strokeWidth="1.7" />
  </IconSvg>
);

/**
 * A form's "미리보기" eye, a 20px one trimmed to 18.07 across: an almond in a
 * 1.3 line from side to side of its box, 4–16 down, round its iris, a thick
 * ring 3.4 out with a 1.1 hole.
 */
export const FormPreviewEyeIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} pixels={20} width={18.07} height={20} viewBox="0.96 0 18.07 20" glyph="form-preview-eye" strokeWidth="1.3">
    <path d="M1.7 10C3.45 6.6 6.55 4.7 10 4.7S16.55 6.6 18.3 10C16.55 13.4 13.45 15.3 10 15.3S3.45 13.4 1.7 10Z" />
    <circle cx="10" cy="10" r="2.25" strokeWidth="2.3" />
  </IconSvg>
);

/**
 * A page button's icon picker with no icon chosen: a filled face filling its
 * box, two upright eyes and a smile cut out of it — eyes 1.76 by 2.04 round
 * 7.37 and 12.63 across, 8.65 down; the smile a 1.25 band with round ends
 * from 7 to 13 across, its lower edge 14 down at the middle (ink read
 * 2026-12-10 at 1440 in dark).
 */
export const EmojiFaceFillIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} viewBox="2.37 2.37 15.26 15.26" glyph="emoji-face-fill">
    <path fill="currentColor" stroke="none" fillRule="evenodd"
      d="M2.37 10A7.63 7.63 0 1 0 17.63 10 7.63 7.63 0 1 0 2.37 10ZM6.49 8.65A.88 1.02 0 1 0 8.25 8.65.88 1.02 0 1 0 6.49 8.65ZM11.75 8.65A.88 1.02 0 1 0 13.51 8.65.88 1.02 0 1 0 11.75 8.65ZM8.05 11.7A.63.63 0 0 0 7 12.4 3.6 3.6 0 0 0 13 12.4.63.63 0 0 0 11.95 11.7 2.37 2.37 0 0 1 8.05 11.7Z" />
  </IconSvg>
);

/**
 * A filled lock, as the share window's "일반 사용 권한" and a private page's
 * place in the top bar show it: a thick
 * shackle 4.25 round over a body 12.05 by 10.2 with 2.4 corners, a keyhole cut
 * in it, a 1.35 round head over a 1.1 stem; ink 4–16 across, 1.7–17.6 down.
 */
export const LockFillIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} viewBox="0 0 20 20" glyph="lock-fill">
    <g fill="currentColor" stroke="none">
      <path d="M5.75 7.4V5.95A4.25 4.25 0 0 1 14.25 5.95V7.4H12.5V5.95A2.5 2.5 0 0 0 7.5 5.95V7.4Z" />
      <path fillRule="evenodd" d="M6.4 7.4H13.6A2.425 2.425 0 0 1 16.025 9.825V15.175A2.425 2.425 0 0 1 13.6 17.6H6.4A2.425 2.425 0 0 1 3.975 15.175V9.825A2.425 2.425 0 0 1 6.4 7.4ZM10 10.225A1.35 1.35 0 0 1 10.55 12.807V14.05A0.55 0.55 0 0 1 9.45 14.05V12.807A1.35 1.35 0 0 1 10 10.225Z" />
    </g>
  </IconSvg>
);

/**
 * "체크박스" among a status's "다음과 같이 표시" choices, an outlined box there
 * (a column's menu and the phone's sheet alike), where the checkbox type's
 * own mark is a filled box: a 1.25 ring
 * 3.125–16.875 across and down with 2.125 corners, a ✓ in the same line
 * inside it from 7.35, 10.35 down to 9.35, 12.65 and up to 12.35, 7.65.
 */
export const CheckSquareOutlineIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} viewBox="0 0 20 20" glyph="check-square-outline" strokeWidth="1.25">
    <rect x="3.75" y="3.75" width="12.5" height="12.5" rx="1.5" />
    <path d="M7.35 10.35 9.35 12.65 12.35 7.65" />
  </IconSvg>
);

/**
 * A page chip's "×" in a phone's relation filter, a bold small ✕ at 16px:
 * two strokes crossing in
 * its middle, 1.5 of 16 thick with round ends, ink 3.05–12.95 both ways.
 */
export const XMarkBoldSmallIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} viewBox="0 0 16 16" glyph="x-mark-bold-small" line={1.5}>
    <path d="M3.8 3.8 12.2 12.2M12.2 3.8 3.8 12.2" />
  </IconSvg>
);

/**
 * A checkbox condition's value in its pill, a small box and a small ticked
 * box (14px in "Done 속성이 [☐ 선택 취소됨] 값으로 …" and "[☑ 선택됨]"): a
 * ring 2.375–13.625 of 16
 * across and down in a 1.25 line with 1.875 corners, ticked by a ✓ in the
 * same line from 5.85, 8.23 down to 7.48, 10.1 and up to 9.85, 6.1.
 */
export const CheckboxValueIcon = ({ checked, ...p }: LeafenIconProps & { checked: boolean }) => (
  <IconSvg {...p} viewBox="0 0 16 16" glyph={checked ? "checkbox-value-checked" : "checkbox-value"} line={1.25}>
    <rect x="3" y="3" width="10" height="10" rx="1.25" />
    {checked ? <path d="M5.85 8.23 7.48 10.1 9.85 6.1" /> : null}
  </IconSvg>
);

/**
 * A checkbox formula's mark in an automation's "내 값" chip, a ticked box on
 * its 20 box (14px): a ring 3.125–16.875 across and down in a 1.25 line with 2.125 corners,
 * ticked by a ✓ in the same line from 7.34, 10.33 down to 9.25, 12.6 and up
 * to 12.34, 7.66 — an outline, not the filled checkbox type mark.
 */
export const CheckmarkSquareIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} viewBox="0 0 20 20" glyph="checkmark-square" strokeWidth="1.25">
    <rect x="3.75" y="3.75" width="12.5" height="12.5" rx="1.5" />
    <path d="M7.34 10.33 9.25 12.6 12.34 7.66" />
  </IconSvg>
);

/**
 * "변수 정의" on an automation list's card, a small left-aligned text mark:
 * four lines 2.67 apart in a
 * 1.25 line on a 16 box, 4 to 12 down, from 2.3 to 13.7 across and the last
 * one to the middle.
 */
export const LeftAlignedLinesIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} viewBox="0 0 16 16" glyph="left-aligned-lines" line={1.25}>
    <path d="M2.3 4h11.4M2.3 6.67h11.4M2.3 9.33h11.4M2.3 12H8" />
  </IconSvg>
);

/**
 * A token made again, at 16 in an API token's row and at 32 over its
 * refresh question: a ring 5.5 round the middle of a 16 box in a 1.25 line, and
 * inside it an arrow going clockwise — three quarters round 2.16 from the
 * middle in a 1.15 line, from the right through the bottom to the top,
 * where a filled head 2.7 high points on to the right.
 */
export const RefreshInCircleIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} viewBox="0 0 16 16" glyph="refresh-in-circle" line={1.25}>
    <circle cx="8" cy="8" r="5.5" />
    <path d="M10.16 8A2.16 2.16 0 1 1 8 5.84" strokeWidth="1.15" />
    <path d="M8.1 4.7 9.8 5.84 8.1 6.98Z" fill="currentColor" strokeWidth="0.4" />
  </IconSvg>
);

/**
 * A sprint's "미완료 작업" row, the work left when a sprint ends: a square
 * 3.75–16.25 in a 1.25 line, its corners 1.5 round, drawn dashed — its four
 * corners, their arms running on to 6.24 from the edge, and one dash
 * 9.01–10.99 in the middle of each side — with a check inside, from its left
 * foot up to its top right.
 */
export const SquareDashedCheckIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} viewBox="0 0 20 20" glyph="square-dashed-check" strokeWidth="1.25">
    <path d="M3.75 6.24v-.99a1.5 1.5 0 0 1 1.5-1.5h.99M13.76 3.75h.99a1.5 1.5 0 0 1 1.5 1.5v.99M16.25 13.76v.99a1.5 1.5 0 0 1-1.5 1.5h-.99M6.24 16.25h-.99a1.5 1.5 0 0 1-1.5-1.5v-.99" />
    <path d="M9.01 3.75h1.98M16.25 9.01v1.98M9.01 16.25h1.98M3.75 9.01v1.98" />
    <path d="M7.25 10.42 9.08 12.56 12.08 7.56" />
  </IconSvg>
);

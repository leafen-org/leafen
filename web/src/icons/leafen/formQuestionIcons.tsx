import { IconSvg, type LeafenIconProps } from "./iconPrimitives";

// A form's kinds of new question (the builder's "유형 선택" and a question's
// "질문 유형" list) — in thin outline, unlike the solid and heavier marks of
// a property's type, so a question reads apart from a property: each on its
// 20 box in a 1.25 line, in Leafen's own lines.

/** Four lines 3.33 apart from 5 to 15, 2.9 to 17.1 across, the last one to 10. */
export const TextJustifyLeftIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} viewBox="0 0 20 20" glyph="text-justify-left" strokeWidth="1.25">
    <path d="M2.9 5h14.2M2.9 8.33h14.2M2.9 11.67h14.2M2.9 15H10" />
  </IconSvg>
);

/** A calendar: a ring 3.125–16.875 each way with 2.125 corners, its top band filled down to 6.8, and ten days as dots in rows of three, four and three. */
export const ViewCalendarIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} viewBox="0 0 20 20" glyph="view-calendar" strokeWidth="1.25">
    <rect x="3.75" y="3.75" width="12.5" height="12.5" rx="1.5" />
    <g fill="currentColor" stroke="none">
      <path d="M3.125 6.8V5.25a2.125 2.125 0 0 1 2.125-2.125h9.5a2.125 2.125 0 0 1 2.125 2.125V6.8Z" />
      {[[8.84, 8.84], [11.16, 8.84], [13.47, 8.84], [6.53, 11.16], [8.84, 11.16], [11.16, 11.16], [13.47, 11.16], [6.53, 13.47], [8.84, 13.47], [11.16, 13.47]]
        .map(([cx, cy]) => <circle key={`${cx},${cy}`} cx={cx} cy={cy} r="0.69" />)}
    </g>
  </IconSvg>
);

/**
 * Two people in outline: a head 4.3 by 5 at 5.98, 7.33 over shoulders whose
 * line is cut off square short of the one on the right, a little in front;
 * that one's head 4.8 by 5.6 at 13.63, 6.86 over a closed dome from 9.46 to
 * 17.79, its foot at 15.92.
 */
export const PeopleOutlineIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} viewBox="0 0 20 20" glyph="people" strokeWidth="1.25">
    <ellipse cx="5.98" cy="7.33" rx="2.15" ry="2.51" />
    <ellipse cx="13.63" cy="6.86" rx="2.39" ry="2.79" />
    <path strokeLinecap="butt" d="M8.25 12.68A4.235 4.235 0 0 0 5.98 12.03C4.32 12.03 2.88 12.96 2.24 14.31C2.04 14.73 2.14 15.13 2.4 15.43S3.08 15.92 3.54 15.92H7.85" />
    <path d={"M17.79 14.3c-.67-1.56-2.28-2.65-4.16-2.65s-3.5 1.09-4.17 2.65C9.28 14.72 9.38 15.13 9.65 15.43S10.33 15.92 10.79 15.92H16.46"
      + "C16.92 15.92 17.35 15.73 17.61 15.43S17.98 14.72 17.79 14.3Z"} />
  </IconSvg>
);

/**
 * A paperclip of one wire on the rising diagonal: from its inner end down to
 * a 1.425 hook, up round a 2.85 top, down the long side round a 4.275 foot
 * about the hook's middle, and up to its outer end.
 */
export const PaperClipIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} viewBox="0 0 20 20" glyph="paper-clip" strokeWidth="1.25">
    <path d="M9.96 8.78 7.27 11.47A1.425 1.425 0 0 0 9.28 13.49L14.66 8.11A2.85 2.85 0 0 0 10.63 4.08L5.25 9.46A4.275 4.275 0 0 0 11.3 15.5L16 10.8" />
  </IconSvg>
);

/** An "@": a ring 7 round 9.9, 10, open at its foot on the right into a tail that turns up into a stem at 12.73, by a bowl 6 by 6.3. */
export const AtIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} viewBox="0 0 20 20" glyph="at" strokeWidth="1.25">
    <path d="M12.47 16.51A7 7 0 1 1 16.5 12.3c-.27.78-1.06 1.2-1.87 1.2a1.905 1.905 0 0 1-1.905-1.905V7.08" />
    <ellipse cx="9.74" cy="10.24" rx="2.99" ry="3.16" />
  </IconSvg>
);

/**
 * A handset in outline: its two ends turned to each other, each a rounded
 * square end joined by a step to the middle's straight run, and its back a
 * long bow from the lower end round to the upper.
 */
export const PhoneOutlineIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} viewBox="0 0 20 20" glyph="phone-outline" strokeWidth="1.25">
    <path d={"M6.17 3.57 8.77 6.62Q9.3 7.25 8.73 7.82L7.05 9.5 10.65 13.1 12.34 11.41Q12.9 10.85 13.51 11.37L16.54 13.94Q17 14.33 16.62 14.79L16.02 15.51"
      + "A3.32 3.32 0 0 1 13.12 16.7L12.96 16.69A10.94 10.94 0 0 1 3.23 7.22A3.255 3.255 0 0 1 4.37 4.3L5.33 3.5Q5.79 3.12 6.17 3.57Z"} />
  </IconSvg>
);

/** A pin in outline: a round head 5.565 about 10, 8.315 drawn down to a point at 17.56, a ring 2.15 round 10, 8.48 in it. */
export const MapPinOutlineIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} viewBox="0 0 20 20" glyph="map-pin-outline" strokeWidth="1.25">
    <path d="M10 17.56 5.63 11.93C4.86 10.93 4.44 9.7 4.44 8.44V8.32A5.565 5.565 0 0 1 15.57 8.32V8.44C15.57 9.7 15.14 10.93 14.37 11.93Z" />
    <circle cx="10" cy="8.48" r="2.15" />
  </IconSvg>
);

/** "상세 답변": an arrow out to each side from a gap in the middle, each 7.15 long with its head 3.53 back. */
export const ArrowsApartHorizontalIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} viewBox="0 0 20 20" glyph="arrows-apart-horizontal" strokeWidth="1.25">
    <path d="M8.6 10H1.45M4.95 6.47 1.42 10l3.53 3.53" />
    <path d="M11.4 10h7.15M15.05 6.47 18.58 10l-3.53 3.53" />
  </IconSvg>
);

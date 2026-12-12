import {
  ArrowElbowDownRight as PhosphorArrowElbowDownRight,
  BracketsSquare as PhosphorBracketsSquare,
  Equals as PhosphorEquals,
  ArrowElbowUpRight as PhosphorArrowElbowUpRight,
  Question as PhosphorQuestion,
  QuestionMark as PhosphorQuestionMark,
  Warning as PhosphorWarning,
  WebhooksLogo as PhosphorWebhooksLogo,
} from "@phosphor-icons/react";
import { IconSvg, PhosphorIconSvg, type LeafenIconProps } from "./iconPrimitives";

// An automation's marks: "확인 표시" a question mark in a circle, an
// unfinished choice a filled warning triangle.

export const QuestionCircleIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorQuestion} />
);

// A variable whose formula gives a list, "[ ]", or a type that can't be told,
// a bare "?".
export const ListResultIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorBracketsSquare} />
);

export const QuestionMarkIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorQuestionMark} />
);

export const WarningFillIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg weight="fill" {...p} icon={PhosphorWarning} glyph="warning-fill" />
);

// The outlined triangle over the warning before a page is copied to another
// workspace.
export const WarningIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorWarning} glyph="warning" />
);

// "변수 정의" in the list of actions: an equals sign in a rounded square.
export const VariablesIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} viewBox="0 0 20 20" glyph="variables">
    <rect x="3" y="3" width="14" height="14" rx="3" strokeWidth="1.5" />
    <PhosphorIconSvg icon={PhosphorEquals} size="tiny" x="3" y="3" stroke="none" />
  </IconSvg>
);

// An action's "위에 작업 추가" and "아래에 작업 추가": arrows turning up and
// down into the right.
export const AddActionAboveIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorArrowElbowUpRight} />
);

export const AddActionBelowIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorArrowElbowDownRight} />
);

// An action card's fold: open, two arrows pressing into a bar ("접기"); folded, two arrows leaving a
// box open at the top and foot ("펼치기"). Drawn on the 20px grid, 1.25 lines.
export const FoldCardIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} glyph="fold-card" viewBox="0 0 20 20" line={1.25}>
    <path d="M10 1.75v4.9M7.5 4.15 10 6.65l2.5-2.5" />
    <rect x="3" y="8.75" width="14" height="2.5" rx="1.25" />
    <path d="M10 18.25v-4.9M7.5 15.85 10 13.35l2.5 2.5" />
  </IconSvg>
);

export const UnfoldCardIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} glyph="unfold-card" viewBox="0 0 20 20" line={1.25}>
    <path d="M10 6.7V1.9M7.5 4.4 10 1.9l2.5 2.5" />
    <path d="M10 13.3v4.8M7.5 15.6l2.5 2.5 2.5-2.5" />
    <path d="M8 6.75H4.5A1.5 1.5 0 0 0 3 8.25v3.5a1.5 1.5 0 0 0 1.5 1.5H8M12 6.75h3.5a1.5 1.5 0 0 1 1.5 1.5v3.5a1.5 1.5 0 0 1-1.5 1.5H12" />
  </IconSvg>
);

// A connection's webhooks, as the "웹훅" tab marks them: three joined points.
export const WebhookIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorWebhooksLogo} />
);

/**
 * Editing pages ("페이지 편집 위치"): a slim solid pencil leaning up to the end — its cap set off by a small gap,
 * its point at the lower start — over a line from under its point to the end (a page button's card: the body 1.8
 * thick, the line 1.25).
 */
export const PagesEditIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} viewBox="0 0 20 20" glyph="pages-edit">
    <g fill="currentColor" stroke="none">
      <rect x="2.27" y="9.61" width="11.19" height="1.82" transform="rotate(-45 7.865 10.515)" />
      <rect x="12.39" y="4.15" width="1.88" height="1.82" rx="0.7" transform="rotate(-45 13.325 5.055)" />
      <path d="M3.26 13.82 4.55 15.12 2.75 15.7Z" />
    </g>
    <path d="M7.4 15.25H17" strokeWidth="1.25" />
  </IconSvg>
);

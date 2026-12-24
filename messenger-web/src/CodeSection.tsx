// The sidebar's section of agents' code channels: each by how its work stands
// and its name — no "#" or lock, which its header has —, the latest first and
// the first five of them, the rest behind "N개 더 보기" (as its ⋮ says how many
// show). Its head has, on a hover, a menu that marks them all read and goes to
// every session there is, and its ⋮ makes a code channel and says how the
// section is arranged. How it is arranged is kept with the reader's
// preferences; whether the rest show, on this device.
import { useState, type ReactNode } from "react";
import { sidesOf } from "@leafen/shared-web/readingSides";

import type { Channel, FrameProps } from "./Frame";
import * as I from "./icons";
import { keep, useKept } from "./kept";
import { broadcast } from "./liveBus";
import { setMyPref, useMyPref } from "./myPrefs";
import { SectionHead } from "./SectionHead";
import { arrange, folded, type SectionItem } from "./Sections";
import { Catch } from "./Under";
import type { SectionFilter, SectionSort } from "./useSections";

// How many rows it shows before the rest are asked for: "" is five.
const most = (rows: string) => (rows === "all" ? Infinity : Number(rows) || 5);

const ALL_SHOWN = "code-section-all";

/** How the section is arranged and folded, as the reader left it. */
export function useCodeSection() {
  const sort = (useMyPref("code_section_sort") || "recent") as SectionSort;
  const filter = (useMyPref("code_section_filter") || "active") as SectionFilter;
  const rows = useMyPref("code_section_rows");
  const collapsed = useMyPref("code_section_folded") === "true";
  return { sort, filter, rows, collapsed, fold: (on: boolean) => void setMyPref("code_section_folded", on ? "true" : "") };
}

export function CodeSection(props: {
  t: FrameProps["t"];
  language: string;
  channels: Channel[];
  item: (channel: Channel) => SectionItem;
  // Whether words are searched for (every match shows), and rows are ticked in bulk.
  wanted: boolean;
  bulk: boolean;
  onFold: (all: boolean, collapsed: boolean, one: () => void) => void;
  onNewSection?: () => void;
  onReadTo?: (id: string) => void;
}) {
  const { t, wanted } = props;
  const section = useCodeSection();
  const everyone = useKept(ALL_SHOWN) === "true";
  const items = arrange(props.channels.map(props.item), section.sort, wanted ? "all" : section.filter, props.language);
  if (items.length === 0) return null;
  const collapsed = section.collapsed && !wanted;
  // Folded, the open one alone; else the first of them, the open one in the last's place where it stands further on.
  const limit = most(section.rows);
  const far = items.findIndex((one) => one.open) >= limit;
  const first = wanted || everyone ? items : items.filter((one, at) => at < (far ? limit - 1 : limit) || one.open);
  const shown = collapsed ? items.filter((one) => one.open) : first;
  const rest = items.filter((one) => !shown.includes(one));
  const unread = items.filter((one) => one.unread > 0);
  return (
    <>
      <SectionHead
        t={t}
        collapsed={collapsed}
        label={t("codeSection")}
        mark={<I.Code size={14} />}
        waiting={collapsed ? folded(rest) : undefined}
        onFold={(all) => props.onFold(all, section.collapsed, () => section.fold(!section.collapsed))}
        more={<CodeMore t={t} onReadAll={unread.length > 0 && props.onReadTo ? () => unread.forEach((one) => props.onReadTo?.(one.key)) : undefined} />}
        does={props.onNewSection && {
          section: { sort: section.sort, filter: section.filter },
          lines: [{ line: "code-channel", word: "codeChannelMake", icon: I.Code, run: () => broadcast({ type: "open_code_new" }) }],
          rows: { value: section.rows, set: (rows) => void setMyPref("code_section_rows", rows) },
          onNewSection: props.onNewSection,
          onChange: (change) => {
            if (change.sort) void setMyPref("code_section_sort", change.sort === "recent" ? "" : change.sort);
            if (change.filter) void setMyPref("code_section_filter", change.filter === "active" ? "" : change.filter);
          },
        }}
      />
      {shown.map((one) => one.node)}
      {!collapsed && !wanted && !props.bulk && items.length > limit && (rest.length > 0 || everyone) && (
        <button type="button" className={`m-row m-row-rest${rest.some((one) => one.unread > 0 && !one.muted) ? " m-unread" : ""}`} role="treeitem" aria-level={2} tabIndex={-1}
          onClick={() => keep(ALL_SHOWN, everyone ? null : "true")}>
          <span className="m-row-name">{everyone ? t("codeSectionLess") : t("codeSectionRest", { count: rest.length })}</span>
        </button>
      )}
    </>
  );
}

/** Its head's list under a glass: marking them all read, and every session there is. */
function CodeMore({ t, onReadAll }: { t: FrameProps["t"]; onReadAll?: () => void }) {
  const [open, setOpen] = useState<{ top: number; start: number } | null>(null);
  const line = (icon: ReactNode, words: string, run: () => void) => (
    <button type="button" role="menuitem" className="m-hidden-row" onClick={() => (setOpen(null), run())}>
      <span className="m-hidden-mark">{icon}</span>
      <span className="m-hidden-name">{words}</span>
    </button>
  );
  return (
    <>
      <button type="button" className="m-icon-button" tabIndex={-1} aria-label={t("codeSectionMore")} title={t("codeSectionMore")} aria-haspopup="menu" aria-expanded={Boolean(open)}
        onClick={(event) => {
          const at = event.currentTarget.getBoundingClientRect();
          setOpen(open ? null : { top: at.top + 4, start: sidesOf(at).end + 8 });
        }}>
        <I.ListSearch size={16} />
      </button>
      {open && (
        <>
          <Catch onClose={() => setOpen(null)} />
          <div className="m-menu m-hidden-menu" role="menu" style={{ position: "fixed", top: open.top, insetInlineStart: Math.min(open.start, window.innerWidth - 308) }}>
            {onReadAll && line(<I.CheckBox size={16} />, t("sectionMarkRead"), onReadAll)}
            {onReadAll && <div className="m-menu-line" role="separator" />}
            <div className="m-menu-group">{t("codeSectionMore")}</div>
            {line(<I.Code size={16} />, t("codeSectionAll"), () => broadcast({ type: "open_sessions", kind: "code" }))}
          </div>
        </>
      )}
    </>
  );
}

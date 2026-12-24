// A sidebar section's head: its mark (its fold on a hover) and name folding it
// — with ⌥, every section —, what waits under it folded, and on a hover its "+"
// (the channels' and direct messages'), "더 많은 대화" (one of the reader's
// own, folded) and ⋮ — its menu: whole under its ⋮, and at the pointer (a
// right-click on the head) with what manages the section behind one row and
// what it hides folded. The head is one of the sidebar tree's items
// (SidebarTree.tsx): ← folds it, → unfolds it, Enter does either.
import { useState, type ReactNode } from "react";
import { sidesOf } from "@leafen/shared-web/readingSides";

import * as I from "./icons";
import { HiddenLines, MoreConversations, type HiddenRow } from "./SectionHidden";
import { FILTER_WORD, FILTERS, SORTS } from "./Sections";
import { MenuParts } from "./MenuParts";
import type { MenuLine } from "./menuOrder";
import { useDropTarget } from "./sidebarDrag";
import { Submenu, SubmenuRow } from "./Submenu";
import { AtPointer, Below } from "./Under";
import "./sharedSection.css";
import type { Section, SectionChange, SectionFilter, SectionSort } from "./useSections";
import type { Word, Words } from "./words";

/** A line of a section's own: making a channel, browsing the apps… (dots: under its ⋮ alone). */
export type SectionLine = { line: MenuLine; word: Word; icon: typeof I.Hash; run?: () => void; dots?: boolean };

/** What a section's menu does. */
export type SectionDoes = {
  // How it is arranged: the reader's section's, or the temporary channels'.
  section: Pick<Section, "sort" | "filter">;
  lines: SectionLine[];
  onNewSection: () => void;
  onRename?: () => void;
  onManage?: () => void;
  // Mutes every conversation in it, or unmutes them when all are.
  muted?: boolean;
  onMute?: () => void;
  onChange: (change: SectionChange) => void;
  // How many rows show before the rest are asked for (a code channels' section's): "" is five.
  rows?: { value: string; set: (rows: string) => void };
  onDelete?: () => void;
  // Sharing it with people, and copying its link.
  onShare?: () => void;
  onCopyLink?: () => void;
  // The temporary channels' section: leaving every one of them.
  onLeaveAll?: () => void;
};

// How a section sorts, in the menu's short words.
const SORT_SHORT: Record<SectionSort, Word> = { alphabetical: "sectionSortAZ", recent: "sectionSortRecency", priority: "sort_priority" };

export function SectionHead(props: {
  t: Words;
  collapsed: boolean;
  label: string;
  mark: ReactNode;
  does?: SectionDoes;
  onFold: (all: boolean) => void;
  onDrop?: (id: string) => void;
  waiting?: { bold: boolean; count: number };
  // The channels' "+" (making one) and the direct messages' (writing one).
  plus?: { label: string; run: () => void };
  // What one of the reader's own hides folded ("더 많은 대화"); none while open.
  hidden?: HiddenRow[];
  // What a section has in that button's place, its own.
  more?: ReactNode;
}) {
  const { t, label, does } = props;
  // A row dragged here (sidebarDrag.ts) is moved into the section.
  const dropRef = useDropTarget(props.onDrop);
  // Where the menu opens: under the ⋮, over the page (the sidebar's list
  // scrolls and would cut it), or at the pointer.
  const [open, setOpen] = useState<{ top: number; start: number } | null>(null);
  const [asked, setAsked] = useState<{ x: number; y: number } | null>(null);
  const waiting = props.collapsed ? props.waiting : undefined;
  return (
    <div
      className={`m-section${waiting?.bold ? " m-unread" : ""}`}
      role="treeitem"
      aria-level={1}
      aria-expanded={!props.collapsed}
      aria-label={label}
      tabIndex={-1}
      onKeyDown={(event) => {
        if (event.target !== event.currentTarget || (event.key !== "Enter" && event.key !== " ")) return;
        event.preventDefault();
        props.onFold(event.altKey);
      }}
      onContextMenu={(event) => {
        // What opened from it draws over the page, yet its presses come here too.
        if (!does || !event.currentTarget.contains(event.target as Node)) return;
        event.preventDefault();
        if (!asked && !open) setAsked({ x: event.clientX, y: event.clientY });
      }}
      ref={dropRef}
    >
      <button type="button" className="m-section-head" tabIndex={-1} aria-hidden onClick={(event) => props.onFold(event.altKey)}>
        <span className="m-section-glyph">
          <span className="m-section-mark">{props.mark}</span>
          <span className="m-section-fold">{props.collapsed ? <I.CaretRight size={14} /> : <I.Caret size={14} />}</span>
        </span>
        <span className="m-section-label">{label}</span>
      </button>
      {Boolean(waiting?.count) && <span className="m-badge">{waiting?.count}</span>}
      {does && (
        <span className={`m-section-tools m-menu-holder${open ? " m-open" : ""}`}>
          {props.plus && (
            <button type="button" className="m-icon-button" tabIndex={-1} aria-label={props.plus.label} title={props.plus.label} onClick={props.plus.run}>
              <I.Plus size={16} />
            </button>
          )}
          {props.hidden && <MoreConversations t={t} rows={props.hidden} />}
          {props.more}
          <button
            type="button"
            className="m-icon-button"
            tabIndex={-1}
            aria-label={t("moreActions")}
            aria-expanded={Boolean(open)}
            onClick={(event) => {
              const at = event.currentTarget.getBoundingClientRect();
              setOpen(open ? null : { top: at.bottom + 4, start: sidesOf(at).start });
            }}
          >
            <I.Kebab size={14} />
          </button>
          {open && (
            <Below at={open} label={label} className="m-section-menu" onClose={() => setOpen(null)}>
              <SectionMenu t={t} label={label} does={does} close={() => setOpen(null)} />
            </Below>
          )}
        </span>
      )}
      {does && asked && (
        <AtPointer at={asked} label={label} className="m-section-menu" onClose={() => setAsked(null)}>
          <SectionMenu t={t} label={label} does={does} folded close={() => setAsked(null)} />
          {props.hidden && props.hidden.length > 0 && <div className="m-menu-line" role="separator" />}
          <HiddenLines t={t} rows={props.hidden ?? []} close={() => setAsked(null)} />
        </AtPointer>
      )}
    </div>
  );
}

/** A section's menu — folded, its own lines alone under its name, all the
 * rest behind "섹션 관리". */
function SectionMenu({ t, label, does, folded, close }: { t: Words; label: string; does: SectionDoes; folded?: boolean; close: () => void }) {
  const { section } = does;
  const [sub, setSub] = useState<"filter" | "sort" | "rows" | "share" | null>(null);
  const [managing, setManaging] = useState(false);
  const item = (word: ReactNode, run?: () => void, Icon?: typeof I.Hash, danger = false) => (
    <button type="button" role="menuitem" className={danger ? "m-danger-link" : undefined} onClick={() => (close(), run?.())}>
      {Icon && <Icon size={18} />}
      <span>{word}</span>
    </button>
  );
  const arranged = (which: "filter" | "sort") => (
    <SubmenuRow open={sub === which} onOpen={() => setSub(which)} onClose={() => setSub(null)}
      row={<><span>{t(which === "filter" ? "sectionFilter" : "sectionSort")}</span><span className="m-menu-value">{t(which === "filter" ? FILTER_WORD[section.filter] : SORT_SHORT[section.sort])}</span><I.CaretRight size={12} /></>}>
        <Submenu>
          {(which === "filter" ? FILTERS : SORTS).map((value) => {
            const chosen = which === "filter" ? section.filter === value : section.sort === value;
            return (
              <button
                key={value}
                type="button"
                role="menuitemradio"
                aria-checked={chosen}
                onClick={() => {
                  close();
                  does.onChange(which === "filter" ? { filter: value as SectionFilter } : { sort: value as SectionSort });
                }}
              >
                <span className="m-menu-check">{chosen && <I.Check size={14} />}</span>
                <span>{t(which === "filter" ? FILTER_WORD[value as SectionFilter] : SORT_SHORT[value as SectionSort])}</span>
              </button>
            );
          })}
        </Submenu>
    </SubmenuRow>
  );
  const { rows } = does;
  const rowsWord = (value: string) => (value === "all" ? t("filter_all") : t("codeRowsShown", { count: Number(value) || 5 }));
  const choice = (word: Word, help: Word, Icon: typeof I.Hash, run: () => void) => (
    <button type="button" role="menuitem" className="m-share-choice" onClick={() => (close(), run())}>
      <Icon size={18} />
      <span><span>{t(word)}</span><small>{t(help)}</small></span>
    </button>
  );
  const { onShare, onCopyLink } = does;
  const own = {
    share: onShare && onCopyLink && (
      <SubmenuRow open={sub === "share"} onOpen={() => setSub("share")} onClose={() => setSub(null)} row={<><I.Forward size={18} /><span>{t("share")}</span><span className="m-menu-value" /><I.CaretRight size={12} /></>}>
        <Submenu className="m-share-choices">
          {choice("sectionShareDirect", "sectionShareDirectHelp", I.Forward, onShare)}
          {choice("sectionCopyLink", "sectionCopyLinkHelp", I.LinkIcon, onCopyLink)}
        </Submenu>
      </SubmenuRow>
    ),
    ...Object.fromEntries(does.lines.filter((one) => !folded || !one.dots).map((one) => [one.line, item(t(one.word), one.run, one.icon)])),
  };
  const rest = {
    filter: arranged("filter"),
    sort: arranged("sort"),
    rows: rows && (
      <SubmenuRow open={sub === "rows"} onOpen={() => setSub("rows")} onClose={() => setSub(null)}
        row={<><span>{t("codeRows")}</span><span className="m-menu-value">{rowsWord(rows.value)}</span><I.CaretRight size={12} /></>}>
        <Submenu>
          {["", "10", "all"].map((value) => (
            <button key={value} type="button" role="menuitemradio" aria-checked={rows.value === value} onClick={() => (close(), rows.set(value))}>
              <span className="m-menu-check">{rows.value === value && <I.Check size={14} />}</span>
              <span>{rowsWord(value)}</span>
            </button>
          ))}
        </Submenu>
      </SubmenuRow>
    ),
    manage: does.onManage && item(t("sectionConversations"), does.onManage),
    rename: does.onRename && item(t("sectionRename"), does.onRename),
    "new-section": item(t("sectionNew"), does.onNewSection),
    mute: does.onMute && item(t(does.muted ? "sectionUnmuteAll" : "sectionMuteAll"), does.onMute),
    leave: does.onLeaveAll && item(t("leaveAllTemporary"), does.onLeaveAll, undefined, true),
    delete: does.onDelete && item(t("sectionDelete"), does.onDelete, undefined, true),
  };
  if (!folded) return <MenuParts t={t} menu="section" rows={{ ...own, ...rest }} />;
  return (
    <>
      <div className="m-menu-group">{label}</div>
      <MenuParts t={t} menu="section" rows={own} />
      <SubmenuRow open={managing} onOpen={() => setManaging(true)} onClose={() => setManaging(false)} row={<><span>{t("sectionManage")}</span><span className="m-menu-value" /><I.CaretRight size={12} /></>}>
        <Submenu className="m-section-menu"><MenuParts t={t} menu="section" rows={rest} /></Submenu>
      </SubmenuRow>
    </>
  );
}

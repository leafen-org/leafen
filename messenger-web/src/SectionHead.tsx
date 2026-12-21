// A sidebar section's head, as Slack's: its mark (its fold on a hover) and
// name folding it — with ⌥, every section —, what waits under it folded, and
// its menu: whole under its ⋮, and at the pointer (a right-click on the
// head) with what manages the section behind one row.
import { useState, type ReactNode } from "react";

import * as I from "./icons";
import { DRAGGED, FILTER_WORD, FILTERS, SORTS } from "./Sections";
import { Submenu, SubmenuRow } from "./Submenu";
import { AtPointer } from "./Under";
import type { Section, SectionChange, SectionFilter, SectionSort } from "./useSections";
import type { Word, Words } from "./words";

/** A line of a section's own: making a channel, browsing the apps… (dots: under its ⋮ alone). */
export type SectionLine = { word: Word; icon: typeof I.Hash; run?: () => void; dots?: boolean };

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
  onDelete?: () => void;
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
}) {
  const { t, label, does } = props;
  const [over, setOver] = useState(false);
  // Where the menu opens: under the ⋮, over the page (the sidebar's list
  // scrolls and would cut it), or at the pointer.
  const [open, setOpen] = useState<{ top: number; left: number } | null>(null);
  const [asked, setAsked] = useState<{ x: number; y: number } | null>(null);
  const waiting = props.collapsed ? props.waiting : undefined;
  return (
    <div
      className={`m-section${over ? " m-drop-over" : ""}${waiting?.bold ? " m-unread" : ""}`}
      onContextMenu={(event) => {
        // What opened from it draws over the page, yet its presses come here too.
        if (!does || !event.currentTarget.contains(event.target as Node)) return;
        event.preventDefault();
        if (!asked && !open) setAsked({ x: event.clientX, y: event.clientY });
      }}
      onDragOver={(event) => {
        if (!props.onDrop || !event.dataTransfer.types.includes(DRAGGED)) return;
        event.preventDefault();
        setOver(true);
      }}
      onDragLeave={() => setOver(false)}
      onDrop={(event) => {
        setOver(false);
        const id = event.dataTransfer.getData(DRAGGED);
        if (id && props.onDrop) props.onDrop(id);
      }}
    >
      <button type="button" className="m-section-head" aria-expanded={!props.collapsed} onClick={(event) => props.onFold(event.altKey)}>
        <span className="m-section-glyph">
          <span className="m-section-mark">{props.mark}</span>
          <span className="m-section-fold">{props.collapsed ? <I.CaretRight size={14} /> : <I.Caret size={14} />}</span>
        </span>
        <span className="m-section-label">{label}</span>
      </button>
      {Boolean(waiting?.count) && <span className="m-badge">{waiting?.count}</span>}
      {does && (
        <span className={`m-section-tools m-menu-holder${open ? " m-open" : ""}`}>
          <button
            type="button"
            className="m-icon-button"
            aria-label={t("moreActions")}
            aria-expanded={Boolean(open)}
            onClick={(event) => {
              const at = event.currentTarget.getBoundingClientRect();
              setOpen(open ? null : { top: Math.min(at.bottom + 4, window.innerHeight - 440), left: at.left });
            }}
          >
            <I.Kebab size={14} />
          </button>
          {open && (
            <>
              <div className="m-menu-catch" role="presentation" onClick={() => setOpen(null)} />
              <div className="m-menu m-section-menu" role="menu" style={{ position: "fixed", top: Math.max(8, open.top), left: open.left }}>
                <SectionMenu t={t} label={label} does={does} close={() => setOpen(null)} />
              </div>
            </>
          )}
        </span>
      )}
      {does && asked && (
        <AtPointer at={asked} label={label} className="m-section-menu" onClose={() => setAsked(null)}>
          <SectionMenu t={t} label={label} does={does} folded close={() => setAsked(null)} />
        </AtPointer>
      )}
    </div>
  );
}

/** A section's menu: its own lines, then managing sections, its filter and
 * sort as submenus, hearing of it, and for one of the reader's own, deleting
 * (for the temporary channels', leaving them all) — folded, all after its
 * own lines behind "섹션 관리". */
function SectionMenu({ t, label, does, folded, close }: { t: Words; label: string; does: SectionDoes; folded?: boolean; close: () => void }) {
  const { section } = does;
  const [sub, setSub] = useState<"filter" | "sort" | null>(null);
  const [managing, setManaging] = useState(false);
  const item = (word: ReactNode, run?: () => void, Icon?: typeof I.Hash, danger = false) => (
    <button type="button" role="menuitem" className={danger ? "m-danger-link" : undefined} onClick={() => (close(), run?.())}>
      {Icon && <Icon size={18} />}
      <span>{word}</span>
    </button>
  );
  const line = <div className="m-menu-line" role="separator" />;
  const lines = does.lines.filter((one) => !folded || !one.dots);
  const rest = (
    <>
      {does.onRename && item(t("sectionRename"), does.onRename)}
      {item(t("sectionNew"), does.onNewSection)}
      {does.onManage && item(t("sectionConversations"), does.onManage)}
      {line}
      <div className="m-menu-group">{t("sectionSettings")}</div>
      {(["filter", "sort"] as const).map((which) => (
        <SubmenuRow key={which} open={sub === which} onOpen={() => setSub(which)} onClose={() => setSub(null)}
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
      ))}
      {does.onMute && (
        <>
          {line}
          <div className="m-menu-group">{t("notifications")}</div>
          {item(t(does.muted ? "sectionUnmuteAll" : "sectionMuteAll"), does.onMute)}
        </>
      )}
      {does.onDelete && (
        <>
          {line}
          {item(t("sectionDelete"), does.onDelete, undefined, true)}
        </>
      )}
      {does.onLeaveAll && (
        <>
          {line}
          {item(t("leaveAllTemporary"), does.onLeaveAll, undefined, true)}
        </>
      )}
    </>
  );
  return (
    <>
      {(folded || lines.length > 0) && <div className="m-menu-group">{label}</div>}
      {lines.map((one) => <span key={one.word} className="m-section-line">{item(t(one.word), one.run, one.icon)}</span>)}
      {folded ? (
        <SubmenuRow open={managing} onOpen={() => setManaging(true)} onClose={() => setManaging(false)} row={<><span>{t("sectionManage")}</span><span className="m-menu-value" /><I.CaretRight size={12} /></>}>
          <Submenu className="m-section-menu">{rest}</Submenu>
        </SubmenuRow>
      ) : (
        <>
          {lines.length > 0 && line}
          <div className="m-menu-group">{t("sectionManage")}</div>
          {rest}
        </>
      )}
    </>
  );
}

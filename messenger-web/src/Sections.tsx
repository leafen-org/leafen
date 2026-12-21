// The sidebar's sections, as Slack's: how a section arranges its rows (its
// sort and filter; its head and menu are SectionHead.tsx's), the two steps of
// making one ("섹션 만들기" then "대화 추가"), the window deleting one asks
// with, and the notice with its undo. Sharing a section is left out.
import { useMemo, useState, type ReactNode } from "react";

import { nameOrder } from "./nameOrder";
import { Confirm } from "./Confirm";
import { EmojiFace } from "./EmojiFace";
import { EmojiPicker } from "./EmojiPicker";
import * as I from "./icons";
import type { Section, SectionFilter, SectionNotice, SectionSort } from "./useSections";
import { Avatar } from "./ui";
import type { Words } from "./words";
import { Under } from "./Under";

/** A sidebar row as a section arranges it. */
export type SectionItem = {
  key: string;
  name: string;
  unread: number;
  mentions: number;
  // Its newest message (unix seconds), for sorting by recent activity.
  latest: number;
  open: boolean;
  draft: boolean;
  direct: boolean;
  // Muted ("음소거 및 숨기기"): hidden unless open or calling on the reader,
  // and last in its section.
  muted?: boolean;
  // A private channel, and a person here now, for the reader who keeps them
  // apart or first.
  isPrivate?: boolean;
  online?: boolean;
  node: ReactNode;
};

// A conversation quiet this long leaves an "active" section (a guess at
// Slack's default filter: its length is not shown).
const QUIET_DAYS = 30;

/** A section's rows filtered and sorted as it says: active ones (or unread,
 * with mentions, all); alphabetical, by recent activity, or by priority
 * (mentions, then unread, then recent — a guess at Slack's). The open row
 * and one with a draft always stay. */
export function arrange(items: SectionItem[], sort: SectionSort, filter: SectionFilter, language: string, now = Date.now() / 1000): SectionItem[] {
  const kept = items.filter((item) => {
    if (item.muted && !item.open && item.mentions === 0) return false;
    if (item.open || item.draft || filter === "all") return true;
    if (filter === "unread") return item.unread > 0;
    if (filter === "mentions") return item.mentions > 0 || (item.direct && item.unread > 0);
    return item.unread > 0 || now - item.latest < QUIET_DAYS * 86400;
  });
  const order = nameOrder(language);
  const byName = (a: SectionItem, b: SectionItem) => order(a.name, b.name);
  const sorted =
    sort === "recent"
      ? kept.sort((a, b) => b.latest - a.latest || byName(a, b))
      : sort === "priority"
        ? kept.sort((a, b) => b.mentions - a.mentions || b.unread - a.unread || b.latest - a.latest || byName(a, b))
        : kept.sort(byName);
  return [...sorted.filter((item) => !item.muted), ...sorted.filter((item) => item.muted)];
}

export const SORTS: SectionSort[] = ["alphabetical", "recent", "priority"];
export const FILTERS: SectionFilter[] = ["active", "unread", "mentions", "all"];
export const SORT_WORD = { alphabetical: "sort_alphabetical", recent: "sort_recent", priority: "sort_priority" } as const;
export const FILTER_WORD = { active: "filter_active", unread: "filter_unread", mentions: "filter_mentions", all: "filter_all" } as const;

/** The drag's kind a sidebar row carries: its conversation's ID. */
export const DRAGGED = "application/x-leafen-conversation";

/** What a folded section's rows hold, said on its head as Slack's: its name
 * bold when one is unread, and how many call on the reader. */
export function folded(rows: SectionItem[]): { bold: boolean; count: number } {
  const waiting = rows.filter((item) => !item.muted);
  return { bold: waiting.some((item) => item.unread > 0), count: waiting.reduce((sum, item) => sum + (item.direct ? item.unread : item.mentions), 0) };
}

/** Making a section (step one of two: its name, its emoji, how it sorts)
 * or renaming one. */
export function SectionNameDialog(props: {
  t: Words;
  renaming?: Section;
  // A suggested section's name and emoji (the gear menu's).
  suggested?: { name?: string; emoji?: string; sort?: SectionSort };
  // A section of files: nothing to choose but its name and emoji.
  plain?: boolean;
  onClose: () => void;
  onDone: (name: string, emoji: string, sort: SectionSort) => void;
}) {
  const { t, renaming } = props;
  const [name, setName] = useState(renaming?.name ?? props.suggested?.name ?? "");
  const [emoji, setEmoji] = useState(renaming?.emoji ?? props.suggested?.emoji ?? "");
  const [sort, setSort] = useState<SectionSort>(renaming?.sort ?? props.suggested?.sort ?? "alphabetical");
  const [picking, setPicking] = useState(false);
  const ready = name.trim() !== "" && (!renaming || name.trim() !== renaming.name || emoji !== renaming.emoji);
  return (
    <div className="m-modal-back" role="presentation" onMouseDown={(event) => event.target === event.currentTarget && props.onClose()}>
      <form
        className="m-modal m-section-dialog"
        role="dialog"
        aria-label={renaming ? t("sectionRenameTitle") : t("sectionCreateTitle")}
        onSubmit={(event) => {
          event.preventDefault();
          if (ready) props.onDone(name.trim(), emoji, sort);
        }}
      >
        <div className="m-dialog-head">
          <h2>{renaming ? t("sectionRenameTitle") : t("sectionCreateTitle")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}>
            <I.Close size={20} />
          </button>
        </div>
        <label className="m-field-label" htmlFor="m-section-name">{t("sectionNameLabel")}</label>
        <div className="m-name-field m-section-name">
          <span className="m-menu-holder">
            <button type="button" className="m-icon-button" aria-label={t("emoji")} onClick={() => setPicking(!picking)}>
              {emoji ? <EmojiFace name={emoji} /> : <I.Smile size={18} />}
            </button>
            {picking && (
              <Under plain label={t("emoji")} onClose={() => setPicking(false)}>
                <EmojiPicker
                  t={t}
                  onPick={(picked) => {
                    setEmoji(picked);
                    setPicking(false);
                  }}
                  onClose={() => setPicking(false)}
                />
              </Under>
            )}
          </span>
          <input id="m-section-name" autoFocus value={name} maxLength={80} placeholder={t("sectionNamePlaceholder")} onChange={(event) => setName(event.target.value)} />
        </div>
        {!renaming && !props.plain && (
          <fieldset className="m-section-sort">
            <legend>{t("sectionSortBy")}</legend>
            {SORTS.map((value) => (
              <label key={value}>
                <input type="radio" name="m-section-sort" checked={sort === value} onChange={() => setSort(value)} />
                {t(SORT_WORD[value])}
                {value === "alphabetical" && <span className="m-dim"> {t("sectionMyDefault")}</span>}
                {value === "recent" && <span className="m-badge-soft">{t("sectionRecommended")}</span>}
              </label>
            ))}
          </fieldset>
        )}
        <div className="m-dialog-foot">
          {!renaming && !props.plain && <span className="m-dim">{t("stepOf", { step: 1, steps: 2 })}</span>}
          <button type="submit" className="m-green" disabled={!ready}>{t(renaming ? "save" : props.plain ? "create" : "sectionCreateNext")}</button>
        </div>
      </form>
    </div>
  );
}

/** A conversation the reader may put in a section. */
export type Pickable = { id: string; kind: "channel" | "group" | "person"; name: string; isPrivate?: boolean; count?: number };

/** Putting conversations in a section (step two of making one, or "대화
 * 관리"): a filter by name, all or channels or direct messages, the chosen
 * alone, every one with a box, how many are chosen. */
export function SectionConversationsDialog(props: {
  t: Words;
  section: Section;
  items: Pickable[];
  step?: boolean;
  // Chosen as it opens, in step two (the conversation it was made to move).
  chosen?: string[];
  onClose: () => void;
  onDone: (ids: string[]) => void;
}) {
  const { t } = props;
  const [query, setQuery] = useState("");
  const [kind, setKind] = useState<"all" | "channels" | "direct">("all");
  const [chosenOnly, setChosenOnly] = useState(false);
  const [chosen, setChosen] = useState<Set<string>>(() => new Set(props.step ? (props.chosen ?? []) : props.section.ids));
  const [kinds, setKinds] = useState(false);
  // What was chosen as it opened stands first, as Slack's.
  const first = useMemo(() => new Set(chosen), []);
  const items = useMemo(() => [...props.items.filter((item) => first.has(item.id)), ...props.items.filter((item) => !first.has(item.id))], [props.items]);
  const shown = useMemo(() => {
    const wanted = query.trim().toLowerCase();
    return items.filter(
      (item) =>
        (!wanted || item.name.toLowerCase().includes(wanted)) &&
        (kind === "all" || (kind === "channels") === (item.kind === "channel")) &&
        (!chosenOnly || chosen.has(item.id)),
    );
  }, [items, query, kind, chosenOnly, chosen]);
  const toggle = (id: string) => setChosen((now) => {
    const next = new Set(now);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    return next;
  });
  const all = shown.length > 0 && shown.every((item) => chosen.has(item.id));
  return (
    <div className="m-modal-back" role="presentation" onMouseDown={(event) => event.target === event.currentTarget && props.onClose()}>
      <div className="m-modal m-section-dialog m-section-pick" role="dialog" aria-label={t("sectionAddTitle")}>
        <div className="m-dialog-head">
          <div>
            <h2>{t("sectionAddTitle")}</h2>
            <div className="m-dim">{props.section.name}</div>
          </div>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}>
            <I.Close size={20} />
          </button>
        </div>
        <div className="m-name-field">
          <I.Search size={16} />
          <input autoFocus value={query} placeholder={t("sectionFilterByName")} onChange={(event) => setQuery(event.target.value)} />
        </div>
        <div className="m-section-pick-tools">
          <span className="m-menu-holder">
            <button type="button" className="m-outline" aria-expanded={kinds} onClick={() => setKinds(!kinds)}>
              {t(kind === "all" ? "pickAll" : kind === "channels" ? "pickChannels" : "pickDirect")} <I.Caret size={12} />
            </button>
            {kinds && (
              <>
                <div className="m-menu-catch" role="presentation" onClick={() => setKinds(false)} />
                <div className="m-menu m-move-menu" role="menu">
                  {(["all", "channels", "direct"] as const).map((value) => (
                    <button key={value} type="button" role="menuitemradio" aria-checked={kind === value} onClick={() => (setKind(value), setKinds(false))}>
                      <span className="m-menu-check">{kind === value && <I.Check size={14} />}</span>
                      <span>{t(value === "all" ? "pickAll" : value === "channels" ? "pickChannels" : "pickDirect")}</span>
                    </button>
                  ))}
                </div>
              </>
            )}
          </span>
          <button type="button" className={`m-outline${chosenOnly ? " m-pressed" : ""}`} aria-pressed={chosenOnly} onClick={() => setChosenOnly(!chosenOnly)}>
            {t("pickChosenOnly")}
          </button>
        </div>
        <div className="m-section-pick-list">
          <label className="m-section-pick-all">
            <input
              type="checkbox"
              checked={all}
              onChange={() => setChosen((now) => {
                const next = new Set(now);
                for (const item of shown) {
                  if (all) next.delete(item.id);
                  else next.add(item.id);
                }
                return next;
              })}
            />
            {t("pickEvery")}
            <span className="m-dim">{t("pickedCount", { count: chosen.size })}</span>
          </label>
          {shown.map((item) => (
            <label key={item.id} className="m-section-pick-row">
              <input type="checkbox" checked={chosen.has(item.id)} onChange={() => toggle(item.id)} />
              {item.kind === "channel" ? (
                item.isPrivate ? <I.Lock size={15} /> : <I.Hash size={15} />
              ) : item.kind === "group" ? (
                <span className="m-group-avatar">{item.count}</span>
              ) : (
                <Avatar name={item.name} size={20} />
              )}
              <strong>{item.name}</strong>
            </label>
          ))}
        </div>
        <div className="m-dialog-foot">
          {props.step && <span className="m-dim">{t("stepOf", { step: 2, steps: 2 })}</span>}
          {props.step && <button type="button" className="m-outline" onClick={props.onClose}>{t("skipStep")}</button>}
          <button type="button" className="m-green" onClick={() => props.onDone([...chosen])}>{t("sectionAddButton")}</button>
        </div>
      </div>
    </div>
  );
}

/** Deleting one of the reader's sections, asked first in Slack's words. */
export function SectionDeleteDialog(props: { t: Words; section: Section; onClose: () => void; onYes: () => void }) {
  const { t } = props;
  const [before, after] = t("sectionDeleteHelp", { name: "\u0000" }).split("\u0000");
  return (
    <Confirm t={t} title={t("sectionDeleteTitle")} yes={t("sectionDeleteYes")} danger onClose={props.onClose} onYes={props.onYes}>
      <div className="m-confirm-body">
        <p>
          {before}
          <strong>{props.section.name}</strong>
          {after}
        </p>
        <ul>
          <li>{t("channels")}</li>
          <li>{t("directMessages")}</li>
        </ul>
        <p>{t("sectionDeleteCalm")}</p>
      </div>
    </Confirm>
  );
}

/** A section's notice ("… moved to …", "Deleted …") and its undo. */
export function SectionNoticeBar(props: { t: Words; notice: SectionNotice }) {
  return (
    <div className="m-section-notice" role="status">
      <span>
        {props.notice.title && <strong className="m-section-notice-title">{props.notice.title}</strong>}
        {props.notice.text}
      </span>
      {props.notice.undo && (
        <button type="button" className="m-marker-link" onClick={props.notice.undo}>
          {props.t("undo")}
        </button>
      )}
    </div>
  );
}

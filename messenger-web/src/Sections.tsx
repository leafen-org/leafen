// The sidebar's sections: how a section arranges its rows (its sort and filter;
// its head and menu are SectionHead.tsx's), the two steps of making one ("섹션
// 만들기" then "대화 추가"), the window deleting one asks with, and the notice
// with its undo. Sharing one, and taking one shared, are SectionSharing.tsx's.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";

import { nameOrder } from "./nameOrder";
import { Confirm } from "./Confirm";
import { EmojiFace } from "./EmojiFace";
import { EmojiName } from "./EmojiName";
import "./sharedSection.css";
import * as I from "./icons";
import type { Section, SectionFilter, SectionSort } from "./useSections";
import { Avatar } from "./ui";
import type { Words } from "./words";
import { sectionWordsOf } from "./SectionNotice";

/** A sidebar row as a section arranges it. */
export type SectionItem = {
  key: string;
  name: string;
  unread: number;
  mentions: number;
  // What its row's badge counts.
  badge: number;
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
  // Its mark and opening it, as a folded section's "더 많은 대화" lists it.
  mark?: ReactNode;
  go?: () => void;
};

// A conversation quiet this long leaves an "active" section.
const QUIET_DAYS = 30;

/** A section's rows filtered and sorted as it says: active ones (or unread,
 * with mentions, all); alphabetical, by recent activity, or by priority
 * (mentions, then unread, then recent). The open row and one with a draft always stay. */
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

/** What a folded section's rows hold, said on its head: its name bold when one is unread, and how
 * many call on the reader. */
export function folded(rows: SectionItem[]): { bold: boolean; count: number } {
  const waiting = rows.filter((item) => !item.muted);
  return { bold: waiting.some((item) => item.unread > 0), count: waiting.reduce((sum, item) => sum + item.badge, 0) };
}

/** Making a section (step one of two: its name, its emoji, how it sorts),
 * taking one shared with the reader (taking), or renaming one: the name's field ringed as it is typed in, Enter in it doing nothing — the
 * window's button does it. Making one, the button is pressed with no name too, and says the name is
 * wanted (the field red, the button grey till something is typed); renaming, the field empties at
 * its ⊗ and Save waits for a change, beside Cancel. */
export function SectionNameDialog(props: {
  t: Words;
  renaming?: Section;
  // A suggested section's name and emoji (the gear menu's).
  suggested?: { name?: string; emoji?: string; sort?: SectionSort };
  // A section of files: nothing to choose but its name and emoji.
  plain?: boolean;
  // One shared with the reader, added to their own: the window's title, whether they have one of a
  // name already, and adding it as it is, beside looking over its conversations first (onDone).
  taking?: { title: string; taken: (name: string) => boolean; onAdd: (name: string, emoji: string, sort: SectionSort) => void };
  onClose: () => void;
  onDone: (name: string, emoji: string, sort: SectionSort) => void;
}) {
  const { t, renaming, taking } = props;
  const [name, setName] = useState(renaming?.name ?? props.suggested?.name ?? "");
  const [emoji, setEmoji] = useState(renaming?.emoji ?? props.suggested?.emoji ?? "");
  const [sort, setSort] = useState<SectionSort>(renaming?.sort ?? props.suggested?.sort ?? "alphabetical");
  const [wanting, setWanting] = useState(false);
  const changed = name.trim() !== "" && (!renaming || name.trim() !== renaming.name || emoji !== renaming.emoji);
  const done = () => {
    if (changed) props.onDone(name.trim(), emoji, sort);
    else if (!renaming) setWanting(true);
  };
  const clashes = Boolean(taking?.taken(name.trim()));
  const title = taking ? taking.title : renaming ? t("sectionRenameTitle") : t("sectionCreateTitle");
  return (
    <div className="m-modal-back" role="presentation" onMouseDown={(event) => event.target === event.currentTarget && props.onClose()}>
      <div className={`m-modal m-section-dialog${renaming ? " m-section-rename" : ""}`} role="dialog" aria-label={title}>
        <div className="m-dialog-head">
          <h2>{title}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}>
            <I.Close size={20} />
          </button>
        </div>
        {!renaming && <label className="m-field-label" htmlFor="m-section-name">{t("sectionNameLabel")}</label>}
        <EmojiName t={t} id="m-section-name" label={t("sectionNameLabel")} placeholder={t("sectionNamePlaceholder")} name={name} emoji={emoji} wanting={wanting || clashes} clears={Boolean(renaming)}
          onName={(typed) => (setName(typed), setWanting(false))} onEmoji={setEmoji} />
        {(wanting || clashes) && <p className="m-field-error">{t(clashes ? "sectionNameTaken" : "sectionNameRequired")}</p>}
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
          {renaming && <button type="button" className="m-outline" onClick={props.onClose}>{t("cancel")}</button>}
          {taking && <button type="button" className="m-outline" disabled={!changed || clashes} onClick={() => taking.onAdd(name.trim(), emoji, sort)}>{t("sharedSectionToHome")}</button>}
          <button type="button" className="m-green" disabled={taking ? !changed || clashes : renaming ? !changed : false} aria-disabled={wanting || undefined} onClick={done}>
            {t(taking ? "sharedSectionReview" : renaming ? "save" : props.plain ? "create" : "sectionCreateNext")}
          </button>
        </div>
      </div>
    </div>
  );
}

/** A conversation the reader may put in a section. */
export type Pickable = { id: string; kind: "channel" | "group" | "person"; name: string; isPrivate?: boolean; count?: number };

/** Those a shared section holds that its reader isn't told of: how many it lets them into, and how many not. */
export type Unnamed = { invited: number; closed: number; onBack: () => void };

/** Putting conversations in a section (step two of making one, or "대화
 * 관리"): a filter by name, all or channels or direct messages, the chosen
 * alone, every one with a box and the section it is in now, how many are
 * chosen. Looking over one shared with the reader (review), all it holds is
 * chosen, those they aren't told of on a line of their own that stays so. */
export function SectionConversationsDialog(props: {
  t: Words;
  section: Section;
  items: Pickable[];
  step?: boolean;
  // Chosen as it opens, in step two (the conversation it was made to move).
  chosen?: string[];
  // The reader's own sections, which say where each is.
  sections?: Section[];
  review?: Unnamed;
  onClose: () => void;
  onDone: (ids: string[]) => void;
}) {
  const { t, review } = props;
  const [query, setQuery] = useState("");
  const [kind, setKind] = useState<"all" | "channels" | "direct">("all");
  const [chosenOnly, setChosenOnly] = useState(Boolean(review));
  const [chosen, setChosen] = useState<Set<string>>(() => new Set(props.step ? (props.chosen ?? []) : props.section.ids));
  const [kinds, setKinds] = useState(false);
  // What was chosen as it opened stands first.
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
  // Some of them chosen, not all: "모두 선택" shows a dash.
  const every = useRef<HTMLInputElement>(null);
  const some = !all && shown.some((item) => chosen.has(item.id));
  useEffect(() => void (every.current && (every.current.indeterminate = some)), [some]);
  const title = t(review ? "sharedSectionReview" : props.step ? "sectionAddTitle" : "sectionConversations");
  const whereOf = (id: string) => props.sections?.find((one) => (one.type === "standard" || one.type === "stars") && one.ids.includes(id));
  const where = (id: string) => {
    const place = whereOf(id);
    if (!place) return null;
    return <span className="m-section-pick-where">{place.emoji ? <EmojiFace name={place.emoji} /> : place.type === "stars" ? <I.Star size={14} /> : <I.BulletList size={14} />}{place.name || t("starredSection")}</span>;
  };
  return (
    <div className="m-modal-back" role="presentation" onMouseDown={(event) => event.target === event.currentTarget && props.onClose()}>
      <div className="m-modal m-section-dialog m-section-pick" role="dialog" aria-label={title}>
        <div className="m-dialog-head">
          <div>
            <h2>{title}</h2>
            <div className="m-dim">{props.section.name}</div>
          </div>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}>
            <I.Close size={20} />
          </button>
        </div>
        <div className="m-name-field m-section-find">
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
              ref={every}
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
            <span className="m-dim">{t("pickedCount", { count: chosen.size + (review?.invited ?? 0) })}</span>
          </label>
          {review && review.invited > 0 && (
            <div className="m-section-pick-row m-off" title={t("sharedSectionLater")}>
              <input type="checkbox" checked disabled readOnly aria-label={t("sharedSectionInvited", { count: review.invited })} />
              <I.Lock size={15} />
              <strong>{t("sharedSectionInvited", { count: review.invited })}</strong>
              <I.Warning size={15} label={t("sharedSectionLater")} />
            </div>
          )}
          {review && review.closed > 0 && (
            <div className="m-section-pick-row m-off" title={t("sharedSectionNeedsInvite")}>
              <input type="checkbox" checked={false} disabled readOnly aria-label={t("sharedSectionClosed", { count: review.closed })} />
              <I.Lock size={15} />
              <strong>{t("sharedSectionClosed", { count: review.closed })}</strong>
              <I.Info size={15} label={t("sharedSectionNeedsInvite")} />
            </div>
          )}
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
              {where(item.id)}
            </label>
          ))}
        </div>
        <div className="m-dialog-foot">
          {(props.step || review) && <span className="m-dim">{t("stepOf", { step: 2, steps: 2 })}</span>}
          <button type="button" className="m-outline" onClick={review ? review.onBack : props.onClose}>{t(review ? "stepBack" : props.step ? "skipStep" : "cancel")}</button>
          <button type="button" className="m-green" disabled={Boolean(review) && chosen.size + review!.invited === 0} onClick={() => props.onDone([...chosen])}>
            {t(review ? "sharedSectionToHome" : props.step ? "sectionAddButton" : "sectionUpdate")}
          </button>
        </div>
      </div>
    </div>
  );
}

/** Deleting one of the reader's sections, asked first. */
export function SectionDeleteDialog(props: { t: Words; section: Section; onClose: () => void; onYes: () => void }) {
  const { t } = props;
  return (
    <Confirm t={t} title={t("sectionDeleteTitle")} yes={t("sectionDeleteYes")} danger roomy onClose={props.onClose} onYes={props.onYes}>
      <div className="m-confirm-body m-section-ask">
        <p>{sentencePlaces({ name: sectionWordsOf(props.section) }, (at) => t("sectionDeleteHelp", at))}</p>
        <ul>
          <li>{t("channels")}</li>
          <li>{t("directMessages")}</li>
        </ul>
        <p>{t("sectionDeleteCalm")}</p>
      </div>
    </Confirm>
  );
}

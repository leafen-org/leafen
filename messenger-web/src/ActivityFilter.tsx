// What the activity's list is picked by, chosen: from whom, which kinds, and
// where — in the filter's small window over the list and in the window a view
// is made in.
import { useState, type ReactNode } from "react";

import { countOf, hasKinds, KINDS, MENTION_KINDS, MENTION_PARTS, withKinds, type ViewFilter } from "./activityViews";
import * as I from "./icons";
import { MarkOf } from "./channelMark";
import { EmojiFace } from "./EmojiFace";
import { SelectField } from "./SelectField";
import { listed } from "./namesSaid";
import { Under } from "./Under";
import type { Section } from "./useSections";
import type { Words } from "./words";

/** Where a view may be kept to: the sidebar's sections and conversations. */
export type FilterPlaces = { sections: Section[]; conversations: { id: string; name: string; group?: boolean }[] };
type Props = { t: Words; me: string; filter: ViewFilter; places: FilterPlaces; onFilter: (filter: ViewFilter) => void };

const MARKS: Record<string, (props: { size?: number }) => ReactNode> = {
  dm: I.Bubbles, mentions: I.At, thread_v2: I.Thread, channel_post: I.Hash, message_reaction: I.Smile, internal_channel_invite: I.Send, app: I.Apps, reminder: I.Clock,
};

function Tick({ on, words, mark, part, onTick }: { on: boolean; words: ReactNode; mark?: ReactNode; part?: boolean; onTick: (on: boolean) => void }) {
  return (
    <label className={`m-activity-filter-kind${part ? " m-activity-filter-part" : ""}`}>
      <input type="checkbox" checked={on} onChange={(event) => onTick(event.target.checked)} />
      {mark}
      <span>{words}</span>
    </label>
  );
}

/** The kinds, a mention's parts under it — folded where there is little room, but for some of them picked. */
export function FilterKinds({ t, me, filter, onFilter, folds }: Omit<Props, "places"> & { folds?: boolean }) {
  const some = !hasKinds(filter, MENTION_KINDS) && MENTION_PARTS.some(([, , own]) => hasKinds(filter, own));
  const [parts, setParts] = useState(!folds || some);
  return KINDS.map(([kind, word, kinds]) => {
    const Mark = MARKS[kind];
    return (
      <div key={kind} className={kind === "mentions" ? "m-activity-filter-mentions" : undefined}>
        <Tick on={hasKinds(filter, kinds)} mark={<Mark size={18} />} words={t(word)} onTick={(on) => onFilter(withKinds(filter, kinds, on))} />
        {folds && kind === "mentions" && <button type="button" className="m-icon-button" aria-label={t("mentions")} aria-expanded={parts} onClick={() => setParts(!parts)}><I.Caret size={16} /></button>}
        {kind === "mentions" && parts && MENTION_PARTS.map(([part, partWord, own]) => (
          <Tick key={part} part on={hasKinds(filter, own)} words={partWord ? t(partWord) : `@${me}`} onTick={(on) => onFilter(withKinds(filter, own, on))} />
        ))}
      </div>
    );
  });
}

/** From whom: people, apps or both. */
export function FilterFrom({ t, filter, onFilter, small }: Pick<Props, "t" | "filter" | "onFilter"> & { small?: boolean }) {
  return (
    <SelectField label={t("activityFrom")} small={small} value={filter.from} onChange={(from) => onFilter({ ...filter, from: from as ViewFilter["from"] })}
      options={[{ value: "", label: t("activityFromAll") }, { value: "people", label: t("activityFromPeople") }, { value: "apps", label: t("activityFromApps") }]} />
  );
}

/** What else it keeps to: unread ones (in a view of one's own), VIPs, the cleared ones. */
export function FilterMore({ t, filter, onFilter, unread }: Pick<Props, "t" | "filter" | "onFilter"> & { unread?: boolean }) {
  return (
    <>
      {unread && <Tick on={filter.unread} mark={<I.Unreads size={18} />} words={t("unreadOnly")} onTick={(on) => onFilter({ ...filter, unread: on })} />}
      <Tick on={filter.vips} mark={<I.Star size={18} />} words="VIP" onTick={(on) => onFilter({ ...filter, vips: on })} />
      <Tick on={filter.cleared} mark={<I.Eraser size={18} />} words={t("clearedItems")} onTick={(on) => onFilter({ ...filter, cleared: on })} />
    </>
  );
}

/** Where: conversations and the sidebar's sections, found by name, any number of them; a line of the window (line), or a field. */
export function FilterPlace({ t, filter, places, onFilter, line }: Pick<Props, "t" | "filter" | "places" | "onFilter"> & { line?: boolean }) {
  const [open, setOpen] = useState(false);
  const [typed, setTyped] = useState("");
  const all = [
    ...places.sections.filter((one) => one.type === "stars" || one.type === "standard").map((one) => ({
      id: `section:${one.type === "stars" ? "stars" : one.id}`, name: one.type === "stars" ? t("starredSection") : one.name,
      mark: one.type === "stars" ? <I.Star size={16} /> : one.emoji ? <EmojiFace name={one.emoji} /> : <I.BulletList size={16} />,
    })),
    ...places.conversations.map((one) => ({ id: one.id, name: one.name, mark: one.group ? <I.Bubbles size={16} /> : <MarkOf id={one.id} size={15} /> })),
  ];
  const chosen = filter.places.flatMap((id) => all.filter((one) => one.id === id));
  const wanted = typed.trim().toLowerCase();
  const shown = [...chosen, ...all.filter((one) => !chosen.includes(one))].filter((one) => !wanted || one.name.toLowerCase().includes(wanted)).slice(0, 50);
  return (
    <div className={line ? "m-activity-places" : "m-select m-activity-places"}>
      <button type="button" aria-haspopup="dialog" aria-expanded={open} aria-label={t("activityWhere")} onClick={() => (setOpen(!open), setTyped(""))}>
        {line && <I.Hash size={18} />}
        <span>{chosen.length ? listed(chosen.map((one) => one.name)) : t("activityWherePick")}</span>
      </button>
      {!line && <span className="m-select-caret" aria-hidden="true"><I.Caret size={16} /></span>}
      {open && (
        <Under label={t("activityWhere")} role="dialog" className="m-activity-place-list" onClose={() => setOpen(false)}>
          <label className="m-search-find">
            <I.Search size={16} />
            <input autoFocus value={typed} placeholder={t("sectionFilterByName")} aria-label={t("sectionFilterByName")} onChange={(event) => setTyped(event.target.value)} />
          </label>
          {shown.map((one) => (
            <Tick key={one.id} on={filter.places.includes(one.id)} mark={one.mark} words={one.name}
              onTick={(on) => onFilter({ ...filter, places: on ? [...filter.places, one.id] : filter.places.filter((id) => id !== one.id) })} />
          ))}
          {shown.length === 0 && <p className="m-empty">{t("searchNoOffer")}</p>}
        </Under>
      )}
    </div>
  );
}

/** The filter's button over the list and its small window; of a view of one's own, what is picked is kept with it, or as another. */
export function ActivityFilter(props: Props & {
  // Whether something else is picked than the tab does by itself.
  changed: boolean;
  own: boolean;
  onReset: () => void;
  onMake: () => void;
  onKeep: () => void;
  onDelete: () => void;
  // What stands under the button while its window is closed.
  tip?: ReactNode;
}) {
  const { t, filter, changed, own } = props;
  const [open, setOpen] = useState(false);
  const [keeping, setKeeping] = useState(false);
  const count = countOf(filter) + (own && filter.unread ? 1 : 0);
  const close = () => (setOpen(false), setKeeping(false));
  const then = (run: () => void) => () => (close(), run());
  return (
    <span className="m-activity-filterholder">
      <button type="button" className="m-activity-chip" aria-pressed={changed} aria-expanded={open} aria-haspopup="dialog" aria-label={t("filterBy")} onClick={() => setOpen(!open)}>
        <I.Filter size={16} />
        {count > 0 && <span>({count})</span>}
        <I.Caret size={16} />
      </button>
      {!open && props.tip}
      {changed && <button type="button" className="m-link-button" onClick={props.onReset}>{t("reset")}</button>}
      {open && (
        <Under label={t("filterBy")} role="dialog" className="m-activity-picks" onClose={close}>
          <div className="m-activity-filter-head">
            <strong>{t("filterBy")}</strong>
            <button type="button" className="m-icon-button" aria-label={t("close")} onClick={close}><I.Close size={16} /></button>
          </div>
          <div className="m-menu-group">{t("activityFrom")}</div>
          <div className="m-activity-filter-field"><FilterFrom {...props} small /></div>
          <div role="group" aria-label={t("activityKinds")}><FilterKinds {...props} folds /></div>
          <div className="m-menu-line" role="separator" />
          <div className="m-menu-group">{t("moreFilters")}</div>
          <FilterMore {...props} unread={own} />
          <FilterPlace {...props} line />
          <div className="m-activity-filter-foot">
            {own ? (
              <>
                <span className="m-menu-holder">
                  <button type="button" className="m-outline" disabled={!changed} aria-expanded={keeping} onClick={() => setKeeping(!keeping)}>{t("activitySaveAs")}<I.Caret size={14} /></button>
                  {keeping && (
                    <Under label={t("activitySaveAs")} role="menu" onClose={() => setKeeping(false)}>
                      <button type="button" role="menuitem" onClick={then(props.onKeep)}><span>{t("activityThisView")}</span></button>
                      <button type="button" role="menuitem" onClick={then(props.onMake)}><span>{t("activityNewView")}</span></button>
                    </Under>
                  )}
                </span>
                <button type="button" className="m-red" onClick={then(props.onDelete)}>{t("activityViewDelete")}</button>
              </>
            ) : <button type="button" className="m-green" disabled={!changed} onClick={then(props.onMake)}>{t("activityViewMake")}</button>}
          </div>
        </Under>
      )}
    </span>
  );
}

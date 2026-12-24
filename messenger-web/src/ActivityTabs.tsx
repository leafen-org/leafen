// The activity's tabs: its own, then the views the reader made, and "+" at
// their end, which offers some and makes others. A view's name and its removal
// are on its right-click.
import { useState } from "react";

import { FilterFrom, FilterKinds, FilterMore, FilterPlace, type FilterPlaces } from "./ActivityFilter";
import { TABS, viewName, type ActivityView, type Suggested, type useActivityViews } from "./activityViews";
import { Confirm, Over } from "./Confirm";
import { EmojiFace } from "./EmojiFace";
import { EmojiName } from "./EmojiName";
import { FolderWindow } from "./FolderWindows";
import * as I from "./icons";
import { AtPointer, Under } from "./Under";
import type { Words } from "./words";

const MARKS: Record<string, typeof I.At | undefined> = { dm: I.Bubbles, mentions: I.At, threads: I.Thread, unread: I.Unreads, reactions: I.Smile, starred: I.Star };

const Mark = ({ of, size }: { of: string; size: number }) => {
  const One = MARKS[of];
  return One ? <One size={size} /> : null;
};

/** The row of tabs. */
export function ActivityTabs(o: {
  t: Words; at: string; views: ActivityView[]; offered: Suggested[]; unread: boolean;
  onTab: (id: string) => void; onSuggested: (made: Suggested) => void; onMake: () => void; onRename: (view: ActivityView) => void; onDelete: (view: ActivityView) => void;
}) {
  const { t } = o;
  const [adding, setAdding] = useState(false);
  const [menu, setMenu] = useState<{ view: ActivityView; at: { x: number; y: number } } | null>(null);
  const then = (run: () => void) => () => (setAdding(false), setMenu(null), run());
  const inFolders = o.offered.filter((made) => made === "starred"), first = o.offered.filter((made) => made !== "starred");
  const offer = (made: Suggested) => (
    <button key={made} type="button" role="menuitem" onClick={then(() => o.onSuggested(made))}><Mark of={made} size={18} /><span>{viewName(t, { name: "", made })}</span></button>
  );
  return (
    <div className="m-activity-tabs">
      <div role="tablist" aria-label={t("activity")}>
        {TABS.map(({ id, word }) => (
          <button key={id} type="button" role="tab" aria-selected={o.at === id} onClick={() => o.onTab(id)}>
            <Mark of={id} size={16} />
            <span>{t(word)}</span>
            {id === "all" && o.unread && <span className="m-activity-dot" />}
          </button>
        ))}
        {o.views.map((view) => (
          <button key={view.id} type="button" role="tab" aria-selected={o.at === view.id} onClick={() => o.onTab(view.id)}
            onContextMenu={(event) => (event.preventDefault(), setMenu({ view, at: { x: event.clientX, y: event.clientY } }))}>
            {view.emoji ? <EmojiFace name={view.emoji} /> : <Mark of={view.made} size={16} />}
            <span className="m-activity-tab-name">{viewName(t, view)}</span>
          </button>
        ))}
      </div>
      <span className="m-menu-holder">
        <button type="button" className="m-activity-add" aria-haspopup="menu" aria-expanded={adding} aria-label={t("activityViewAdd")} title={t("activityViewAdd")} onClick={() => setAdding(!adding)}>
          {adding ? <I.Close size={16} /> : <I.Plus size={16} />}
        </button>
        {adding && (
          <Under label={t("activityViewAdd")} role="menu" className="m-activity-add-menu" onClose={() => setAdding(false)}>
            {first.length > 0 && <div className="m-menu-group">{t("activitySuggested")}</div>}
            {first.map(offer)}
            {first.length > 0 && <div className="m-menu-line" role="separator" />}
            {inFolders.length > 0 && <div className="m-menu-group">{t("activitySuggestedSidebar")}</div>}
            {inFolders.map(offer)}
            {inFolders.length > 0 && <div className="m-menu-line" role="separator" />}
            <button type="button" role="menuitem" onClick={then(o.onMake)}><I.Plus size={18} /><span>{t("activityViewMake")}</span></button>
          </Under>
        )}
      </span>
      {menu && (
        <AtPointer at={menu.at} label={viewName(t, menu.view)} onClose={() => setMenu(null)}>
          <button type="button" role="menuitem" onClick={then(() => o.onRename(menu.view))}><span>{t("activityViewRename")}</span></button>
          <button type="button" role="menuitem" className="m-danger-item" onClick={then(() => o.onDelete(menu.view))}><span>{t("activityViewDelete")}</span></button>
        </AtPointer>
      )}
    </div>
  );
}

type Making = Omit<ActivityView, "id">;

/** The window a view is made in. */
function MakeView(o: { t: Words; me: string; places: FilterPlaces; start: Making; onClose: () => void; onSave: (view: Making) => Promise<boolean> }) {
  const { t } = o;
  const [view, setView] = useState(o.start);
  const [going, setGoing] = useState(false);
  const own = { t, me: o.me, filter: view, places: o.places, onFilter: (filter: Partial<Making>) => setView({ ...view, ...filter }) };
  const ready = view.name.trim() !== "";
  return (
    <Over onClose={o.onClose}>
      <form className="m-modal m-view-window" role="dialog" aria-label={t("activityViewNew")} onClick={(event) => event.stopPropagation()}
        onSubmit={(event) => {
          event.preventDefault();
          if (!ready || going) return;
          setGoing(true);
          void o.onSave({ ...view, name: view.name.trim() }).then((went) => (setGoing(false), went && o.onClose()));
        }}>
        <div className="m-dialog-head">
          <h2>{t("activityViewNew")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={o.onClose}><I.Close size={18} /></button>
        </div>
        <div className="m-view-window-in">
          <label className="m-field-label" htmlFor="m-view-name">{t("activityViewName")}</label>
          <EmojiName t={t} id="m-view-name" label={t("activityViewName")} placeholder={t("activityViewNameHint")} name={view.name} emoji={view.emoji} counts
            onName={(name) => setView({ ...view, name })} onEmoji={(emoji) => setView({ ...view, emoji })} />
          <label className="m-switch m-view-unread">
            <span>{t("activityUnreadAlone")}</span>
            <input type="checkbox" role="switch" checked={view.unread} onChange={(event) => setView({ ...view, unread: event.target.checked })} />
          </label>
          <p className="m-field-label">{t("activityFrom")}</p>
          <FilterFrom {...own} />
          <p className="m-field-label">{t("filterBy")}</p>
          <div className="m-view-kinds"><FilterKinds {...own} /><div><FilterMore {...own} /></div></div>
          <p className="m-field-label">{t("activityWhere")}</p>
          <FilterPlace {...own} />
        </div>
        <div className="m-modal-buttons">
          <button type="button" className="m-outline" onClick={o.onClose}>{t("cancel")}</button>
          <button type="submit" className="m-green" disabled={!ready || going}>{t("save")}</button>
        </div>
      </form>
    </Over>
  );
}

function RenameView(o: { t: Words; view: ActivityView; onClose: () => void; onSave: (change: Pick<ActivityView, "name" | "emoji">) => Promise<boolean> }) {
  const { t, view } = o;
  const [name, setName] = useState(viewName(t, view));
  const [emoji, setEmoji] = useState(view.emoji);
  const ready = name.trim() !== "" && (name.trim() !== viewName(t, view) || emoji !== view.emoji);
  return (
    <FolderWindow t={t} title={t("activityViewRenameTitle")} yes={t("save")} ready={ready} onClose={o.onClose} onSave={() => o.onSave({ name: name.trim(), emoji })}>
      <EmojiName t={t} id="m-view-name" label={t("activityViewName")} placeholder={t("activityViewNameHint")} name={name} emoji={emoji} counts onName={setName} onEmoji={setEmoji} />
    </FolderWindow>
  );
}

/** What is open over the tabs: a view being made, renamed or deleted. */
export type ViewWindow = { kind: "make"; start: Making } | { kind: "rename" | "delete"; view: ActivityView };

export function ActivityViewWindow(o: { t: Words; me: string; window: ViewWindow; places: FilterPlaces; views: ReturnType<typeof useActivityViews>;
  onClose: () => void; onMade: (id: string) => void; onDeleted: (view: ActivityView) => void }) {
  const { t, window: open, views } = o;
  if (open.kind === "make") return <MakeView {...o} start={open.start} onSave={async (view) => { const id = await views.make(view); if (id) o.onMade(id); return id !== ""; }} />;
  const { view } = open;
  if (open.kind === "rename") return <RenameView {...o} view={view} onSave={(change) => views.change(view.id, change)} />;
  return (
    <Confirm t={t} danger title={t("activityViewDeleteTitle", { name: viewName(t, view) })} help={t("activityViewDeleteHelp")} yes={t("delete")} onClose={o.onClose}
      onYes={() => (o.onClose(), void views.remove(view.id).then((went) => went && o.onDeleted(view)))} />
  );
}

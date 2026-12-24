// A list's views under the folder at its top ("보기 선택"): those the reader
// pinned, then the ones it can open on — all its items, their default and the
// list's —, and "보기 찾아보기", every view by name, found by typing. Each says
// how many items it shows; "+" makes one.
import { useMemo, useState } from "react";

import * as I from "../icons";
import { nameOrder } from "../nameOrder";
import { Submenu, SubmenuRow } from "../Submenu";
import { Under } from "../Under";
import { useList } from "./Cell";
import type { Defaults } from "./defaultView";
import type { View } from "./model";
import { ViewRowMenu, type ViewActs } from "./ViewRowMenu";

const MARKS = { open: I.Circle, done: I.CheckCircle } as const;
const markOf = (one: View) => (one.is_all_items_view ? I.Home : one.built_in ? MARKS[one.built_in] : one.type === "board" ? I.Board : I.ListTable);

export function ViewsMenu(props: {
  views: View[];
  view: View;
  count: (view: View) => number;
  defaults: Defaults;
  pinned: string[];
  acts: ViewActs;
  onView: (id: string) => void;
  // Making one: for whoever may change the list.
  onNew?: () => void;
  onClose: () => void;
}) {
  const list = useList();
  const { t } = list;
  const { views, defaults } = props;
  const [browsing, setBrowsing] = useState(false);
  const [find, setFind] = useState("");
  const [menu, setMenu] = useState("");
  const called = (one: View) => (one.is_all_items_view ? t("allItems") : one.name);
  const byName = nameOrder(list.language);
  const counts = useMemo(() => new Map(views.map((one) => [one.id, props.count(one)])), [views]);
  const opensOn = new Set([...views.filter((one) => one.is_all_items_view).map((one) => one.id), defaults.mine, defaults.list]);
  const pins = props.pinned.flatMap((id) => views.find((one) => one.id === id && !opensOn.has(id)) ?? []);
  const kept = views.filter((one) => opensOn.has(one.id)).sort((a, b) => Number(b.is_all_items_view) - Number(a.is_all_items_view) || byName(called(a), called(b)));
  const wanted = find.trim().toLowerCase();
  const found = views.filter((one) => called(one).toLowerCase().includes(wanted)).sort((a, b) => byName(called(a), called(b)));
  // The same view may stand in both lists: its menu opens where it was pressed.
  const row = (one: View, where: string) => {
    const Mark = markOf(one);
    const here = one.id === props.view.id;
    return (
      <span key={one.id} className="m-view-row" aria-current={here || undefined}>
        <button type="button" role="menuitemradio" aria-checked={here} autoFocus={here && where !== "all"} onClick={() => (props.onClose(), props.onView(one.id))}>
          <Mark size={18} />
          <strong>{called(one)}</strong>
          <small>{t("itemCount", { count: counts.get(one.id) ?? 0 })}</small>
          {(one.id === defaults.list || one.id === defaults.mine) && <span className="m-view-badge">{t(one.id === defaults.list ? "viewDefaultBadge" : "viewMineBadge")}</span>}
          {here && <I.Check size={16} />}
        </button>
        <ViewRowMenu view={one} open={menu === `${where} ${one.id}`} onOpen={(open) => setMenu(open ? `${where} ${one.id}` : "")} acts={props.acts} onDone={props.onClose}
          pin={opensOn.has(one.id) ? undefined : props.pinned.includes(one.id) ? "off" : "on"} />
      </span>
    );
  };
  return (
    <Under label={t("viewsPick")} className="m-views" onClose={props.onClose}>
      <div className="m-views-head">
        <strong>{t("viewsPinned")}</strong>
        {props.onNew && <button type="button" className="m-icon-button" aria-label={t("newView")} title={t("newView")} onClick={() => (props.onClose(), props.onNew!())}><I.Plus size={18} /></button>}
        <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
      </div>
      <div role="menu">
        {pins.map((one) => row(one, "pinned"))}
        {pins.length > 0 && <div className="m-menu-line" role="separator" />}
        {kept.map((one) => row(one, "kept"))}
        <div className="m-menu-line" role="separator" />
        <SubmenuRow open={browsing} onOpen={() => setBrowsing(true)} onClose={() => (setBrowsing(false), setFind(""))} stays={() => find !== "" || menu.startsWith("all ")}
          rowClass="m-views-browse" row={<><I.Search size={16} /><strong>{t("viewsBrowse")}</strong>{pins.length === 0 && <small>{t("viewsBrowseHelp")}</small>}<I.CaretRight size={14} /></>}>
          <Submenu className="m-views-all">
            <label className="m-dms-find">
              <I.Search size={16} />
              <input autoFocus value={find} placeholder={t("viewsFind")} aria-label={t("viewsFind")} onChange={(event) => setFind(event.target.value)} />
            </label>
            <div className="m-menu-line" role="separator" />
            {found.map((one) => row(one, "all"))}
            {found.length === 0 && <p className="m-menu-note">{t("viewsNone")}</p>}
          </Submenu>
        </SubmenuRow>
      </div>
    </Under>
  );
}

/** "보기 이름 변경": its name, under the views' button, with how many letters are left. */
export function ViewRename(props: { view: View; onClose: () => void; onSave: (name: string) => void }) {
  const { t } = useList();
  const [name, setName] = useState(props.view.name);
  const ready = name.trim() !== "";
  const save = () => ready && (props.onClose(), name.trim() !== props.view.name && props.onSave(name.trim()));
  return (
    <Under label={t("viewRename")} className="m-view-rename" onClose={props.onClose}>
      <div className="m-views-head">
        <strong>{t("viewRename")}</strong>
        <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
      </div>
      <label className="m-view-rename-name">
        <input autoFocus maxLength={60} value={name} aria-label={t("viewName")} onChange={(event) => setName(event.target.value)}
          onKeyDown={(event) => event.key === "Enter" && !event.nativeEvent.isComposing && save()} />
        <small>{60 - name.length}</small>
      </label>
      <div className="m-modal-buttons">
        <button type="button" className="m-plain m-small" onClick={props.onClose}>{t("cancel")}</button>
        <button type="button" className="m-green m-small" disabled={!ready} onClick={save}>{t("save")}</button>
      </div>
    </Under>
  );
}

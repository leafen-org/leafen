// A view's ⋮ among a list's views: its link; making it the one the list opens
// on — for the reader alone (본인용), or for whoever chose none of their own
// (다른 사용자용) —, pinning it; its name, a copy; putting its items away and
// deleting it. Of all the items' view, its default and its link alone; what
// changes the list is for whoever may.
import { useState } from "react";

import * as I from "../icons";
import { MenuParts } from "../MenuParts";
import { Submenu, SubmenuRow } from "../Submenu";
import { Under } from "../Under";
import type { Word } from "../words";
import { useList } from "./Cell";
import type { View } from "./model";

export type ViewActs = {
  rename: (view: View) => void;
  // others: the list's own default, not the reader's.
  makeDefault: (view: View, others: boolean) => void;
  pin: (view: View, on: boolean) => void;
  copyLink: (view: View) => void;
  duplicate: (view: View) => void;
  archive: (view: View) => void;
  remove: (view: View) => void;
};

export function ViewRowMenu(props: {
  view: View;
  open: boolean;
  onOpen: (open: boolean) => void;
  acts: ViewActs;
  // What pinning it would do; none for one that stands among the pinned by itself.
  pin?: "on" | "off";
  // What closes the views it stands among, where what was pressed takes their place.
  onDone: () => void;
}) {
  const list = useList();
  const { t } = list;
  const { view, acts } = props;
  const [under, setUnder] = useState(false);
  const close = () => (setUnder(false), props.onOpen(false));
  const made = list.writes && !view.is_all_items_view && !view.built_in;
  const item = (word: Word, run: () => void, Icon?: typeof I.Plus, danger = false) => (
    <button type="button" role="menuitem" className={danger ? "m-danger" : undefined} onClick={() => (close(), run())}>{Icon && <Icon size={16} />}<span>{t(word)}</span></button>
  );
  const and = (run: () => void) => () => (props.onDone(), run());
  return (
    <span className="m-menu-holder">
      <button type="button" className="m-icon-button" aria-label={t("viewMenu")} aria-haspopup="menu" aria-expanded={props.open} onClick={() => props.onOpen(!props.open)}><I.Kebab size={18} /></button>
      {props.open && (
        <Under label={t("viewMenu")} className="m-view-own" onClose={close}>
          <div role="menu">
            <MenuParts t={t} menu="view" rows={{
              "copy-link": item("viewCopyLink", () => acts.copyLink(view), I.LinkIcon),
              "default-view": (
                <SubmenuRow open={under} onOpen={() => setUnder(true)} onClose={() => setUnder(false)} row={<><I.Pin size={16} /><span>{t("setDefaultView")}</span><I.CaretRight size={14} /></>}>
                  <Submenu className="m-view-defaults">
                    <button type="button" role="menuitem" onClick={() => (close(), acts.makeDefault(view, false))}><span>{t("defaultViewMine")}</span></button>
                    {list.writes && !view.built_in && (
                      <button type="button" role="menuitem" onClick={() => (close(), acts.makeDefault(view, true))}>
                        <span>{t("defaultViewOthers")}</span>
                        <small>{t("defaultViewOthersHelp")}</small>
                      </button>
                    )}
                  </Submenu>
                </SubmenuRow>
              ),
              "pin-view": props.pin && item(props.pin === "on" ? "viewPin" : "viewUnpin", () => acts.pin(view, props.pin === "on"), I.Pin),
              rename: made && item("viewRename", and(() => acts.rename(view)), I.Edit),
              duplicate: made && item("viewDuplicate", and(() => acts.duplicate(view)), I.Copy),
              archive: list.writes && !view.is_all_items_view && item("viewArchiveItems", and(() => acts.archive(view)), I.Broom),
              delete: made && item("deleteView", and(() => acts.remove(view)), I.Trash, true),
            }} />
          </div>
        </Under>
      )}
    </span>
  );
}

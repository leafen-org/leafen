// The bar over the activity's list: picking some of it — those read so far, or
// every one there is —, unread ones alone, the filter and a search; while some
// are picked, what is done to them.
import { useState, type ReactNode } from "react";

import * as I from "./icons";
import type { Words } from "./words";

export type PickBy = "all" | "read" | "unread" | "none";

const PICKS = [["selectAll", "all"], ["selectRead", "read"], ["selectUnread", "unread"], ["selectCustom", "none"]] as const;

export function ActivityBar(o: {
  t: Words;
  // How many are picked, none being picked as null; whether every one shown is, and every one there is; whether there are more than are shown.
  picked: number | null;
  every: boolean;
  whole: boolean;
  more: boolean;
  // What the list is of, as its tab is called.
  of: string;
  onPick: (by: PickBy | null) => void;
  onWhole: () => void;
  onRead: () => void;
  onClear: () => void;
  // Unread ones alone, where the list doesn't say it by itself.
  unread?: boolean;
  onUnread: () => void;
  filter: ReactNode;
  find: string | null;
  onFind: (find: string | null) => void;
}) {
  const { t, picked } = o;
  const [menu, setMenu] = useState(false);
  return (
    <>
      <div className="m-activity-bar">
        <span className="m-activity-pickall">
          <label><input type="checkbox" aria-label={t("selectAll")} checked={o.every} onChange={(event) => o.onPick(event.target.checked ? "all" : null)} /></label>
          <button type="button" aria-label={t("selectOptions")} aria-haspopup="menu" aria-expanded={menu} onClick={() => setMenu(!menu)}><I.Caret size={16} /></button>
          {menu && (
            <>
              <div className="m-menu-catch" role="presentation" onClick={() => setMenu(false)} />
              <div className="m-menu m-activity-pickmenu" role="menu">
                {PICKS.map(([word, by]) => <button key={word} type="button" role="menuitem" onClick={() => (setMenu(false), o.onPick(by))}>{t(word)}</button>)}
              </div>
            </>
          )}
        </span>
        {picked !== null ? (
          <>
            {!o.whole && <button type="button" className="m-activity-chip" disabled={picked === 0} onClick={o.onRead}><I.Check size={16} />{t("markPickedRead")}</button>}
            <button type="button" className="m-activity-chip" disabled={picked === 0} onClick={o.onClear}><I.Eraser size={16} />{t(o.whole ? "clearWhole" : "clearPicked")}</button>
          </>
        ) : (
          <>
            {o.unread !== undefined && <button type="button" className="m-activity-chip" aria-pressed={o.unread} onClick={o.onUnread}><I.Unreads size={16} />{t("unreadOnly")}</button>}
            {o.filter}
            <button type="button" className="m-activity-chip m-activity-search" aria-label={t("searchActivity")} aria-pressed={o.find !== null} onClick={() => o.onFind(o.find === null ? "" : null)}><I.Search size={18} /></button>
          </>
        )}
      </div>
      {o.find !== null && picked === null && (
        <label className="m-dms-find">
          <I.Search size={14} />
          <input autoFocus value={o.find} placeholder={t("searchActivity")} onChange={(event) => o.onFind(event.target.value)} />
        </label>
      )}
      {picked !== null && (
        <div className="m-activity-picked">
          {o.whole ? t("pickedWhole", { of: o.of }) : t("pickedOnPage", { count: picked })}
          {!o.whole && o.more && picked > 0 && <button type="button" className="m-link-button" onClick={o.onWhole}>{t("pickWhole", { of: o.of })}</button>}
        </div>
      )}
    </>
  );
}

// 환경설정 › 탐색, as Slack's: the rail's tabs to show, dragged into their
// order (홈 and 내 활동 always there), and whether they show as icons and words or
// icons alone. Slack's AI agents' rows are Slack AI's, not Leafen's.
import { useState } from "react";

import * as I from "./icons";
import { useMyPref } from "./myPrefs";
import { FIXED_TABS, keepIconsOnly, keepTabs as keep, RAIL_TABS, railOrder, TAB_WORDS, type RailTab } from "./railTabs";
import type { Words } from "./words";

export function NavPreferences({ t }: { t: Words }) {
  const shown = railOrder(useMyPref("nav_tabs"));
  const iconsOnly = useMyPref("nav_icons_only") === "true";
  // Every tab: those shown in their order, then those hidden.
  const rows = [...shown, ...RAIL_TABS.filter((one) => !shown.includes(one))];
  const [dragging, setDragging] = useState<RailTab | null>(null);
  const toggle = (one: RailTab) => keep(shown.includes(one) ? shown.filter((other) => other !== one) : rows.filter((other) => other === one || shown.includes(other)));
  const drop = (over: RailTab) => {
    if (!dragging || dragging === over) return;
    const order = rows.filter((one) => one !== dragging);
    order.splice(order.indexOf(over), 0, dragging);
    keep(order.filter((one) => shown.includes(one)));
    setDragging(null);
  };
  const icon = (one: RailTab) =>
    one === "home" ? <I.Home size={16} /> : one === "dms" ? <I.Bubbles size={16} /> : one === "activity" ? <I.Bell size={16} />
      : one === "files" ? <I.Files size={16} /> : one === "todos" ? <I.CheckCircle size={16} /> : <I.Robot size={16} />;
  return (
    <section>
      <h3>{t("navTitle")}</h3>
      <p>{t("navHint")}</p>
      <div className="m-nav-rows">
        {rows.map((one) => (
          <div key={one} className={`m-nav-row${dragging === one ? " m-nav-dragging" : ""}`} draggable onDragStart={() => setDragging(one)}
            onDragOver={(event) => event.preventDefault()} onDrop={() => drop(one)} onDragEnd={() => setDragging(null)}>
            <input type="checkbox" checked={shown.includes(one)} disabled={FIXED_TABS.includes(one)} aria-label={t(TAB_WORDS[one])} onChange={() => toggle(one)} />
            {icon(one)}
            <span>{t(TAB_WORDS[one])}</span>
            <span className="m-nav-grip" aria-hidden="true"><I.Dots size={14} /></span>
          </div>
        ))}
      </div>
      <hr className="m-preferences-line" />
      <h3>{t("navLook")}</h3>
      <label className="m-preferences-choice">
        <input type="radio" name="nav-look" checked={!iconsOnly} onChange={() => keepIconsOnly(false)} />
        <span>{t("navIconsText")}</span>
      </label>
      <label className="m-preferences-choice">
        <input type="radio" name="nav-look" checked={iconsOnly} onChange={() => keepIconsOnly(true)} />
        <span><strong>{t("navIconsOnly")}</strong><br />{t("navIconsOnlyHint")}</span>
      </label>
    </section>
  );
}

// 환경설정 › 탐색, as Slack's: the rail's tabs to show, dragged into their
// order (홈 always there), and whether they show as icons and words or
// icons alone. Slack's AI agents' rows are Slack AI's, not Leafen's.
import { useState } from "react";

import * as I from "./icons";
import { setMyPref, useMyPref } from "./myPrefs";
import { RAIL_TABS, railOrder, type RailTab } from "./railTabs";
import type { Words } from "./words";

const WORDS: Record<RailTab, "home" | "dms" | "activity" | "files" | "todos" | "agentsAndTools"> = {
  home: "home", dms: "dms", activity: "activity", files: "files", todos: "todos", tools: "agentsAndTools",
};

export function NavPreferences({ t }: { t: Words }) {
  const shown = railOrder(useMyPref("nav_tabs"));
  const iconsOnly = useMyPref("nav_icons_only") === "true";
  // Every tab: those shown in their order, then those hidden.
  const rows = [...shown, ...RAIL_TABS.filter((one) => !shown.includes(one))];
  const [dragging, setDragging] = useState<RailTab | null>(null);
  const keep = (next: RailTab[]) => void setMyPref("nav_tabs", next.join(",") === RAIL_TABS.join(",") ? "" : next.join(","));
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
            <input type="checkbox" checked={shown.includes(one)} disabled={one === "home"} aria-label={t(WORDS[one])} onChange={() => toggle(one)} />
            {icon(one)}
            <span>{t(WORDS[one])}</span>
            <span className="m-nav-grip" aria-hidden="true"><I.Dots size={14} /></span>
          </div>
        ))}
      </div>
      <hr className="m-preferences-line" />
      <h3>{t("navLook")}</h3>
      <label className="m-preferences-choice">
        <input type="radio" name="nav-look" checked={!iconsOnly} onChange={() => void setMyPref("nav_icons_only", "")} />
        <span>{t("navIconsText")}</span>
      </label>
      <label className="m-preferences-choice">
        <input type="radio" name="nav-look" checked={iconsOnly} onChange={() => void setMyPref("nav_icons_only", "true")} />
        <span><strong>{t("navIconsOnly")}</strong><br />{t("navIconsOnlyHint")}</span>
      </label>
    </section>
  );
}

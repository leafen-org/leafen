// The sidebar head's gear ("내 사이드바 관리"), as Slack's: filtering and
// sorting every section at once, the suggested sections and making one,
// the channel list's tidying tip, managing conversations in bulk and
// editing the defaults (환경설정 › 홈).
import { useState, type ReactNode } from "react";

import { EmojiFace } from "./EmojiFace";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { FILTER_WORD, FILTERS, SORT_WORD, SORTS } from "./Sections";
import type { SectionChange, Sections } from "./useSections";
import type { Words } from "./words";
import { Submenu, SubmenuRow } from "./Submenu";

// The gear menu's suggested sections, as Slack's (their emoji by name).
const SUGGESTED = [
  ["newspaper", "suggestDaily"],
  ["blush", "suggestTeam"],
  ["mega", "suggestNews"],
  ["see_no_evil", "suggestSocial"],
] as const;

/** The sidebar head's gear ("내 사이드바 관리"), as Slack's: filtering and
 * sorting every section at once (or "per section" when they differ), the
 * suggested sections and making one, the channel list's tidying tip,
 * managing the sidebar's conversations in bulk (BulkManage.tsx) and its
 * defaults in 환경설정 › 홈. */
export function SidebarGear(props: { t: Words; sections: Sections; onBulk: () => void }) {
  const { t, sections: sx } = props;
  const [open, setOpen] = useState<{ top: number; left: number } | null>(null);
  const [sub, setSub] = useState(false);
  const all = sx.sections.filter((one) => one.type !== "stars");
  const same = <K extends "filter" | "sort">(key: K) => (all.every((one) => one[key] === all[0]?.[key]) ? all[0]?.[key] : null);
  const filter = same("filter") ?? "active";
  const close = () => {
    setOpen(null);
    setSub(false);
  };
  const apply = (change: SectionChange) => {
    close();
    for (const one of all) void sx.update(one, change);
  };
  const radio = (chosen: boolean, label: ReactNode, run?: () => void, hint?: string) => (
    <button type="button" role="menuitemradio" aria-checked={chosen} onClick={run}>
      <span className="m-menu-check">{chosen && <I.Check size={14} />}</span>
      <span className="m-menu-words">
        {label}
        {hint && <small>{hint}</small>}
      </span>
    </button>
  );
  return (
    <span className="m-menu-holder">
      <button
        type="button"
        className="m-icon-button"
        aria-label={t("manageSidebar")}
        title={t("manageSidebar")}
        aria-expanded={Boolean(open)}
        onClick={(event) => {
          const at = event.currentTarget.getBoundingClientRect();
          if (open) close();
          // Kept inside a narrow window (a phone's), as wide as it is (300).
          else setOpen({ top: at.bottom + 4, left: Math.max(8, Math.min(at.left, window.innerWidth - 308)) });
        }}
      >
        <I.Gear size={18} />
      </button>
      {open && (
        <>
          <div className="m-menu-catch" role="presentation" onClick={close} />
          <div className="m-menu m-section-menu" role="menu" style={{ position: "fixed", top: open.top, left: open.left }}>
            <SubmenuRow open={sub} onOpen={() => setSub(true)} onClose={() => setSub(false)}
              row={<><span>{t("filterAndSort")}</span><span className="m-menu-value">{same("filter") ? t(FILTER_WORD[filter]) : t("perSection")}</span><I.CaretRight size={12} /></>}>
                <Submenu>
                  <div className="m-menu-group">{t("conversationsFilterBy")}</div>
                  {FILTERS.map((value) => radio(same("filter") === value, t(FILTER_WORD[value]), () => apply({ filter: value }), value === "active" ? t("activeHint") : undefined))}
                  {radio(!same("filter"), t("perSection"))}
                  <div className="m-menu-line" role="separator" />
                  <div className="m-menu-group">{t("conversationsSortBy")}</div>
                  {SORTS.map((value) => radio(same("sort") === value, t(SORT_WORD[value]), () => apply({ sort: value })))}
                  {!same("sort") && radio(true, t("perSection"))}
                </Submenu>
            </SubmenuRow>
            <div className="m-menu-line" role="separator" />
            <div className="m-menu-group">{t("suggestedSections")}</div>
            {SUGGESTED.map(([emoji, word]) => (
              <button key={word} type="button" role="menuitem" onClick={() => (close(), sx.setDialog({ kind: "new", name: t(word), emoji }))}>
                <span className="m-menu-emoji"><EmojiFace name={emoji} /></span>
                <span>{t(word)}</span>
              </button>
            ))}
            <button type="button" role="menuitem" onClick={() => (close(), sx.setDialog({ kind: "new" }))}>
              <span>{t("customSection")}</span>
            </button>
            <div className="m-menu-line" role="separator" />
            <div className="m-menu-group">{t("quickTips")}</div>
            <button type="button" role="menuitem" disabled>
              <I.Broom size={16} />
              <span className="m-menu-words">
                {t("tidyChannels")}
                <small>{t("tidyNothing")}</small>
              </span>
            </button>
            <button type="button" role="menuitem" onClick={() => (close(), props.onBulk())}>
              <I.ManyChecks size={16} />
              <span>{t("bulkManage")}</span>
            </button>
            <div className="m-menu-line" role="separator" />
            <button type="button" role="menuitem" onClick={() => (close(), broadcast({ type: "open_preferences", section: "home" }))}>
              <span>{t("editDefaults")}</span>
            </button>
          </div>
        </>
      )}
    </span>
  );
}

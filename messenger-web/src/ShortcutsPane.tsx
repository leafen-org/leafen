// The keyboard shortcuts pane (⌘/): in the right pane, a box to find a key by
// what it does, then each group's keys (shortcutRows.ts) — what a key does
// (blue where pressing it does it), its keys in caps on the right.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useEffect, useRef, useState } from "react";
import { inAppWindow } from "@leafen/shared-web/appWindow";

import { EmojiFace } from "./EmojiFace";
import * as I from "./icons";
import { hasBrackets, paneKey } from "./keyboardLayout";
import { broadcast } from "./liveBus";
import { useMyPref } from "./myPrefs";
import { railOrder, TAB_WORDS, type RailTab } from "./railTabs";
import { GROUPS, MAC, type Row, type Run } from "./shortcutRows";
import type { Words } from "./words";

const COMMAND = MAC ? "⌘" : "Ctrl";

function Caps({ t, keys, and }: { t: Words; keys: string[][]; and?: boolean }) {
  return (
    <span className="m-caps">
      {keys.map((set, index) => (
        <span key={index} className="m-caps-set">
          {index > 0 && <span className="m-caps-or">{t(and ? "scAnd" : "scOr")}</span>}
          {set.map((cap) => (cap.startsWith("~") && cap.length > 1
            ? <span key={cap} className="m-caps-or">{cap.slice(1)}</span>
            : <kbd key={cap} className="m-cap">{cap}</kbd>))}
        </span>
      ))}
    </span>
  );
}

export function ShortcutsPane(props: { t: Words; onClose: () => void; onRun: (what: Exclude<Run, "status" | "unreads">) => void }) {
  const { t } = props;
  const [query, setQuery] = useState("");
  const field = useRef<HTMLInputElement>(null);
  useEffect(() => void field.current?.focus(), []);
  const wanted = query.trim().toLowerCase();
  // The keys as the reader's layout has them (환경설정 › 언어 및 지역), drawn anew as it changes.
  useMyPref("keyboard_layout");
  const brackets = hasBrackets();
  const upEdits = useMyPref("empty_up") === "edit";
  const keysOf = (row: Row) => row.keys.filter((set) => (brackets || (!set.includes("[") && !set.includes("]"))) && (upEdits || !row.up || set.length > 1));
  // On a Mac the rail's tabs have a key each, by their place, at the head of
  // the navigation: from ⌃2 (useShortcuts.ts); each opens its tab as it is
  // pressed.
  const tabs = railOrder(useMyPref("nav_tabs"));
  const railRows: (Row & { tab?: RailTab })[] = MAC ? tabs.map((tab, at) => ({ word: TAB_WORDS[tab], keys: [["Ctrl", String(at + 2)]], tab })) : [];
  const app = inAppWindow();
  const groups = GROUPS.filter((group) => app || !group.app).map((group) => ({
    ...group,
    rows: [...(group.word === "scNavigation" ? railRows : []), ...group.rows.filter((row) => (app || !row.app) && (MAC || !row.mac))],
  }));
  const press = (row: Row & { tab?: RailTab }) => () =>
    row.tab ? broadcast({ type: "rail_key", at: tabs.indexOf(row.tab) + 1 }) : row.run === "unreads" ? broadcast({ type: "open_unreads" })
      : row.run === "status" ? broadcast({ type: "open_status" }) : row.run && props.onRun(row.run);
  return (
    <aside className="m-thread m-shortcuts" aria-label={t("scTitle")}>
      <div className="m-thread-head m-shortcuts-head">
        <span className="m-shortcuts-title">{t("scTitle")}</span>
        <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={props.onClose}>
          <I.Close size={18} />
        </button>
      </div>
      <div className="m-shortcuts-find">
        <I.Search size={16} />
        <input ref={field} value={query} placeholder={t("scSearch")} aria-label={t("scSearch")} onChange={(event) => setQuery(event.target.value)} />
      </div>
      <div className="m-shortcuts-body">
        {!wanted && (
          <p className="m-shortcuts-toggle">
            {sentencePlaces({ keys: <Caps t={t} keys={[[COMMAND, paneKey()]]} /> }, (at) => t("scTogglePanel", at))}
          </p>
        )}
        {wanted && groups.every((group) => group.rows.every((row) => !t(row.word).toLowerCase().includes(wanted))) && (
          <div className="m-shortcuts-none">
            <span className="m-shortcuts-none-mark" aria-hidden="true"><EmojiFace name="desert_island" /></span>
            <strong>{t("scNoneFound")}</strong>
            <span>{t("scNoneFoundHelp")}</span>
          </div>
        )}
        {groups.map((group) => {
          const rows = group.rows.filter((row) => !wanted || t(row.word).toLowerCase().includes(wanted));
          if (rows.length === 0) return null;
          return (
            <section key={group.word}>
              <h3 className="m-shortcuts-group">{t(group.word)}</h3>
              {rows.map((row) => (
                <div key={row.word} className="m-shortcut">
                  {row.run || ("tab" in row && row.tab) ? (
                    <button type="button" className="m-shortcut-link" onClick={press(row)}>
                      {t(row.word)}
                    </button>
                  ) : (
                    <span className="m-shortcut-what">{t(row.word)}</span>
                  )}
                  <span className="m-caps-row">
                    <Caps t={t} keys={keysOf(row)} and={row.and} />
                    {row.after && <span className="m-caps-or">{t(row.after)}</span>}
                  </span>
                </div>
              ))}
            </section>
          );
        })}
      </div>
    </aside>
  );
}

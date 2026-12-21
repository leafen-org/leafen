// The keyboard shortcuts pane (⌘/), as Slack's: in the right pane, a box to
// find a key by what it does, then each group's keys — what a key does
// (blue where pressing it does it), its keys in caps on the right. It lists
// the keys the messenger has; a key comes into it with what it does.
import { useEffect, useRef, useState } from "react";

import { EmojiFace } from "./EmojiFace";
import * as I from "./icons";
import { hasBrackets, paneKey } from "./keyboardLayout";
import { broadcast } from "./liveBus";
import { useMyPref } from "./myPrefs";
import { railOrder, TAB_WORDS } from "./railTabs";
import type { Word, Words } from "./words";

const MAC = typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform);
const COMMAND = MAC ? "⌘" : "Ctrl";
const OPTION = MAC ? "⌥" : "Alt";

// A row: what it does, its keys (each a list of caps; more than one list
// reads "a or b", or "a and b" where it says so), and what pressing its words
// does when they are a link — the Unreads page's opens it (open_unreads,
// useAppShortcuts.ts).
type Run = "compose" | "browse" | "directory" | "jump";
type Row = { word: Word; keys: string[][]; run?: Run | "unreads"; and?: true };
const GROUPS: { word: Word; rows: Row[] }[] = [
  {
    word: "scBasics",
    rows: [
      { word: "newMessage", keys: [["Shift", COMMAND, "K"]], run: "compose" },
      { word: "scJump", keys: [[COMMAND, "K"]], run: "jump" },
      { word: "scEditLast", keys: [["↑"], [COMMAND, "↑"]] },
      { word: "scUnsendLast", keys: [[COMMAND, "Z"]] },
      { word: "back", keys: [[COMMAND, "["], [COMMAND, "←"]] },
      { word: "forward", keys: [[COMMAND, "]"], [COMMAND, "→"]] },
      { word: "scCloseDialog", keys: [["Esc"]] },
      { word: "setStatus", keys: [["Shift", COMMAND, "Y"]] },
    ],
  },
  {
    word: "scNavigation",
    rows: [
      { word: "scAllUnreads", keys: [[COMMAND, "Shift", "A"]], run: "unreads" },
      { word: "scFocusMessages", keys: [["↑"], ["↓"]] },
      { word: "scNextSection", keys: MAC ? [["F6"], ["Ctrl", COMMAND, "→"]] : [["F6"]] },
      { word: "scPreviousSection", keys: MAC ? [["Shift", "F6"], ["Ctrl", COMMAND, "←"]] : [["Shift", "F6"]] },
      { word: "scPreviousDay", keys: [["Shift", "Page Up"]] },
      { word: "scNextDay", keys: [["Shift", "Page Down"]] },
      { word: "scRightPane", keys: [[COMMAND, "."]] },
      { word: "scBrowseChannels", keys: [["Shift", COMMAND, "L"]], run: "browse" },
      { word: "scDirectory", keys: [["Shift", COMMAND, "E"]], run: "directory" },
    ],
  },
  {
    word: "scMessaging",
    rows: [
      { word: "scNewLine", keys: [["Shift", "Enter"]] },
      { word: "scMentionComplete", keys: [["@"]] },
      { word: "scEmojiComplete", keys: [[":"]] },
      { word: "scBold", keys: [[COMMAND, "B"]] },
      { word: "scItalic", keys: [[COMMAND, "I"]] },
      { word: "scUnderline", keys: [[COMMAND, "U"]] },
      { word: "scStrike", keys: [["Shift", COMMAND, "X"]] },
      { word: "scCode", keys: [["Shift", COMMAND, "C"]] },
      { word: "scBulleted", keys: [["Shift", COMMAND, "8"]] },
      { word: "scNumbered", keys: [["Shift", COMMAND, "7"]] },
      { word: "scQuote", keys: [["Shift", COMMAND, "9"]] },
      { word: "scCodeBlock", keys: [[OPTION, "Shift", COMMAND, "C"]] },
      { word: "scReactLast", keys: [["Shift", COMMAND, "\\"]] },
    ],
  },
  {
    word: "scReadGroup",
    rows: [
      { word: "scChannelRead", keys: [["Esc"]] },
      { word: "scAllRead", keys: [["Shift", "Esc"]] },
    ],
  },
  {
    word: "scConversations",
    rows: [
      { word: "scPrevious", keys: [[OPTION, "↑"]] },
      { word: "scNext", keys: [[OPTION, "↓"]] },
      { word: "scPreviousUnread", keys: [[OPTION, "Shift", "↑"]] },
      { word: "scNextUnread", keys: [[OPTION, "Shift", "↓"]] },
    ],
  },
  {
    word: "scAllUnreads",
    rows: [
      { word: "scExpandChannel", keys: [["→"]] },
      { word: "scCollapseChannel", keys: [["←"]] },
      { word: "scReadChannel", keys: [["Esc"]] },
      { word: "scPreviousChannel", keys: [["Shift", "Page Up"]] },
      { word: "scNextChannel", keys: [["Shift", "Page Down"]] },
    ],
  },
  {
    word: "scFocused",
    rows: [
      { word: "scEditMine", keys: [["E"]] },
      { word: "scDeleteMine", keys: [["Delete"]] },
      { word: "scReact", keys: [["R"]] },
      { word: "scOpenThread", keys: [["→"], ["T"]] },
      { word: "scPin", keys: [["P"]] },
      { word: "scTodo", keys: [["A"]] },
      { word: "scSave", keys: [[COMMAND, "Shift", "S"]] },
    ],
  },
  {
    // The workspaces (useShortcuts.ts); a browser keeps ⌃Tab and ⌘1~9 for its tabs.
    word: "scWorkspaces",
    rows: [
      { word: "scNextWorkspace", keys: [["Ctrl", "Tab"]] },
      { word: "scPreviousWorkspace", keys: [["Ctrl", "Shift", "Tab"]] },
      { word: "scSomeWorkspace", keys: [[COMMAND], ["1-9"]], and: true },
      { word: "scWorkspaceSwitcher", keys: [[COMMAND, "Shift", "S"]] },
    ],
  },
  {
    word: "scTabs",
    rows: [
      { word: "scNextTab", keys: [["Ctrl", "Page Down"]] },
      { word: "scPreviousTab", keys: [["Ctrl", "Page Up"]] },
    ],
  },
  {
    // A huddle's (huddle/place.ts), from anywhere.
    word: "scHuddles",
    rows: [
      { word: "scHuddleToggle", keys: [[COMMAND, OPTION, "Shift", "H"]] },
      { word: "scHuddleMute", keys: [["Shift", COMMAND, "Space"]] },
    ],
  },
  {
    word: "activity",
    rows: [
      { word: "scNextItem", keys: [["↓"]] },
      { word: "scPrevItem", keys: [["↑"]] },
      { word: "scOpenNext", keys: [[OPTION, "↓"]] },
      { word: "scOpenPrev", keys: [[OPTION, "↑"]] },
      { word: "scOpenNextUnread", keys: [["Shift", OPTION, "↓"]] },
      { word: "scOpenPrevUnread", keys: [["Shift", OPTION, "↑"]] },
      { word: "scOpenItem", keys: [["→"], ["Enter"]] },
      { word: "scBackToItem", keys: [["←"]] },
      { word: "scCloseItem", keys: [[COMMAND, "."], ["Esc"]] },
      { word: "scItemRead", keys: [["U"]] },
      { word: "scItemClear", keys: [["C"]] },
      { word: "scItemSave", keys: [["A"]] },
      { word: "scItemRemind", keys: [["M"]] },
      { word: "scItemSnooze", keys: [["S"]] },
      { word: "scItemForward", keys: [["F"]] },
      { word: "scItemPick", keys: [["X"]] },
      { word: "scPickedRead", keys: [[OPTION, "U"]] },
      { word: "scPickedClear", keys: [[OPTION, "C"]] },
    ],
  },
  {
    // A file put in the box written in (useShortcuts.ts).
    word: "scFilesGroup",
    rows: [{ word: "addFile", keys: [[COMMAND, "O"]] }, { word: "snippetMake", keys: [["Shift", COMMAND, "Enter"]] }],
  },
];

function Caps({ t, keys, and }: { t: Words; keys: string[][]; and?: boolean }) {
  return (
    <span className="m-caps">
      {keys.map((set, index) => (
        <span key={index} className="m-caps-set">
          {index > 0 && <span className="m-caps-or">{t(and ? "scAnd" : "scOr")}</span>}
          {set.map((cap) => (
            <kbd key={cap} className="m-cap">{cap}</kbd>
          ))}
        </span>
      ))}
    </span>
  );
}

export function ShortcutsPane(props: { t: Words; onClose: () => void; onRun: (what: Run) => void }) {
  const { t } = props;
  const [query, setQuery] = useState("");
  const field = useRef<HTMLInputElement>(null);
  useEffect(() => void field.current?.focus(), []);
  const wanted = query.trim().toLowerCase();
  // The keys as the reader's layout has them (환경설정 › 언어 및 지역), drawn anew as it changes.
  useMyPref("keyboard_layout");
  const brackets = hasBrackets();
  // On a Mac the rail's tabs have a key each, by their place, at the head of the navigation.
  const tabs = railOrder(useMyPref("nav_tabs"));
  const railRows: Row[] = MAC ? [...tabs.map((tab, at): Row => ({ word: TAB_WORDS[tab], keys: [["Ctrl", String(at + 1)]] })), { word: "scMoreMenu", keys: [["Ctrl", "0"]] }] : [];
  const groups = GROUPS.map((group) => (group.word === "scNavigation" ? { ...group, rows: [...railRows, ...group.rows] } : group));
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
            <Caps t={t} keys={[[COMMAND, paneKey()]]} /> {t("scToggle")}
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
                  {row.run ? (
                    <button type="button" className="m-shortcut-link" onClick={() => (row.run === "unreads" ? broadcast({ type: "open_unreads" }) : row.run && props.onRun(row.run))}>
                      {t(row.word)}
                    </button>
                  ) : (
                    <span className="m-shortcut-what">{t(row.word)}</span>
                  )}
                  <Caps t={t} keys={brackets ? row.keys : row.keys.filter((set) => !set.includes("[") && !set.includes("]"))} and={row.and} />
                </div>
              ))}
            </section>
          );
        })}
      </div>
    </aside>
  );
}

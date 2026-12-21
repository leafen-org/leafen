// A conversation's details' 탭, as Slack's "탭 관리": its tabs in their order
// — the messages first, "캔버스 추가" while it has no canvas, then each tab
// that shows, to move up or down, and under them the built-in ones said
// hidden, which stay where they are — a built-in one to show or hide, and
// "New Tab" opening the tab row's + menu.

import { act } from "./act";
import { callMethod, list } from "./api";
import { useChannelRules } from "./channelRules";
import { EmojiWords } from "./EmojiFace";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { tabRows, type TabRow } from "./tabOrder";
import { folderNamed } from "./useFolders";
import { useTabs } from "./useTabs";
import type { Words } from "./words";
import { useChannelWorkflowCount } from "./workflow/ChannelWorkflows";
import { ReadFailed } from "./FailedLine";
import { useRead } from "./useRead";

export function TabsManager(o: { t: Words; channel: string; onNewTab: () => void }) {
  const { t, channel } = o;
  // Read alone by who may not change them.
  const { mayTab } = useChannelRules(channel);
  const kept = useTabs(channel);
  const workflows = useChannelWorkflowCount(channel);
  const pinned = useRead<unknown>(`pins ${channel}`, async () => {
    const answer = await callMethod("pins.list", { channel });
    const items = list(answer, "items");
    return items ? { items, next: "" } : { why: answer.ok ? "network" : answer.error };
  });
  // Not known, it isn't said to be hidden for having none.
  const rows = tabRows(kept, { pins: !pinned.known || pinned.items.length > 0, workflows: workflows > 0, files: kept.hasFiles });
  // How many show: those move among themselves.
  const shown = rows.filter((row) => !("builtIn" in row) || row.shown).length;
  const canvases = kept.tabs.some((one) => one.type === "canvas");
  const words = { pins: [I.Pin, t("tabPins")], workflows: [I.Workflow, t("wfWorkflows")], files: [I.Files, t("tabFilesLinks")] } as const;
  // Moved: every row's key in its new order (a built-in one not kept by its kind).
  const move = (at: number, by: number) => {
    const keys = rows.map((row) => row.key);
    const [one] = keys.splice(at, 1);
    keys.splice(at + by, 0, one!);
    void act("conversations.tabs.reorder", { channel, tab_ids: keys.join(",") });
  };
  const line = (row: TabRow, at: number) => {
    const builtIn = "builtIn" in row ? row : null;
    const Icon = builtIn ? words[builtIn.builtIn][0] : "folder" in row ? I.Folder : "tab" in row && row.tab.type === "list" ? I.ListTable : I.Canvas;
    const name = builtIn ? words[builtIn.builtIn][1] : "folder" in row ? folderNamed(t, row.folder.title) : "tab" in row ? row.tab.label || row.tab.title || t("untitled") : "";
    return (
      <div key={row.key} className="m-tabs-manager-row">
        <Icon size={16} />
        <span className="m-tabs-manager-name"><EmojiWords text={name} /></span>
        {builtIn && !builtIn.shown && <span className="m-dim">{t("tabHiddenNote")}</span>}
        {mayTab && <span className="m-tabs-manager-tools">
          {builtIn && (
            <button type="button" className="m-icon-button" aria-label={t(builtIn.shown ? "tabHide" : "tabShow")} title={t(builtIn.shown ? "tabHide" : "tabShow")}
              onClick={() => void act("conversations.tabs.setHidden", { channel, type: builtIn.builtIn, hidden: String(builtIn.shown) })}>
              {builtIn.shown ? <I.EyeOff size={16} /> : <I.Eye size={16} />}
            </button>
          )}
          <button type="button" className="m-icon-button" aria-label={t("tabsMoveUp")} title={t("tabsMoveUp")} disabled={at === 0 || at >= shown} onClick={() => move(at, -1)}>
            <I.ArrowUp size={16} />
          </button>
          <button type="button" className="m-icon-button" aria-label={t("tabsMoveDown")} title={t("tabsMoveDown")} disabled={at >= shown - 1} onClick={() => move(at, 1)}>
            <I.ArrowDown size={16} />
          </button>
        </span>}
      </div>
    );
  };
  return (
    <div className="m-card m-tabs-manager">
      <strong>{t("tabsManage")}</strong>
      <p className="m-dim">{t("tabsManageHelp")}</p>
      <div className="m-tabs-manager-row"><I.Thread size={16} /><span className="m-tabs-manager-name">{t("tabMessages")}</span></div>
      {!canvases && <div className="m-tabs-manager-row"><I.Canvas size={16} /><span className="m-tabs-manager-name">{t("tabAddCanvas")}</span></div>}
      {pinned.why && <ReadFailed t={t} why={pinned.why} words={t("pinsFailed")} onRetry={pinned.again} />}
      {rows.map(line)}
      {mayTab && <button type="button" className="m-plain m-small m-tabs-manager-new" onClick={() => (o.onNewTab(), broadcast({ type: "open_tab_menu", channel }))}>
        <I.Plus size={14} />
        {t("tabsNew")}
      </button>}
    </div>
  );
}

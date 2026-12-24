// Taking a tab off a conversation's top. A canvas or a list found nowhere else
// in it may be taken from its people with its tab: whoever may share it is
// asked first, in a channel and in a direct message with others alike. Anything else goes at once, and stays with those
// it is shared with.
import { useState } from "react";

import { act } from "./act";
import { callMethod } from "./api";
import { Confirm } from "./Confirm";
import { broadcast } from "./liveBus";
import type { Tab } from "./useTabs";
import type { Words } from "./words";
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";

// Whether the channel's people have it by this tab alone, and the reader may take it from them.
async function byTabAlone(channel: string, tab: Tab): Promise<boolean> {
  if (tab.type === "file") return false;
  const [file, may] = await Promise.all([
    callMethod("files.info", { file: tab.file }),
    tab.type === "canvas"
      // quiet: not read, nothing is asked: the tab alone goes, and its people keep it.
      ? callMethod("canvases.info", { canvas_id: tab.file }).then((answer) => answer.ok && answer.canvas.can_share && answer.canvas.access !== "read")
      // quiet: as above.
      : callMethod("slackLists.info", { list_id: tab.file }).then((answer) => answer.ok && answer.list.can_share !== false && answer.list.access !== "read"),
  ]);
  if (!may || !file.ok) return false;
  const shares = file.file.shares;
  const here = [...(shares?.public?.[channel] ?? []), ...(shares?.private?.[channel] ?? [])];
  return !here.some((one) => one.ts);
}

// Whether anyone but the reader is in a direct message.
async function withOthers(channel: string): Promise<boolean> {
  // quiet: not read, nothing is asked, as above.
  const answer = await callMethod("conversations.members", { channel, limit: "2" });
  return answer.ok && answer.members.length > 1;
}

/** remove takes a tab off, asking about its people first where that is asked; window is that question. ruled: a channel, which
 * where names; else a direct message. */
export function useTabRemove(o: { t: Words; channel: string; ruled: boolean; where: string }) {
  const { t, channel } = o;
  const [asked, setAsked] = useState<Tab | null>(null);
  const [going, setGoing] = useState("");
  const take = async (tab: Tab, people: boolean) => {
    setAsked(null);
    if (!(await act("conversations.tabs.remove", { channel, tab_id: tab.id }))) return;
    broadcast({ type: "tab_gone", channel, view: `${tab.type}:${tab.file}` });
    if (people && tab.type === "canvas") await act("canvases.access.delete", { canvas_id: tab.file, channel_ids: channel });
    else if (people) await act("slackLists.access.delete", { list_id: tab.file, channel_ids: channel });
  };
  const remove = async (tab: Tab) => {
    setGoing(tab.id);
    const ask = (await byTabAlone(channel, tab)) && (o.ruled || (await withOthers(channel)));
    setGoing("");
    if (ask) setAsked(tab);
    else await take(tab, false);
  };
  const window = asked && (
    <Confirm t={t} title={t(asked.type === "list" ? "tabPeopleListAsk" : "tabPeopleCanvasAsk")} yes={t("tabPeopleTake")} no={t("tabPeopleKeep")}
      onNo={() => void take(asked, false)} onYes={() => void take(asked, true)} onClose={() => setAsked(null)}>
      <p>{o.ruled ? sentencePlaces({ where: <strong>{o.where}</strong> }, (at) => t("tabPeopleHelp", at)) : t("tabPeopleTalkHelp")}</p>
    </Confirm>
  );
  return { remove, going, window };
}

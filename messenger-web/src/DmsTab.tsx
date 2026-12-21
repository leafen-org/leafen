// The DMs tab, as Slack's: in the sidebar's place a list of the reader's
// direct and group direct messages, the newest first — each with its
// picture, name, when its newest message came and that message's words —
// with its head's menu (DmsHead.tsx — VIPs, whose to show), "읽지 않은 항목"
// (unread alone), "DM 찾기...", a new message and the "빠진 사람은
// 없나요?" card; the right side the picked conversation.
import { useState } from "react";

import { DmsHeadMenu, MissingCard, type DmsWho } from "./DmsHead";
import { DmRow, useDms } from "./dmRows";
import type { Conversation, Group, Person } from "./Frame";
import { useGuest } from "./guest";
import * as I from "./icons";
import { ReadEnd } from "./ReadEnd";
import { IconButton } from "./ui";
import type { Words } from "./words";

export function useDmsTab(o: {
  t: Words;
  language: string;
  me: Person | null;
  names: Record<string, string>;
  current: Conversation | null;
  groups: Group[];
  people: Person[];
  open: (conversation: Conversation) => void;
  onCompose: () => void;
}) {
  const { t } = o;
  const [on, setOn] = useState(false);
  const [unreadOnly, setUnreadOnly] = useState(false);
  const [find, setFind] = useState("");
  const [who, setWho] = useState<DmsWho>("all");
  const guest = useGuest();
  const { items, read } = useDms({ ...o, on }, unreadOnly, find, who);
  const list = on ? (
    <div className="m-dms">
      <div className="m-dms-head">
        <DmsHeadMenu t={t} who={who} onWho={setWho} />
        <label className="m-switch">
          <span>{t("unreadOnly")}</span>
          <input type="checkbox" role="switch" checked={unreadOnly} onChange={(event) => setUnreadOnly(event.target.checked)} />
        </label>
        <IconButton label={t("newMessage")} onClick={o.onCompose}><I.Compose size={18} /></IconButton>
      </div>
      <label className="m-dms-find">
        <I.Search size={14} />
        <input value={find} placeholder={t("findDms")} onChange={(event) => setFind(event.target.value)} />
      </label>
      {!guest && <MissingCard t={t} />}
      <div className="m-dms-list" role="list">
        {items.map((item) => <DmRow key={item.raw.channel.id} of={o} item={item} open={o.current?.id === item.raw.channel.id} onOpen={o.open} />)}
        <ReadEnd t={t} read={read} words={t("dmsFailed")} />
      </div>
    </div>
  ) : undefined;
  return { on, show: () => setOn(true), hide: () => setOn(false), list };
}

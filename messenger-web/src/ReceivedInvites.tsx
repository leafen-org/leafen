// The channel invitations other organizations sent the reader by name, listed
// in the External tab: each joined here, or ignored — it goes, its sender told
// nothing — and then, if one likes, whoever sent it blocked: no invitation of
// theirs comes again until one lets them (환경설정 › 비공개 및 가시성,
// BlockedInvites).
import { useState } from "react";

import { AT, ChannelWords } from "./channelMark";
import { acted } from "./act";
import { callMethod } from "./api";
import { Confirm } from "./Confirm";
import type { ConnectInvite } from "./connectWire.generated";
import { whyWords } from "./FailedLine";
import { broadcast } from "./liveBus";
import { ShareWhy } from "./ShareWhy";
import type { Words } from "./words";

export type Incoming = ConnectInvite;

const from = (one: Incoming) => ({ person: one.invite.inviting_user?.name ?? "", team: one.invite.inviting_team?.name ?? "" });

/** The invitations that wait, and those just ignored with their sender still
 * to block; changed is called as one is taken or ignored. */
export function ReceivedInvites(props: { t: Words; list: Incoming[]; changed: () => void }) {
  const { t, list, changed } = props;
  const [why, setWhy] = useState("");
  const [ignored, setIgnored] = useState<Incoming[]>([]);
  const [blocking, setBlocking] = useState<Incoming | null>(null);
  const [blockWhy, setBlockWhy] = useState("");
  const join = async (one: Incoming) => {
    const answer = await acted("conversations.acceptSharedInvite", { invite_id: one.invite.id });
    if (!answer.ok) return setWhy(answer.error);
    changed();
    const channel = String(answer.channel_id ?? "");
    if (channel) setTimeout(() => broadcast({ type: "open_message", channel }), 600);
  };
  // Its line turns at once, and comes back as it was where the server refuses.
  const ignore = async (one: Incoming) => {
    setIgnored((now) => [...now, one]);
    const answer = await acted("conversations.ignoreSharedInvite", { invite_id: one.invite.id });
    if (answer.ok) return changed();
    setIgnored((now) => now.filter((other) => other !== one));
    setWhy(answer.error);
  };
  const block = async (one: Incoming) => {
    const answer = await callMethod("conversations.ignoreSharedInvite", { invite_id: one.invite.id, block: "true" });
    if (!answer.ok) return setBlockWhy(answer.error);
    setBlocking(null);
    setIgnored((now) => now.filter((other) => other !== one));
    changed();
  };
  const gone = new Set(ignored.map((one) => one.invite.id));
  return (
    <>
      {ignored.map((one) => (
        <div key={one.invite.id} className="m-connect-incoming" role="status">
          <p className="m-dim">{t("connectIgnored", { person: from(one).person })}</p>
          <button type="button" className="m-link-button" onClick={() => (setBlockWhy(""), setBlocking(one))}>{t("connectBlock")}</button>
        </div>
      ))}
      {list.filter((one) => !gone.has(one.invite.id)).map((one) => (
        <div key={one.invite.id} className="m-connect-incoming">
          <div>
            <strong><ChannelWords said={`# ${AT}`} name={one.channel?.name ?? ""} locked={one.channel?.is_private} /></strong>
            <p className="m-dim">{t("connectIncomingFrom", from(one))}</p>
            {one.invite.message && <p className="m-connect-note">{one.invite.message}</p>}
          </div>
          <span className="m-connect-answers">
            <button type="button" className="m-plain" onClick={() => void ignore(one)}>{t("connectIgnore")}</button>
            <button type="button" className="m-green" onClick={() => void join(one)}>{t("connectTakeJoin")}</button>
          </span>
        </div>
      ))}
      {why && <ShareWhy t={t} why={why} />}
      {blocking && (
        <Confirm t={t} title={t("connectBlockAsk")} help={blockWhy ? whyWords(t, blockWhy) : t("connectBlockHelp", from(blocking))} yes={t("connectBlockYes")} danger
          onClose={() => setBlocking(null)} onYes={() => void block(blocking)} />
      )}
    </>
  );
}

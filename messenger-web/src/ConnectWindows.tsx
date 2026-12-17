// Channels shared with another Leafen server, as Slack Connect: taking an
// invitation by its link (the sidebar's "채널 추가 › 초대 링크로 참여"), and,
// for one who opens a link on the inviting server itself, how to take it.
import { copyText } from "@leafen/shared-web/copyText";
import { useEffect, useState } from "react";

import { acted } from "./act";
import { answerShare } from "./askShare";
import { callMethod } from "./api";
import { Over } from "./Confirm";
import { ShareWhy } from "./ShareWhy";
import * as I from "./icons";
import { broadcast, useLive } from "./liveBus";
import type { Words } from "./words";
import { ReadFailed } from "./FailedLine";

type Incoming = { invite: { id: string; inviting_team?: { name?: string }; inviting_user?: { name?: string }; message?: string }; channel?: { name?: string } };

const watchers = new Set<(count: number) => void>();
let incomingCount = 0;

/** How many channel invitations from other organizations wait for the reader. */
export function useIncomingInvites(ready: boolean): number {
  const [count, setCount] = useState(incomingCount);
  useEffect(() => {
    watchers.add(setCount);
    if (ready) void readIncoming();
    return () => void watchers.delete(setCount);
  }, [ready]);
  useLive((event) => {
    if (event.type === "connect_invite_received" || event.type === "hello") void readIncoming();
  });
  return count;
}

// Why they couldn't be read, for what couldn't: what was counted stays.
async function readIncoming(): Promise<Incoming[] | string> {
  const answer = await callMethod("conversations.listConnectInvites", {});
  if (!answer.ok) return answer.error;
  const incoming = (answer.invites as (Incoming & { direction: string })[]).filter((one) => one.direction === "incoming");
  incomingCount = incoming.length;
  watchers.forEach((look) => look(incomingCount));
  return incoming;
}

export function ConnectWindows({ t }: { t: Words }) {
  const [taking, setTaking] = useState<string | null>(null);
  const [opened, setOpened] = useState<string | null>(null);
  const [listing, setListing] = useState(false);
  const [asking, setAsking] = useState<"" | "file" | "canvas">("");
  useLive((event) => {
    if (event.type === "ask_external_share") setAsking(event.kind === "canvas" ? "canvas" : "file");
    if (event.type === "open_connect_accept") setTaking("");
    if (event.type === "connect_link") setOpened(String(event.link));
    if (event.type === "open_connect_invites") setListing(true);
  });
  return (
    <>
      {listing && <IncomingInvites t={t} onClose={() => setListing(false)} />}
      {asking && (
        <Over onClose={() => (answerShare(false), setAsking(""))}>
          <div className="m-modal m-edit-dialog" role="dialog" aria-label={t(asking === "canvas" ? "shareCanvasOutsideTitle" : "shareFileOutsideTitle")} onClick={(event) => event.stopPropagation()}>
            <h2>{t(asking === "canvas" ? "shareCanvasOutsideTitle" : "shareFileOutsideTitle")}</h2>
            <p>{t(asking === "canvas" ? "shareCanvasOutsideBody" : "shareFileOutsideBody")}</p>
            <div className="m-modal-buttons">
              <button type="button" className="m-plain" onClick={() => (answerShare(false), setAsking(""))}>{t("cancel")}</button>
              <button type="button" className="m-green" onClick={() => (answerShare(true), setAsking(""))}>{t("shareOutsideGo")}</button>
            </div>
          </div>
        </Over>
      )}
      {taking !== null && <TakeInvite t={t} link={taking} onClose={() => setTaking(null)} />}
      {opened !== null && (
        <Over onClose={() => setOpened(null)}>
          <div className="m-modal m-edit-dialog" role="dialog" aria-label={t("connectLinkTitle")} onClick={(event) => event.stopPropagation()}>
            <div className="m-dialog-head">
              <h2>{t("connectLinkTitle")}</h2>
              <button type="button" className="m-icon-button" aria-label={t("close")} onClick={() => setOpened(null)}><I.Close size={18} /></button>
            </div>
            <p>{t("connectLinkBody")}</p>
            <div className="m-name-field"><input readOnly value={opened} onFocus={(event) => event.target.select()} /></div>
            <div className="m-modal-buttons">
              <button type="button" className="m-plain" onClick={() => void copyText(opened)}>{t("copyLink")}</button>
              <button type="button" className="m-green" onClick={() => (setTaking(opened), setOpened(null))}>{t("connectTakeHere")}</button>
            </div>
          </div>
        </Over>
      )}
    </>
  );
}

/** Joining a channel another server shares, by its invitation's link. */
function TakeInvite({ t, link: given, onClose }: { t: Words; link: string; onClose: () => void }) {
  const [link, setLink] = useState(given);
  const [name, setName] = useState("");
  const [why, setWhy] = useState("");
  const [going, setGoing] = useState(false);
  const take = async () => {
    setGoing(true);
    const answer = await acted("conversations.acceptSharedInvite", { link: link.trim(), ...(name.trim() ? { channel_name: name.trim() } : {}) });
    setGoing(false);
    if (!answer.ok) return setWhy(answer.error);
    onClose();
    const channel = String(answer.channel_id ?? "");
    if (channel) setTimeout(() => broadcast({ type: "open_message", channel }), 600);
  };
  return (
    <Over onClose={onClose}>
      <div className="m-modal m-edit-dialog" role="dialog" aria-label={t("connectTakeTitle")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("connectTakeTitle")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={18} /></button>
        </div>
        <p className="m-dialog-sub">{t("connectTakeBody")}</p>
        <label className="m-field-label" htmlFor="connect-link">{t("connectTakeLink")}</label>
        <div className="m-name-field"><input id="connect-link" autoFocus value={link} onChange={(event) => setLink(event.target.value)} /></div>
        <label className="m-field-label" htmlFor="connect-name">{t("connectTakeName")}</label>
        <div className="m-name-field"><input id="connect-name" value={name} placeholder={t("connectTakeNameHint")} onChange={(event) => setName(event.target.value)} /></div>
        {why && <ShareWhy t={t} why={why} />}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={!link.trim() || going} onClick={() => void take()}>{t("connectTakeJoin")}</button>
        </div>
      </div>
    </Over>
  );
}

/** The channel invitations other organizations sent the reader by name:
 * each joined here, under its name there or another. */
function IncomingInvites({ t, onClose }: { t: Words; onClose: () => void }) {
  const [list, setList] = useState<Incoming[] | null>(null);
  const [why, setWhy] = useState("");
  const [failed, setFailed] = useState("");
  const read = async () => {
    const got = await readIncoming();
    setFailed(typeof got === "string" ? got : "");
    if (typeof got !== "string") setList(got);
  };
  useEffect(() => void read(), []);
  const join = async (one: Incoming) => {
    const answer = await acted("conversations.acceptSharedInvite", { invite_id: one.invite.id });
    if (!answer.ok) return setWhy(answer.error);
    void read();
    const channel = String(answer.channel_id ?? "");
    if (channel) setTimeout(() => broadcast({ type: "open_message", channel }), 600);
  };
  return (
    <Over onClose={onClose}>
      <div className="m-modal m-edit-dialog" role="dialog" aria-label={t("connectIncomingTitle")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("connectIncomingTitle")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={18} /></button>
        </div>
        {failed
          ? <ReadFailed t={t} why={failed} words={t("connectIncomingFailed")} onRetry={() => void read()} />
          : list === null ? <p className="m-dim">{t("kitLoading")}</p> : list.length === 0 ? <p className="m-dim">{t("connectIncomingNone")}</p> : list.map((one) => (
          <div key={one.invite.id} className="m-connect-incoming">
            <div>
              <strong># {one.channel?.name ?? ""}</strong>
              <p className="m-dim">{t("connectIncomingFrom", { person: one.invite.inviting_user?.name ?? "", team: one.invite.inviting_team?.name ?? "" })}</p>
              {one.invite.message && <p className="m-connect-note">{one.invite.message}</p>}
            </div>
            <button type="button" className="m-green" onClick={() => void join(one)}>{t("connectTakeJoin")}</button>
          </div>
        ))}
        {why && <ShareWhy t={t} why={why} />}
      </div>
    </Over>
  );
}

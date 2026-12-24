// A channel's link for other organizations, "링크 공유": its window says anyone
// who has it may post and invite coworkers, for 14 days, and each Copy link
// makes a new one and copies it — kept on the server as a hash, the link is
// given then alone. The channel then hears it was made (to the reader alone,
// with its Copy link) and the box offers a word to the partners who come: the
// band above it, until closed or a message goes, and while the box is empty its
// chip that writes a greeting in it. On a server only this computer opens, the
// window says so above its button, as every messenger window that hands a link
// on does.
import { boldWords } from "@leafen/shared-web/sentencePlaces";
import { useState, useSyncExternalStore, type RefObject } from "react";
import { copyText } from "@leafen/shared-web/copyText";

import { AT, channelText, ChannelWords, useChannelLocked } from "./channelMark";
import { callMethod } from "./api";
import { Over } from "./Confirm";
import { caretInto, escapeHTML } from "./editing";
import { emojiChar } from "./emoji";
import { whyWords } from "./FailedLine";
import { GuideLink } from "./guide";
import * as I from "./icons";
import { useSignedInID } from "./kept";
import { useLive } from "./liveBus";
import { ReachLine } from "./ReachLine";
import { sayAlone } from "./remind";
import type { Words } from "./words";

// The channels whose band shows, as the reader made a link in them.
const banded = new Set<string>();
const watching = new Set<() => void>();
const told = () => watching.forEach((look) => look());
const watch = (look: () => void) => (watching.add(look), () => void watching.delete(look));

export function ShareLinkWindow({ t, channel, onClose }: { t: Words; channel: { id: string; name: string }; onClose: () => void }) {
  const [busy, setBusy] = useState(false);
  const [copied, setCopied] = useState(false);
  const [failed, setFailed] = useState("");
  const locked = useChannelLocked(channel.id);
  const make = async () => {
    setBusy(true);
    setFailed("");
    const answer = await callMethod("conversations.inviteSharedLink", { channel: channel.id }).catch(() => ({ ok: false as const, error: "fetch_failed" }));
    setBusy(false);
    if (!answer.ok) return setFailed(whyWords(t, answer.error));
    const url = String(answer.url);
    if (await copyText(url)) {
      setCopied(true);
      window.setTimeout(() => setCopied(false), 2000);
    }
    sayAlone(channel.id, t("shareLinkMade", { channel: `<#${channel.id}>` }), { kind: "shareLink", url });
    banded.add(channel.id);
    told();
  };
  return (
    <Over onClose={onClose}>
      <div className="m-modal m-edit-dialog m-share-link" role="dialog" aria-label={channelText(t("shareLinkTitle", { channel: `# ${AT}` }), channel.name, locked)} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2><ChannelWords said={t("shareLinkTitle", { channel: `# ${AT}` })} name={channel.name} locked={locked} size={18} /></h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}>
            <I.Close size={18} />
          </button>
        </div>
        <p>
          <strong>{t("shareLinkAnyone")}</strong> {t("shareLinkExpires")} <GuideLink to="channels-with-other-organizations">{t("learnMore")}</GuideLink>
        </p>
        {failed && <p className="m-field-error" role="alert">{failed}</p>}
        <ReachLine />
        <div className="m-modal-buttons">
          <span className="m-share-link-copy">
            {copied && <span className="m-share-link-tip" role="status">{t("shareLinkCopied")}</span>}
            <button type="button" className="m-plain" disabled={busy} aria-busy={busy} onClick={() => void make()}>
              <I.LinkIcon size={16} /> {t("shareLinkCopy")}
            </button>
          </span>
        </div>
      </div>
    </Over>
  );
}

/** The band above the box once a link is made: a word now, for the partners who come; closed, or
 * gone as the reader writes there. */
export function ShareLinkBand({ t, channel }: { t: Words; channel: string }) {
  const shown = useSyncExternalStore(watch, () => banded.has(channel));
  const me = useSignedInID();
  const close = () => (banded.delete(channel), told());
  useLive((event) => {
    if (shown && event.type === "message" && event.channel === channel && event.user === me) close();
  });
  if (!shown) return null;
  return (
    <div className="m-share-band" role="status">
      <span><span aria-hidden="true">💬 </span>{boldWords(t("shareBand"))}</span>
      <button type="button" className="m-icon-button" aria-label={t("close")} onClick={close}><I.Close size={16} /></button>
    </div>
  );
}

/** The chip in the empty box while the band shows: pressed, it writes a greeting for the partners
 * in the box — 👋 first, its [blanks] bold —, the caret after it. */
export function ShareGreeting({ t, channel, box, onFilled }: { t: Words; channel: string; box: RefObject<HTMLDivElement | null>; onFilled: () => void }) {
  const shown = useSyncExternalStore(watch, () => banded.has(channel));
  if (!shown) return null;
  const wave = emojiChar("wave") ?? "\u{1F44B}";
  const fill = () => {
    const editor = box.current;
    if (!editor) return;
    const lines = t("shareGreetText").split("\n");
    editor.innerHTML = lines
      .map((line, at) => {
        const words = escapeHTML(line).replace(/\[[^\]]+\]/g, "<b>$&</b>");
        return `<div data-kind="p">${at === 0 ? `<span data-emoji="wave" contenteditable="false">${wave}</span>\u200b ` : ""}${words || "<br>"}</div>`;
      })
      .join("");
    editor.focus();
    caretInto(editor.lastElementChild as HTMLElement);
    onFilled();
  };
  return (
    <button type="button" className="m-share-greet" onMouseDown={(event) => event.preventDefault()} onClick={fill}>
      <span aria-hidden="true">{wave}</span>
      <span className="m-share-greet-words">{t("shareGreetChip")}</span>
    </button>
  );
}

// Direct messages with someone of another organization by their email
// (Slack's "외부 사람들과의 메시지"): an invitation goes, mailed where the
// server mails, its link the inviter's to send besides; taken in their own
// messenger, the conversation opens on both sides.
import { useState } from "react";
import { copyText } from "@leafen/shared-web/copyText";
import { callMethod } from "./api";
import { Over } from "./Confirm";
import * as I from "./icons";
import { ShareWhy } from "./ShareWhy";
import type { Words } from "./words";

export function OutsideDM({ t, email: given, onClose }: { t: Words; email: string; onClose: () => void }) {
  const [email, setEmail] = useState(given);
  const [typed, setTyped] = useState("");
  const [why, setWhy] = useState("");
  const [going, setGoing] = useState(false);
  const [link, setLink] = useState("");
  const send = async () => {
    setGoing(true);
    const answer = await callMethod("conversations.inviteSharedDM", { email });
    setGoing(false);
    if (!answer.ok) return setWhy(answer.error);
    setLink(String(answer.url ?? ""));
  };
  if (link) {
    return (
      <Over onClose={onClose}>
        <div className="m-modal m-edit-dialog" role="dialog" aria-label={t("outsideDMSent")} onClick={(event) => event.stopPropagation()}>
          <div className="m-dialog-head">
            <h2>{t("outsideDMSent")}</h2>
            <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={18} /></button>
          </div>
          <p>{t("outsideDMSentBody", { email })}</p>
          <div className="m-connect-link">
            <div className="m-name-field"><input readOnly value={link} onFocus={(event) => event.target.select()} /></div>
            <button type="button" className="m-plain" onClick={() => void copyText(link)}>{t("copyLink")}</button>
          </div>
          <div className="m-modal-buttons"><button type="button" className="m-green" onClick={onClose}>{t("done")}</button></div>
        </div>
      </Over>
    );
  }
  return (
    <Over onClose={onClose}>
      <div className="m-modal m-edit-dialog m-outside-dm" role="dialog" aria-label={t("outsideDMTitle")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("outsideDMTitle")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={18} /></button>
        </div>
        <p>{t("outsideDMBody")}</p>
        <div className="m-name-field m-outside-dm-field">
          {email ? (
            <span className="m-chip">
              <I.Send size={14} />
              <strong>{email}</strong>
              <button type="button" aria-label={t("close")} onClick={() => setEmail("")}><I.Close size={12} /></button>
            </span>
          ) : (
            <input autoFocus value={typed} placeholder={t("outsideDMPlaceholder")} onChange={(event) => setTyped(event.target.value)}
              onKeyDown={(event) => {
                if (event.key === "Enter" && /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(typed.trim())) (setEmail(typed.trim()), setTyped(""));
              }} />
          )}
        </div>
        {why && <ShareWhy t={t} why={why} />}
        <div className="m-modal-buttons">
          <button type="button" className="m-green" disabled={!email || going} onClick={() => void send()}>{t("outsideDMSend")}</button>
        </div>
      </div>
    </Over>
  );
}

// The invite window's "초대 링크" tab: one's own link to copy — said done in a
// tip over the button with how long it still works —, its menu's QR code (a
// window of the picture and how to use it; Esc there closes the invite window
// too) and its settings ("초대 설정"). On a server only its computer or its
// network opens, a line under the link says who can open it, in the words every
// app's sharing windows say it (shared-web serverFacts.ts), and to the server's
// administrator the way to let others.
import { useEffect, useRef, useState } from "react";

import { copyImage } from "@leafen/shared-web/copyImage";
import { copyText } from "@leafen/shared-web/copyText";
import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import { acted } from "./act";
import { Over } from "./Confirm";
import * as I from "./icons";
import type { InviteLinkAnswer } from "./invitesWire.generated";
import { ReachLine } from "./ReachLine";
import { SelectField } from "./SelectField";
import type { Words } from "./words";

// One's own invite link, as the server says it: its whole address ("" when
// turned off), until when it works (0 for ever), whether its maker hears of
// who comes in by it.
export type Link = { address: string; expires: number; notify: boolean };

function linkOf(answer: InviteLinkAnswer): Link {
  return { address: answer.link ? `${linkOrigin()}${String(answer.link)}` : "", expires: Number(answer.date_expires ?? 0), notify: answer.notify !== false };
}

function daysLeft(expires: number): number {
  return Math.max(1, Math.ceil((expires * 1000 - Date.now()) / 86_400_000));
}

// How long the tip over Copy stays.
const COPIED_TIP = 2500;

export function LinkTab(props: { t: Words; workspace: string; onSettings: (link: Link) => void; given?: Link; onCloseAll: () => void }) {
  const { t } = props;
  const [link, setLink] = useState<Link | null>(props.given ?? null);
  const [picture, setPicture] = useState("");
  const [menu, setMenu] = useState(false);
  const [copied, setCopied] = useState(false);
  const tip = useRef(0);
  // The QR code's window, once it was copied or couldn't be.
  const [shown, setShown] = useState<"copied" | "not" | null>(null);
  const read = async (args: Record<string, string> = {}) => {
    const answer = await acted("users.invites.link", args);
    if (answer.ok) setLink(linkOf(answer));
  };
  useEffect(() => void (props.given || read()), []);
  useEffect(() => () => window.clearTimeout(tip.current), []);
  const address = link?.address ?? "";
  useEffect(() => {
    if (!address) return setPicture("");
    let alive = true;
    void import("qrcode").then((qr) => qr.toDataURL(address, { margin: 1, width: 360 })).then((url) => alive && setPicture(url), () => undefined);
    return () => {
      alive = false;
    };
  }, [address]);
  // From the press itself, by the one way pictures are copied; one the
  // browser won't take says so in the window, to copy or save by hand.
  const copyPicture = () => {
    const png = fetch(picture).then((answer) => answer.blob());
    void copyImage(png).then((copied) => setShown(copied ? "copied" : "not"));
  };
  const copyLink = () => {
    void copyText(address).then((done) => {
      if (!done) return;
      window.clearTimeout(tip.current);
      setCopied(true);
      tip.current = window.setTimeout(() => setCopied(false), COPIED_TIP);
    });
  };
  const days = link?.expires ? daysLeft(link.expires) : 0;
  return (
    <div className="m-invite-link">
      <p>{t("inviteLinkHelp", { workspace: props.workspace })}</p>
      <div className="m-invite-link-row">
        <input className="m-invite-address" readOnly value={address} aria-label={t("inviteLinkWord")} placeholder={link && !address ? t("inviteLinkOff") : ""} onFocus={(event) => event.target.select()} />
        <span className="m-menu-holder m-invite-copy">
          {copied && <span className="m-copied-tip" role="status">{days > 0 ? t("inviteLinkCopiedFor", { days, count: days }) : t("inviteLinkCopied")}</span>}
          <button type="button" className="m-green" disabled={!address} onClick={copyLink}><I.Copy size={20} /> {t("copy")}</button>
          <button type="button" className="m-green" aria-label={t("inviteMoreOptions")} aria-expanded={menu} disabled={!link} onClick={() => setMenu(!menu)}><I.Caret size={16} /></button>
          {menu && (
            <>
              <div className="m-menu-catch" role="presentation" onClick={() => setMenu(false)} />
              <div className="m-menu" role="menu">
                <button type="button" role="menuitem" disabled={!picture} onClick={() => (setMenu(false), copyPicture())}><span>{t("copyQr")}</span></button>
                {address ? (
                  <button type="button" role="menuitem" onClick={() => (setMenu(false), link && props.onSettings(link))}><span>{t("inviteLinkSettings")}</span></button>
                ) : (
                  <button type="button" role="menuitem" onClick={() => (setMenu(false), void read({ renew: "true" }))}><span>{t("inviteLinkAnew")}</span></button>
                )}
              </div>
            </>
          )}
        </span>
      </div>
      <ReachLine shown={Boolean(address)} />
      {shown && (
        <Over onClose={() => setShown(null)}>
          <div
            className="m-modal m-qr-window"
            role="dialog"
            aria-label={t(shown === "copied" ? "qrCopiedTitle" : "qrNotCopiedTitle")}
            onClick={(event) => event.stopPropagation()}
            // Esc here closes the invite window as well.
            onKeyDown={(event) => event.key === "Escape" && (event.preventDefault(), event.stopPropagation(), setShown(null), props.onCloseAll())}
          >
            <div className="m-dialog-head">
              <h2>
                {shown === "copied" && <I.CheckCircle size={20} filled className="m-qr-copied" />}
                <span>{t(shown === "copied" ? "qrCopiedTitle" : "qrNotCopiedTitle")}</span>
                {shown === "copied" && days > 0 && <small> — {t("qrExpires", { days, count: days })}</small>}
              </h2>
              <button type="button" className="m-icon-button" aria-label={t("close")} onClick={() => setShown(null)}><I.Close size={20} /></button>
            </div>
            {shown === "not" && <p>{t("qrByHand")}</p>}
            <img className="m-invite-qr" src={picture} alt={t("qrCode")} width={160} height={160} />
            <div className="m-qr-steps">
              <strong>{t("qrStepsTitle")}</strong>
              <ol>
                <li>{t("qrStep1")}</li>
                <li>{t("qrStep2")}</li>
                <li>{t("qrStep3")}</li>
              </ol>
            </div>
            <div className="m-modal-buttons"><button type="button" className="m-outline" onClick={() => setShown(null)}>{t("inviteMore")}</button></div>
          </div>
        </Over>
      )}
    </div>
  );
}

/** "초대 설정": how long one's link works from now, whether one hears of who comes in by it, and
 * turning it off; back to the link. */
export function LinkSettings(props: { t: Words; link: Link; onClose: () => void; onDone: (link: Link) => void }) {
  const { t, link } = props;
  const [expires, setExpires] = useState("");
  const [notify, setNotify] = useState(link.notify);
  const [going, setGoing] = useState(false);
  const now = link.expires ? t("inviteLinkDaysNow", { days: daysLeft(link.expires), count: daysLeft(link.expires) }) : t("inviteLinkNeverNow");
  const choices = [
    { value: "", label: now },
    { value: "1", label: t("inviteLinkOneDay") },
    { value: "7", label: t("inviteLinkWeek") },
    { value: "30", label: t("inviteLinkMonth") },
    { value: "never", label: t("inviteLinkNever") },
  ];
  const changed = expires !== "" || notify !== link.notify;
  const save = async (args: Record<string, string>) => {
    setGoing(true);
    const answer = await acted("users.invites.link", args);
    setGoing(false);
    if (answer.ok) props.onDone(linkOf(answer));
  };
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-invite m-link-settings" role="dialog" aria-label={t("inviteLinkSettingsTitle")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <div>
            <h2>{t("inviteLinkSettingsTitle")}</h2>
            <p className="m-dialog-sub-small">{t("inviteLinkSettingsHelp", { most: 400, count: 400 })}</p>
          </div>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={20} /></button>
        </div>
        <label className="m-field-label" htmlFor="m-link-expires">{t("inviteLinkExpiresLabel")}</label>
        <SelectField id="m-link-expires" label={t("inviteLinkExpiresLabel")} value={expires} options={choices} onChange={setExpires} />
        <label className="m-check-line">
          <input type="checkbox" checked={notify} onChange={(event) => setNotify(event.target.checked)} />
          <span>{t("inviteLinkNotify")}</span>
        </label>
        <div className="m-modal-buttons m-link-settings-buttons">
          <button type="button" className="m-red" disabled={going} onClick={() => void save({ off: "true" })}>{t("inviteLinkTurnOff")}</button>
          <button type="button" className="m-outline" onClick={props.onClose}>{t("stepBack")}</button>
          <button type="button" className="m-green" disabled={!changed || going} onClick={() => void save({ ...(expires && { expires }), ...(notify !== link.notify && { notify: String(notify) }) })}>{t("save")}</button>
        </div>
      </div>
    </Over>
  );
}

// The right end of the message box's lower tools, for each kind of box: Send
// with its ▾ (schedule for tomorrow, Monday or a time picked); a scheduled
// message's ✓ with its ▾ (send now, keep as a draft); a to-do's Add; Cancel and
// Save for a message edited in place; nothing for a note its window sends.
import { useState, type MouseEvent } from "react";

import * as I from "./icons";
import { scheduleChoices } from "./schedule";
import { Under } from "./Under";
import type { Words } from "./words";

// Pressed, it leaves the caret in the box, and a phone's keyboard up with it:
// what is typed next goes there.
const keepsBox = (event: MouseEvent) => event.preventDefault();

export type SendKind = "message" | "scheduled" | "todo" | "note" | "inline";

export function ComposerSend(props: {
  t: Words;
  language: string;
  kind: SendKind;
  ready: boolean;
  addLabel?: string;
  canSchedule: boolean;
  // Whether a scheduled one may be kept as a draft instead.
  canDraft?: boolean;
  onSend: (how?: "save" | "now" | "draft") => void;
  onSchedule: (at: Date) => void;
  onCustomTime: () => void;
  onCancel?: () => void;
}) {
  const { t, kind, ready, onSend } = props;
  const [menu, setMenu] = useState(false);
  if (kind === "note") return null;
  if (kind === "inline") {
    return (
      <span className="m-edit-buttons">
        <button type="button" className="m-plain" onClick={props.onCancel}>{t("cancel")}</button>
        <button type="button" className="m-green" disabled={!ready} onClick={() => onSend()}>{t("save")}</button>
      </span>
    );
  }
  if (kind === "todo") {
    return (
      <button type="button" className={`m-add-button${ready ? " m-ready" : ""}`} disabled={!ready} onClick={() => onSend()}>
        {props.addLabel}
      </button>
    );
  }
  const scheduled = kind === "scheduled";
  return (
    <div className={`m-send${ready || scheduled ? " m-ready" : ""}`}>
      <button
        type="button"
        aria-label={scheduled ? t("saveChanges") : t("sendNow")}
        title={scheduled ? t("saveChanges") : undefined}
        disabled={!ready && !scheduled}
        onMouseDown={keepsBox}
        onClick={() => onSend()}
      >
        {scheduled ? <I.Check size={16} /> : <I.Send size={16} />}
      </button>
      <button
        type="button"
        aria-label={scheduled ? t("messageOptions") : t("schedule")}
        title={scheduled ? t("messageOptions") : undefined}
        disabled={!scheduled && (!ready || !props.canSchedule)}
        onClick={() => setMenu(!menu)}
      >
        <I.Caret size={12} />
      </button>
      {menu && (
        <Under label={t(scheduled ? "messageOptions" : "scheduleMessage")} role="menu" className="m-schedule-menu" over toEnd onClose={() => setMenu(false)}>
          {scheduled ? (
            <>
              <button type="button" role="menuitem" onClick={() => { setMenu(false); onSend("now"); }}>
                <span>{t("sendNowWord")}</span>
              </button>
              {props.canDraft && <button type="button" role="menuitem" onClick={() => { setMenu(false); onSend("draft"); }}>
                <span>{t("saveAsDraft")}</span>
              </button>}
            </>
          ) : (
            <>
              <div className="m-menu-group">{t("scheduleMessage")}</div>
              {scheduleChoices(t, props.language).map((choice) => (
                <button key={choice.label} type="button" role="menuitem" onClick={() => { setMenu(false); props.onSchedule(choice.at); }}>
                  <span>{choice.label}</span>
                </button>
              ))}
              <div className="m-menu-line" role="separator" />
              <button type="button" role="menuitem" onClick={() => { setMenu(false); props.onCustomTime(); }}>
                <span>{t("customTime")}</span>
              </button>
            </>
          )}
        </Under>
      )}
    </div>
  );
}

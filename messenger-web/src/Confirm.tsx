// A window over everything that asks before a change (a person's place in a
// channel, drafts deleted), as Slack's: its question, what it means, Cancel
// and the change's own word — red when it can't be undone.
import { useEffect, useRef, type ReactNode } from "react";

import * as I from "./icons";
import { Avatar } from "./ui";
import type { Words } from "./words";
import { clockShape } from "./myPrefs";

/** The dimmed backdrop a window stands on; a press on it closes the window.
 * The keys are the window's while it is open — what was written in behind it
 * hears none —, and go back there as it closes. */
export function Over(props: { onClose: () => void; children: ReactNode }) {
  const back = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const before = document.activeElement;
    const shown = back.current?.querySelector<HTMLElement>("[role=dialog], [role=alertdialog]");
    if (shown && !shown.contains(before)) {
      shown.tabIndex = -1;
      shown.focus({ preventScroll: true });
    }
    return () => {
      if (before instanceof HTMLElement && before.isConnected && (document.activeElement === document.body || shown?.contains(document.activeElement))) before.focus({ preventScroll: true });
    };
  }, []);
  return (
    <div
      ref={back}
      className="m-modal-back m-modal-front"
      role="presentation"
      onClick={(event) => {
        event.stopPropagation();
        props.onClose();
      }}
    >
      {props.children}
    </div>
  );
}

export function Confirm(props: {
  title: string;
  help?: string;
  // What it means, when more than a line of words.
  children?: ReactNode;
  yes: string;
  // The word that closes it, when not Cancel.
  no?: string;
  danger?: boolean;
  t: Words;
  onClose: () => void;
  onYes: () => void;
}) {
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-edit-dialog" role="alertdialog" aria-label={props.title} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{props.title}</h2>
          <button type="button" className="m-icon-button" aria-label={props.t("close")} onClick={props.onClose}>
            <I.Close size={18} />
          </button>
        </div>
        {props.help && <p>{props.help}</p>}
        {props.children}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{props.no ?? props.t("cancel")}</button>
          <button type="button" className={props.danger ? "m-red" : "m-green"} onClick={props.onYes}>{props.yes}</button>
        </div>
      </div>
    </Over>
  );
}

/** A message in a window about it (deleting, unsending), as Slack's card:
 * its writer, time and words. */
export function MessageCard(props: { name: string; at: Date; text: string; language: string }) {
  return (
    <div className="m-shared-card m-unsend-card">
      <Avatar name={props.name} size={20} />
      <strong>{props.name}</strong>
      <span className="m-time">{new Intl.DateTimeFormat(props.language, clockShape()).format(props.at)}</span>
      <div className="m-unsend-text">{props.text}</div>
    </div>
  );
}

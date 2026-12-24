// A window over everything that asks before a change (a person's place in a
// channel, drafts deleted): its question, what it means, Cancel and the
// change's own word — red when it can't be undone.
import { useEffect, useRef, type ReactNode } from "react";

import { focusBefore } from "./dialogFocus";
import * as I from "./icons";
import type { Words } from "./words";

/** The dimmed backdrop a window stands on; a press on it closes the window.
 * The keys are the window's while it is open — what was written in behind it
 * hears none —, and go back there as it closes: to what had them, or, where
 * that was a menu's row gone with its menu, to what the window is of where
 * it says (back — a message's windows give them to the message). */
export function Over(props: { onClose: () => void; children: ReactNode; back?: () => HTMLElement | null | undefined }) {
  const back = useRef<HTMLDivElement>(null);
  const of = useRef(props.back);
  useEffect(() => {
    const before = focusBefore(back.current);
    const shown = back.current?.querySelector<HTMLElement>("[role=dialog], [role=alertdialog]");
    if (shown && !shown.contains(document.activeElement)) {
      shown.tabIndex = -1;
      shown.focus({ preventScroll: true });
    }
    return () => {
      const to = before.at?.isConnected ? before.at : of.current?.() ?? before.menuOf;
      if (to?.isConnected && (document.activeElement === document.body || shown?.contains(document.activeElement))) to.focus({ preventScroll: true });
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
  // The title as drawn, where it has more than words (a channel's mark); title is still its label.
  head?: ReactNode;
  help?: string;
  // What it means, when more than a line of words.
  children?: ReactNode;
  yes: string;
  // The word that closes it, when not Cancel.
  no?: string;
  // What that word does, when it is an answer of its own: closing the window is neither.
  onNo?: () => void;
  danger?: boolean;
  // Its change waits for something chosen in it.
  off?: boolean;
  t: Words;
  onClose: () => void;
  onYes: () => void;
  // What it is of, where the keys go back to as it closes (Over).
  back?: () => HTMLElement | null | undefined;
  // The keys start on its close word, as asking whether to leave a form's
  // answers does.
  stay?: boolean;
  // A third way out at the buttons' start, as asking whether to delete a
  // scheduled message offers to keep it as a draft.
  aside?: { label: string; onClick: () => void };
  // A window with more room to its sides, as those that explain themselves have.
  roomy?: boolean;
  className?: string;
}) {
  // Its change is what the keys are on as it opens — the red one too: Enter
  // does it, Tab goes back to Cancel. Not while it waits for a choice, nor
  // where a field in it took the keys first.
  const yes = useRef<HTMLButtonElement>(null);
  const no = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    const window = yes.current?.closest<HTMLElement>("[role=alertdialog]");
    if (!props.off && window && (document.activeElement === window || !window.contains(document.activeElement))) (props.stay ? no : yes).current?.focus({ preventScroll: true });
  }, []);
  return (
    <Over onClose={props.onClose} back={props.back}>
      <div className={["m-modal m-confirm", props.roomy && "m-confirm-roomy", props.className].filter(Boolean).join(" ")} role="alertdialog" aria-label={props.title} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{props.head ?? props.title}</h2>
          <button type="button" className="m-icon-button" aria-label={props.t("close")} onClick={props.onClose}>
            <I.Close size={18} />
          </button>
        </div>
        {/* What is longer than the window scrolls between its title and its buttons. */}
        <div className="m-confirm-in">
          {props.help && <p>{props.help}</p>}
          {props.children}
        </div>
        <div className="m-modal-buttons">
          {props.aside && <button type="button" className="m-plain m-modal-aside" onClick={props.aside.onClick}>{props.aside.label}</button>}
          <button ref={no} type="button" className="m-plain" onClick={props.onNo ?? props.onClose}>{props.no ?? props.t("cancel")}</button>
          <button ref={yes} type="button" className={props.danger ? "m-red" : "m-green"} disabled={props.off} onClick={props.onYes}>{props.yes}</button>
        </div>
      </div>
    </Over>
  );
}

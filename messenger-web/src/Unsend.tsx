// ⌘Z in an empty message box, as Slack's "Unsend message": the reader's last
// message, sent a few minutes ago at most, deleted and its words put back in
// the box (as the place's draft, which the box takes), after a window that
// says so — unless the reader asked it not to be shown again.
import { useState, type ReactNode } from "react";

import { callMethod } from "./api";

import { Confirm, MessageCard } from "./Confirm";
import type { Words } from "./words";
import { keep, kept } from "./kept";
import { prefNow, setMyPref } from "./myPrefs";

/** How long after sending a message may be unsent (Slack's "a few minutes" — five, a guess). */
export const UNSEND_WINDOW_MS = 5 * 60 * 1000;

const ASKS = "unsend-asks";

/** A message the reader sent, kept to unsend it. */
export type Sent = { channel: string; ts: string; text: string; blocks?: string; at: number; name: string };

// The reader's last message sent, from whichever box: the one ⌘Z unsends.
const lastSent: { current: Sent | null } = { current: null };

/** A message the reader just sent, kept to unsend it. */
export function noteSent(message: Sent) {
  lastSent.current = message;
}

/** Whether the window asks before unsending. */
export function unsendAsks(): boolean {
  return kept(ASKS) !== "no" && prefNow("confirm_unsend") !== "false";
}

/** Sets whether it asks (환경설정 › 고급), on every device of the reader's. */
export function setUnsendAsks(asks: boolean) {
  keep(ASKS, asks ? "" : "no");
  return setMyPref("confirm_unsend", asks ? "" : "false");
}

export function UnsendWindow(props: { t: Words; sent: Sent; language: string; onClose: () => void; onUnsend: () => void }) {
  const { t, sent } = props;
  const [quiet, setQuiet] = useState(false);
  return (
    <Confirm
      t={t}
      title={t("unsendTitle")}
      help={t("unsendHelp")}
      yes={t("unsendYes")}
      danger
      onClose={props.onClose}
      onYes={() => {
        if (quiet) void setUnsendAsks(false);
        props.onUnsend();
      }}
    >
      <MessageCard name={sent.name} at={new Date(sent.at)} text={sent.text} language={props.language} />
      <label className="m-unsend-quiet">
        <input type="checkbox" checked={quiet} onChange={(event) => setQuiet(event.target.checked)} />
        {t("unsendDontShow")}
      </label>
    </Confirm>
  );
}

/**
 * The unsending as a whole: the last message the reader sent (sent), ⌘Z in
 * its conversation's empty box (undo) and the window asking first (window);
 * unsending deletes it, takes it from the list (removed) and puts its words
 * back as the place's draft (putBack).
 */
export function useUnsend(o: {
  t: Words;
  language: string;
  open: () => string | undefined;
  failed: (why: string) => void;
  removed: (ts: string) => void;
  putBack: (channel: string, text: string, blocks: string) => void;
}): { sent: (message: Sent) => void; undo: (channel?: string) => void; window: ReactNode } {
  const last = lastSent;
  const [asking, setAsking] = useState<Sent | null>(null);
  const unsend = async (sent: Sent) => {
    setAsking(null);
    const answer = await callMethod("chat.delete", { channel: sent.channel, ts: sent.ts });
    if (!answer.ok) {
      o.failed(answer.error);
      return;
    }
    last.current = null;
    o.removed(sent.ts);
    o.putBack(sent.channel, sent.text, sent.blocks ?? "");
  };
  // In the open conversation's box, or in another's (the split view's pane).
  const undo = (channel = o.open()) => {
    const sent = last.current;
    if (!sent || sent.channel !== channel || Date.now() - sent.at > UNSEND_WINDOW_MS) return;
    if (unsendAsks()) setAsking(sent);
    else void unsend(sent);
  };
  const window = asking ? (
    <UnsendWindow
      t={o.t}
      sent={asking}
      language={o.language}
      onClose={() => setAsking(null)}
      onUnsend={() => void unsend(asking)}
    />
  ) : null;
  return { sent: noteSent, undo, window };
}

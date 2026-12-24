// ⌘Z in an empty message box, "Unsend message": the reader's last message, sent
// a few minutes ago at most, deleted and its words and its files put back in
// the box (as the place's draft, which the box takes), after a window that says
// so — unless the reader asked it not to be shown again. The last one is the
// one just sent from the press on, before the server has answered too.
import { useState, type ReactNode } from "react";

import { callMethod } from "./api";
import { Confirm } from "./Confirm";
import type { Person } from "./Frame";
import { GuideLink } from "./guide";
import { MessageCard } from "./MessageCard";
import { lastSent, noteSending, type Sent } from "./lastSent";
import type { SentFile } from "./unansweredSends";
import type { WaitingFile } from "./useAttachments";
import { forwardedIn } from "./waitingFiles";
import type { Words } from "./words";
import { keep, kept } from "./kept";
import { prefNow, setMyPref } from "./myPrefs";

/** How long after sending a message may be unsent (five minutes). */
export const UNSEND_WINDOW_MS = 5 * 60 * 1000;

const ASKS = "unsend-asks";

// Its files as the box takes them back: files there already now.
const backInBox = ({ id, name, size, title, alt_txt, media, thumb, forward }: SentFile): WaitingFile =>
  forward ? { id, name, size, forward } : ({ id, name, size, picked: true, ...(title && title !== name && { title }), ...(alt_txt && { alt_txt }), ...(media && { media }), ...(thumb && { thumb }) });

/** Whether the window asks before unsending. */
export function unsendAsks(): boolean {
  return kept(ASKS) !== "no" && prefNow("confirm_unsend") !== "false";
}

/** Sets whether it asks (환경설정 › 고급), on every device of the reader's. */
export function setUnsendAsks(asks: boolean) {
  keep(ASKS, asks ? "" : "no");
  return setMyPref("confirm_unsend", asks ? "" : "false");
}

export function UnsendWindow(props: { t: Words; sent: Sent; me: Person | null; language: string; names: Record<string, string>; onClose: () => void; onUnsend: () => void }) {
  const { t, sent, me } = props;
  const [quiet, setQuiet] = useState(false);
  return (
    <Confirm
      t={t}
      title={t("unsendTitle")}
      yes={t("unsendYes")}
      danger
      roomy
      onClose={props.onClose}
      onYes={() => {
        if (quiet) void setUnsendAsks(false);
        props.onUnsend();
      }}
    >
      <p>
        {t("unsendHelp")} <GuideLink to="unsending-a-message">{t("learnMore")}</GuideLink>
      </p>
      <MessageCard t={t} language={props.language} name={me?.name ?? ""} at={new Date(sent.at)} names={props.names} me={me?.id ?? ""}
        message={{
          ts: String(sent.at / 1000), user: me?.id ?? "", name: me?.name ?? "", text: sent.text, blocks: sent.blocks ? JSON.parse(sent.blocks) : undefined,
          files: sent.shown, shared: forwardedIn(sent.files),
        }} />
      <label className="m-unsend-quiet">
        <input type="checkbox" checked={quiet} onChange={(event) => setQuiet(event.target.checked)} />
        {t("unsendDontShow")}
      </label>
    </Confirm>
  );
}

/**
 * The unsending as a whole: the last message the reader sent (sending, from
 * the press on), ⌘Z in its conversation's empty box (undo) and the window
 * asking first (window); unsending deletes it — one still on its way once
 * the server has it —, takes it from the list (removed) and puts its words
 * and files back as the place's draft (putBack).
 */
export function useUnsend(o: {
  t: Words;
  me: Person | null;
  language: string;
  names: Record<string, string>;
  open: () => string | undefined;
  failed: (why: string) => void;
  removed: (ts: string) => void;
  putBack: (channel: string, text: string, blocks: string, files: WaitingFile[]) => void;
}): { sending: typeof noteSending; undo: (channel?: string) => void; window: ReactNode } {
  const [asking, setAsking] = useState<Sent | null>(null);
  const unsend = async (sent: Sent) => {
    setAsking(null);
    // Not taken, its words are back in its box already.
    const ts = await sent.ts;
    if (ts === null) return;
    const answer = await callMethod("chat.delete", { channel: sent.channel, ts });
    if (!answer.ok) {
      o.failed(answer.error);
      return;
    }
    if (lastSent.current === sent) lastSent.current = null;
    o.removed(ts);
    o.putBack(sent.channel, sent.text, sent.blocks ?? "", (sent.files ?? []).map(backInBox));
  };
  // In the open conversation's box, or in another's (the split view's pane).
  const undo = (channel = o.open()) => {
    const sent = lastSent.current;
    if (!sent || sent.channel !== channel || Date.now() - sent.at > UNSEND_WINDOW_MS) return;
    if (!unsendAsks()) return void unsend(sent);
    setAsking(sent);
    // Not taken after all, it has nothing to unsend: the window goes.
    void sent.ts.then((ts) => ts === null && setAsking((now) => (now === sent ? null : now)));
  };
  const window = asking ? (
    <UnsendWindow
      t={o.t}
      me={o.me}
      sent={asking}
      language={o.language}
      names={o.names}
      onClose={() => setAsking(null)}
      onUnsend={() => void unsend(asking)}
    />
  ) : null;
  return { sending: noteSending, undo, window };
}

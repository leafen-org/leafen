// An agent's session: a thread agents work in, with its title — anyone in the
// conversation may rename it — and its status; while an agent works, a working
// line, with a stop button when the agent listens for one. A whole code
// channel's is said by its own bar (CodeChannel.tsx).
import { useEffect, useState } from "react";

import { act } from "./act";
import { callMethod } from "./api";
import { useLive } from "./liveBus";
import type { Words } from "./words";

type Session = { title: string; status: "active" | "processing" | "suspended" | "closed"; stoppable: boolean };

// The answers that say there is no session here: no bar, nothing to ask again.
const NONE = ["session_not_found", "channel_not_found", "thread_ts_not_allowed", "thread_ts_required"];
// How long one that couldn't be read waits to be asked again.
const READ_AGAIN = 30_000;

/** A session as it is, read as it shows and kept as it changes: a thread's, or a whole code channel's; null for none. */
export function useSession(channel: string, thread?: string): Session | null {
  const [session, setSession] = useState<Session | null>(null);
  useEffect(() => {
    setSession(null);
    let alive = true;
    let again = 0;
    // One that couldn't be read is asked again in a while; what the live
    // line tells of it meanwhile draws it at once.
    const read = () =>
      void callMethod("agents.sessions.info", placeOf(channel, thread)).then((answer) => {
        if (!alive) return;
        if (answer.ok) setSession(answer.session as Session);
        else if (!NONE.includes(answer.error)) again = window.setTimeout(read, READ_AGAIN);
      });
    read();
    return () => {
      alive = false;
      window.clearTimeout(again);
    };
  }, [channel, thread]);
  useLive((event) => {
    if (event.type !== "agent_session" || event.channel !== channel || (event.thread_ts ?? undefined) !== thread) return;
    setSession({ title: String(event.title ?? ""), status: event.status as Session["status"], stoppable: Boolean(event.stoppable) });
  });
  return session;
}

const placeOf = (channel: string, thread?: string) => ({ channel_id: channel, ...(thread ? { thread_ts: thread } : {}) });

export function SessionBar({ t, channel, thread }: { t: Words; channel: string; thread: string }) {
  const session = useSession(channel, thread);
  const [naming, setNaming] = useState<string | null>(null);
  const place = placeOf(channel, thread);
  if (!session) return null;
  const rename = async () => {
    const title = naming?.trim() ?? "";
    setNaming(null);
    if (title && title !== session.title) await act("agents.sessions.setTitle", { ...place, title });
  };
  return (
    <div className="m-session" role="group" aria-label={t("sessionLabel")}>
      <div className="m-session-head">
        {naming !== null ? (
          <input className="m-session-name" autoFocus value={naming} maxLength={200} aria-label={t("sessionRename")}
            onChange={(event) => setNaming(event.target.value)} onBlur={() => void rename()}
            onKeyDown={(event) => (event.key === "Enter" ? void rename() : event.key === "Escape" ? setNaming(null) : undefined)} />
        ) : (
          <button type="button" className="m-plain m-session-title" title={t("sessionRename")} onClick={() => setNaming(session.title)}>
            {session.title || t("sessionUntitled")}
          </button>
        )}
        <span className={`m-session-status m-session-${session.status}`}>{t(`session_${session.status}`)}</span>
      </div>
      {session.status === "processing" && (
        <div className="m-session-working" role="status">
          <span>{t("sessionWorking")}</span>
          {session.stoppable && (
            <button type="button" className="m-plain m-session-stop" onClick={() => void act("agents.sessions.stop", place)}>{t("sessionStop")}</button>
          )}
        </div>
      )}
    </div>
  );
}

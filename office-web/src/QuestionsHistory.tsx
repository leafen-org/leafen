// Tools › Q&A history, a side sheet: a presentation's audience question
// sessions, the newest first, each when it was, who presented, and its
// questions with their votes (audience.ts).
import { useEffect, useState } from "react";
import { CloseIcon, CommentIcon } from "@leafen/shared-web/icons";
import { refused, sessionsOf, type Session } from "./audience";
import { t } from "./i18n";
import "./audience.css";

const when = (iso: string) => new Date(iso).toLocaleString(document.documentElement.lang || undefined, { dateStyle: "medium", timeStyle: "short" });

export function QuestionsHistory({ fileId, onClose }: { fileId: string; onClose: () => void }) {
  const [sessions, setSessions] = useState<Session[] | null>(null);
  useEffect(() => void sessionsOf(fileId).then((answer) => setSessions(refused(answer) ? [] : answer.sessions)), [fileId]);
  return (
    <aside className="comments qa-history" aria-label={t("qa.history")}>
      <div className="comments-head">
        <CommentIcon size={20} />
        <h2>{t("qa.history")}</h2>
        <button className="round small" aria-label={t("qa.closeSheet")} title={t("qa.closeSheet")} onClick={onClose}><CloseIcon /></button>
      </div>
      {sessions?.length === 0 && <p className="qa-history-none">{t("qa.never")}</p>}
      {sessions?.map((session) => (
        <details key={session.id} className="qa-session">
          <summary>
            <strong>{when(session.startedTime)}</strong>
            <small>{t("qa.sessionOf", { name: session.presenter, n: session.questions.length, count: session.questions.length })}</small>
          </summary>
          <ol className="qa-questions">
            {session.questions.map((one) => (
              <li key={one.id}>
                <p data-own-words>{one.text}</p>
                <div className="qa-meta"><small>{one.askedBy || t("qa.anonymous")}</small><small>▲ {one.likes} · ▼ {one.dislikes}</small></div>
              </li>
            ))}
          </ol>
        </details>
      ))}
    </aside>
  );
}

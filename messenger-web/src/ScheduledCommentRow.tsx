// A comment waiting to be made at a time, among the scheduled messages: the
// canvas or list it is for, what it says and when it is made — or why it
// couldn't be —, with what is done with it.
import { useState, type ReactNode } from "react";
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";

import { Confirm } from "./Confirm";
import { CustomTime } from "./CustomTime";
import { EmojiWords } from "./EmojiFace";
import { whyWords } from "./FailedLine";
import * as I from "./icons";
import { whenLabel } from "./schedule";
import { commentNow, editScheduledComment, rescheduleComment, unscheduleComment, whenOf, type ScheduledComment } from "./scheduledComments";
import type { Words } from "./words";

export function ScheduledCommentRow({ t, language, one, words }: { t: Words; language: string; one: ScheduledComment; words: ReactNode }) {
  const [why, setWhy] = useState("");
  const [asking, setAsking] = useState(false);
  const [timing, setTiming] = useState(false);
  const title = one.file_title || t(one.kind === "list" ? "untitledList" : "untitled");
  const Mark = one.kind === "list" ? I.ListTable : I.Canvas;
  const done = async (run: Promise<string | null>) => setWhy((await run) ?? "");
  const failed = why || one.refused || "";
  const tool = (label: string, icon: ReactNode, run: () => void) => (
    <button type="button" className="m-icon-button" aria-label={label} title={label} onClick={(event) => (event.stopPropagation(), run())}>{icon}</button>
  );
  return (
    <div role="listitem" className="m-channel-item" onClick={() => editScheduledComment(one)}>
      <span className="m-outbox-icon"><Mark size={16} /></span>
      <span className="m-outbox-text">
        <strong><EmojiWords text={t("threadOf", { channel: title })} /></strong>
        <span>{words}</span>
      </span>
      {failed && <span className="m-outbox-failed" role="alert">{failed === "file_not_found" ? t("commentFileGone") : whyWords(t, failed)}</span>}
      {!one.refused && <span className="m-outbox-when">{t("sendAtLabel", { when: whenLabel(t, language, whenOf(one)) })}</span>}
      <span className="m-outbox-tools m-pick" onClick={(event) => event.stopPropagation()}>
        {tool(t("deleteMessagePlain"), <I.Trash size={16} />, () => setAsking(true))}
        {tool(t("editMessage"), <I.Compose size={16} />, () => editScheduledComment(one))}
        {tool(t("reschedule"), <I.Clock size={16} />, () => setTiming(true))}
        {tool(t("sendMessage"), <I.Send size={16} />, () => void done(commentNow(one)))}
        {timing && <CustomTime t={t} language={language} maxDays={120} start={one.refused ? undefined : whenOf(one)} onClose={() => setTiming(false)}
          onPick={(when) => (setTiming(false), void done(rescheduleComment(one, when)))} />}
        {asking && (
          <Confirm t={t} title={t("deleteScheduledTitle")} yes={t("delete")} danger onClose={() => setAsking(false)} onYes={() => (setAsking(false), void done(unscheduleComment(one)))}>
            <p>{sentencePlaces({ place: <strong>{title}</strong> }, (at) => t("deleteScheduledHelp", at))}</p>
          </Confirm>
        )}
      </span>
    </div>
  );
}

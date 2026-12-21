// Tools › Notification settings, as the original's window: which of the
// file's comments the person is told of — all, those that concern them, or
// none —, the drive's choice for them on this file (commentNotifications);
// and in a document, as the original's, whether they are told when its
// content is added or removed (editNotifications). A presentation's and a
// spreadsheet's comment notifications have the comments alone.
import { useEffect, useRef, useState } from "react";
import { CloseIcon } from "@leafen/shared-web/icons";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import type { CommentNotifications, CommentNotificationsChange } from "./commentsWire.generated";
import type { EditNotifications, EditNotificationsChange } from "./editNotificationsWire.generated";
import { t, type MessageKey } from "./i18n";
import { refusalOf, saidOf } from "./refusals";
import { answerOf } from "./wopi";

type Level = "all" | "mine" | "none";
type Edits = "changes" | "none";
const levels: [Level, MessageKey, MessageKey][] = [
  ["all", "notices.all", "notices.allWhat"], ["mine", "notices.mine", "notices.mineWhat"], ["none", "notices.none", "notices.noneWhat"],
];
const editLevels: [Edits, MessageKey, MessageKey][] = [["changes", "notices.changes", "notices.changesWhat"], ["none", "notices.none", "notices.editsNoneWhat"]];

/** A choice of the person's on a file: of its comments (commentNotifications), or of its edits (editNotifications). */
type Choice = CommentNotifications | EditNotifications;

/** What the drive answers for a choice of the person's on a file. */
export async function levelAt(at: string): Promise<Choice["level"]> {
  const answer = await fetchSignedIn(at);
  if (!answer.ok) throw await refusalOf(answer);
  return ((await answer.json()) as Choice).level;
}
/** Keeps a choice of the person's on a file in the drive. */
export const keepLevel = (at: string, level: Choice["level"]) =>
  fetchSignedIn(at, {
    method: "PATCH", headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ level } satisfies CommentNotificationsChange | EditNotificationsChange),
  }).then((answer) => answerOf(answer));

export function NotificationSettings({ fileId, edits = false, onClose, onFailed }: {
  fileId: string;
  /** Whether it asks of the file's edits too, as a document's does. */
  edits?: boolean;
  onClose: () => void;
  onFailed: (said: string) => void;
}) {
  const at = `/drive/v3/files/${encodeURIComponent(fileId)}/commentNotifications`;
  const editsAt = `/drive/v3/files/${encodeURIComponent(fileId)}/editNotifications`;
  const [was, setWas] = useState<{ level: Level; edits: Edits | null } | null>(null);
  const [level, setLevel] = useState<Level | null>(null);
  const [edited, setEdited] = useState<Edits | null>(null);
  // Read once as the window opens: the page around it draws again meanwhile, and what the person chose stays.
  const gone = useRef({ onClose, onFailed });
  gone.current = { onClose, onFailed };
  useEffect(() => {
    let live = true;
    Promise.all([levelAt(at), edits ? levelAt(editsAt) : Promise.resolve(null)]).then(([now, editsNow]) => {
      if (!live) return;
      // Told once a day, as a spreadsheet's rule may say, is told of them all the same.
      const told = editsNow === null ? null : editsNow === "none" ? "none" : "changes";
      setWas({ level: now as Level, edits: told });
      setLevel(now as Level);
      setEdited(told);
    }).catch((error: unknown) => live && (gone.current.onFailed(saidOf(error)), gone.current.onClose()));
    return () => {
      live = false;
    };
  }, [at, editsAt, edits]);
  const done = () => {
    onClose();
    if (!was) return;
    const changed = [level && level !== was.level ? keepLevel(at, level) : null, edited && edited !== was.edits ? keepLevel(editsAt, edited) : null];
    void Promise.all(changed).catch((error: unknown) => onFailed(saidOf(error)));
  };
  return (
    <div className="scrim">
      <form className="dialog notices" role="dialog" aria-modal="true" aria-labelledby="notices-title"
        onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), onClose())} onSubmit={(event) => (event.preventDefault(), done())}>
        <div className="notices-head">
          <h2 id="notices-title">{t("tools.notifications")}</h2>
          <button type="button" className="round small" aria-label={t("comments.close")} title={t("comments.close")} onClick={onClose}><CloseIcon /></button>
        </div>
        <fieldset disabled={!level}>
          <legend>{t("notices.comments")}</legend>
          {levels.map(([value, label, what]) => (
            <label key={value} className="notices-line">
              <input type="radio" name="level" value={value} checked={level === value} onChange={() => setLevel(value)} />
              <span><strong>{t(label)}</strong><small>{t(what)}</small></span>
            </label>
          ))}
        </fieldset>
        {edits && <hr className="notices-divider" />}
        {edits && (
          <fieldset disabled={!edited}>
            <legend>{t("notices.edits")}</legend>
            {editLevels.map(([value, label, what]) => (
              <label key={value} className="notices-line">
                <input type="radio" name="edits" value={value} checked={edited === value} onChange={() => setEdited(value)} />
                <span><strong>{t(label)}</strong><small>{t(what)}</small></span>
              </label>
            ))}
          </fieldset>
        )}
        <div className="dialog-buttons">
          <button type="button" className="pill" onClick={onClose}>{t("home.cancel")}</button>
          <button type="submit" className="pill primary" disabled={!level}>{t("ask.done")}</button>
        </div>
      </form>
    </div>
  );
}

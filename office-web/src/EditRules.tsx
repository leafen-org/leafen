// A spreadsheet's Tools › Notification settings › Edit notifications, as the
// original's "Set notification rules" window: the person's rule for the file —
// told by email when any changes are made, once a day or right away —, made,
// changed or taken away; the drive keeps it (editNotifications: "daily",
// "changes" or "none") and tells by mail and push. A person has one rule for a
// file, so there is one to add only while there is none. The original's other
// rule, when a user submits a form, is Google Forms', which Leafen has no part
// in.
import { useEffect, useRef, useState } from "react";
import { CloseIcon } from "@leafen/shared-web/icons";
import { t, type MessageKey } from "./i18n";
import { keepLevel, levelAt } from "./NotificationSettings";
import { saidOf } from "./refusals";

type Way = "daily" | "changes";
const ways: [Way, MessageKey][] = [["daily", "rules.daily"], ["changes", "rules.rightAway"]];

export function EditRules({ fileId, email, onClose, onFailed }: { fileId: string; email: string; onClose: () => void; onFailed: (said: string) => void }) {
  const at = `/drive/v3/files/${encodeURIComponent(fileId)}/editNotifications`;
  // The rule the drive has, none, or not read yet; and the rule being made, while it is.
  const [rule, setRule] = useState<Way | "none" | null>(null);
  const [making, setMaking] = useState<{ changes: boolean; way: Way | null } | null>(null);
  // Read once as the window opens: the page around it draws again meanwhile, and what the person chose stays.
  const gone = useRef({ onClose, onFailed });
  gone.current = { onClose, onFailed };
  useEffect(() => {
    let live = true;
    levelAt(at).then((level) => {
      if (!live) return;
      const now = level === "daily" || level === "changes" ? level : "none";
      setRule(now);
      // As the original's: with no rule yet, the window opens on making one.
      if (now === "none") setMaking({ changes: false, way: null });
    }).catch((error: unknown) => live && (gone.current.onFailed(saidOf(error)), gone.current.onClose()));
    return () => {
      live = false;
    };
  }, [at]);
  const put = (level: Way | "none") => {
    setRule(level);
    void keepLevel(at, level).catch((error: unknown) => onFailed(saidOf(error)));
  };
  return (
    <div className="scrim">
      <form className="dialog notices edit-rules" role="dialog" aria-modal="true" aria-labelledby="edit-rules-title"
        onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), onClose())}
        onSubmit={(event) => {
          event.preventDefault();
          if (!making) return onClose();
          if (making.changes && making.way) (put(making.way), setMaking(null));
        }}>
        <div className="notices-head">
          <h2 id="edit-rules-title">{t("rules.title")}</h2>
          <button type="button" className="round small" aria-label={t("comments.close")} title={t("comments.close")} onClick={onClose}><CloseIcon /></button>
        </div>
        {making ? (
          <div className="edit-rules-box">
            <fieldset>
              <legend>{t("rules.when", { email })}</legend>
              <label className="check-line">
                <input type="radio" name="when" checked={making.changes} onChange={() => setMaking({ ...making, changes: true })} />
                {t("rules.anyChanges")}
              </label>
            </fieldset>
            <fieldset>
              <legend>{t("rules.how")}</legend>
              {ways.map(([way, label]) => (
                <label key={way} className="check-line">
                  <input type="radio" name="how" checked={making.way === way} onChange={() => setMaking({ ...making, way })} />
                  {t(label)}
                </label>
              ))}
            </fieldset>
            <div className="dialog-buttons">
              <button type="button" className="pill" onClick={() => setMaking(null)}>{t("home.cancel")}</button>
              <button type="submit" className="pill primary" disabled={!making.changes || !making.way}>{t("rules.save")}</button>
            </div>
          </div>
        ) : (
          <>
            <div className="edit-rules-box edit-rules-list" aria-busy={rule === null}>
              {rule === "none" && <p>{t("rules.none")}</p>}
              {(rule === "daily" || rule === "changes") && (
                <div className="edit-rules-rule">
                  <span>{t("rules.anyChanges")} · {t(rule === "daily" ? "rules.daily" : "rules.rightAway")}</span>
                  <button type="button" className="text-button" onClick={() => setMaking({ changes: true, way: rule })}>{t("rules.edit")}</button>
                  <button type="button" className="text-button" onClick={() => put("none")}>{t("rules.delete")}</button>
                </div>
              )}
            </div>
            <div className="dialog-buttons edit-rules-foot">
              {rule === "none" && <button type="button" className="text-button" onClick={() => setMaking({ changes: false, way: null })}>{t("rules.add")}</button>}
              <button type="submit" className="pill">{t("rules.done")}</button>
            </div>
          </>
        )}
      </form>
    </div>
  );
}

import { type FormEvent, useCallback, useEffect, useId, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

import dialogs from "@/components/settings/DeveloperSettings.module.css";
import { SettingsFormDialog } from "@/components/settings/SettingsFormDialog";
import { ListNotice } from "@/components/settings/SettingsRowNotice";
import local from "@/components/settings/SettingsRows.module.css";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import { chooseTextareaRange } from "@/lib/textareaRangeInView";
import { emailListEntries, EmailListRefused, refusedLinesText } from "./ssoEmailListRefusal";

/** A name to give: a new SSO connection's or a company group's, or a new one for either. */
export function ServerSSONameDialog({ title, initial, busy, onSave, onClose }: {
  title: string;
  initial: string;
  busy: boolean;
  onSave: (name: string) => Promise<boolean>;
  onClose: () => void;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "common"]);
  const [name, setName] = useState(initial);
  const inputRef = useRef<HTMLInputElement>(null);
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!name.trim() || busy) return;
    if (await onSave(name.trim())) onClose();
  };
  return (
    <SettingsFormDialog title={title} busy={busy} initialFocus={inputRef} onClose={onClose}>
      <form className={dialogs.dialogBody} onSubmit={(event) => void submit(event)} data-server-sso-name-dialog>
        <label className={local.dialogField}>
          {t("serverSSO.nameField")}
          <input ref={inputRef} value={name} maxLength={100} onChange={(event) => setName(event.target.value)} />
        </label>
        <div className={dialogs.dialogActions}>
          <button type="button" className={dialogs.cancel} disabled={busy} onClick={onClose}>{t("common:actions.cancel")}</button>
          <button type="submit" className={dialogs.primary} disabled={busy || !name.trim()}>{t("common:actions.save")}</button>
        </div>
      </form>
    </SettingsFormDialog>
  );
}

/**
 * People named by email, one a line: a connection's administrators, or a
 * company group's people. Saving names the whole list, so a list read when
 * the dialog opens (read) is edited only once it is read in full: while it
 * is read, and after a read that failed — said with a way to read it again —
 * there is nothing to edit or save, and no one on it is dropped unseen.
 * A save refused for some of its lines stays open and says so under the
 * text, with the line numbers those emails stand on, and the first of them
 * is chosen in the text — in a list of hundreds the person goes straight to
 * it rather than hunting for an email named in a notice.
 */
export function ServerSSOEmailsDialog({ title, note, initial, read, readFailed, busy, onSave, onClose }: {
  title: string;
  note: string;
  /** The list as the caller holds it; with read, the list is read from the server instead. */
  initial?: string[];
  read?: (signal: AbortSignal) => Promise<string[]>;
  /** What a failed read says, when the server's answer has no words of its own. */
  readFailed?: string;
  busy: boolean;
  /** Whether it saved, a failure said by the caller; a list refused for its lines rejects with EmailListRefused. */
  onSave: (emails: string[]) => Promise<boolean>;
  onClose: () => void;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "common"]);
  const [text, setText] = useState<string | null>(read ? null : (initial ?? []).join("\n"));
  const [failed, setFailed] = useState("");
  const [refused, setRefused] = useState<{ said: string; lines: string } | null>(null);
  const [reads, setReads] = useState(0);
  const areaRef = useRef<HTMLTextAreaElement>(null);
  const refusedId = useId();
  useEffect(() => {
    if (!read) return;
    const controller = new AbortController();
    read(controller.signal).then((emails) => {
      setText(emails.join("\n"));
      setFailed("");
    }, (error: unknown) => {
      if (!controller.signal.aborted) setFailed(settingsErrorMessage(error, readFailed ?? t("serverSSO.readFailed")));
    });
    return () => controller.abort();
  }, [read, readFailed, reads, t]);
  // The textarea takes the caret once the list is there to edit, as it does
  // at once when the list came with the dialog.
  const loaded = text !== null;
  useEffect(() => {
    if (read && loaded) areaRef.current?.focus();
  }, [read, loaded]);
  const readAgain = useCallback(() => {
    setFailed("");
    setReads((value) => value + 1);
  }, []);
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || text === null) return;
    const { emails, spans } = emailListEntries(text);
    setRefused(null);
    try {
      if (await onSave(emails)) onClose();
    } catch (error) {
      if (!(error instanceof EmailListRefused)) throw error;
      setRefused({ said: error.message, lines: refusedLinesText(text, spans, error.places) });
      const first = spans[Math.min(...error.places)];
      if (first && areaRef.current) chooseTextareaRange(areaRef.current, first[0], first[1]);
    }
  };
  return (
    <SettingsFormDialog title={title} busy={busy} wide initialFocus={areaRef} onClose={onClose}>
      <form className={dialogs.dialogBody} onSubmit={(event) => void submit(event)} data-server-sso-emails-dialog>
        <p className={dialogs.dialogNote}>{note}</p>
        {text !== null ? (
          <label className={local.dialogField}>
            {t("serverSSO.emailsField")}
            <textarea ref={areaRef} rows={6} value={text} placeholder="person@example.com" onChange={(event) => setText(event.target.value)}
              aria-invalid={refused ? true : undefined} aria-describedby={refused ? refusedId : undefined} />
          </label>
        ) : failed ? (
          <ListNotice role="alert" onRetry={readAgain} data-server-sso-emails-read-failed>{failed}</ListNotice>
        ) : (
          <p className={dialogs.dialogNote} aria-busy="true" data-server-sso-emails-reading>{t("serverSSO.reading")}</p>
        )}
        {refused && text !== null ? (
          <p id={refusedId} className={dialogs.error} role="alert" data-server-sso-emails-refused>
            {refused.said}<br />{refused.lines}
          </p>
        ) : null}
        <div className={dialogs.dialogActions}>
          <button type="button" className={dialogs.cancel} disabled={busy} onClick={onClose}>{t("common:actions.cancel")}</button>
          <button type="submit" className={dialogs.primary} disabled={busy || text === null}>{t("common:actions.save")}</button>
        </div>
      </form>
    </SettingsFormDialog>
  );
}

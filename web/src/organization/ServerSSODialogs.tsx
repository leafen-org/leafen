import { type FormEvent, useCallback, useEffect, useId, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

import dialogs from "@/components/settings/DeveloperSettings.module.css";
import { SettingsFormDialog } from "@/components/settings/SettingsFormDialog";
import { ListNotice } from "@/components/settings/SettingsRowNotice";
import local from "@/components/settings/SettingsRows.module.css";
import { settingsErrorMessage, writeUncertainMark } from "@/lib/settingsErrors";
import { chooseTextareaRange } from "@/lib/textareaRangeInView";
import { type EmailListChange, emailListChange, EmailListRefused, refusedLinesText } from "./ssoEmailListRefusal";

/** A dialog's save: whether it was saved, and why not said through say, which the dialog shows over its buttons. */
export type SSODialogSave<T> = (value: T, say: (failure: string) => void) => Promise<boolean>;

/** Why a dialog's last save failed, over its buttons: over the page it would cover them in a short window. */
export function SSODialogFailure({ children }: { children: string }) {
  return children ? <p className={dialogs.error} role="alert" data-server-sso-dialog-failed {...writeUncertainMark(children)}>{children}</p> : null;
}

/** A name to give: a new SSO connection's or a company group's, or a new one for either. */
export function ServerSSONameDialog({ title, initial, busy, onSave, onClose }: {
  title: string;
  initial: string;
  busy: boolean;
  onSave: SSODialogSave<string>;
  onClose: () => void;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "common"]);
  const [name, setName] = useState(initial);
  const [failure, setFailure] = useState("");
  const inputRef = useRef<HTMLInputElement>(null);
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!name.trim() || busy) return;
    setFailure("");
    if (await onSave(name.trim(), setFailure)) onClose();
  };
  return (
    <SettingsFormDialog title={title} busy={busy} initialFocus={inputRef} onClose={onClose}>
      <form className={dialogs.dialogBody} onSubmit={(event) => void submit(event)} data-server-sso-name-dialog>
        <label className={local.dialogField}>
          {t("serverSSO.nameField")}
          <input ref={inputRef} value={name} maxLength={100} onChange={(event) => setName(event.target.value)} />
        </label>
        <SSODialogFailure>{failure}</SSODialogFailure>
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
 * company group's people. A list read when the dialog opens (read) is edited
 * only once it is read in full: while it is read, and after a read that
 * failed — said with a way to read it again — there is nothing to edit or
 * save, and no one on it is dropped unseen. Saving sends only the lines
 * changed against the list as it opened — who to put on, who to take off —
 * so whoever another administrator put on or took off meanwhile stays as
 * they left it; saved unchanged, it closes without asking the server. While
 * the text is as it opened it follows the list as it is read again (initial
 * changing, or version for a list it reads itself).
 * A save refused for some of its lines stays open and says so under the
 * text, with the line numbers those emails stand on, and the first of them
 * is chosen in the text — in a list of hundreds the person goes straight to
 * it rather than hunting for an email named in a notice.
 */
export function ServerSSOEmailsDialog({ title, note, initial, read, version, readFailed, busy, onSave, onClose }: {
  title: string;
  note: string;
  /** The list as the caller holds it; with read, the list is read from the server instead. */
  initial?: string[];
  read?: (signal: AbortSignal) => Promise<string[]>;
  /** Changes as the list read changes elsewhere: an untouched dialog reads it again. */
  version?: unknown;
  /** What a failed read says, when the server's answer has no words of its own. */
  readFailed?: string;
  busy: boolean;
  /** A change refused for its lines rejects with EmailListRefused. */
  onSave: SSODialogSave<EmailListChange>;
  onClose: () => void;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "common"]);
  // The list as it opened (was) and the text made of it.
  const [list, setList] = useState<{ was: string[]; text: string } | null>(read ? null : opened(initial ?? []));
  const [failed, setFailed] = useState("");
  const [refused, setRefused] = useState<{ said: string; lines: string } | null>(null);
  const [failure, setFailure] = useState("");
  const [reads, setReads] = useState(0);
  const areaRef = useRef<HTMLTextAreaElement>(null);
  const refusedId = useId();
  useEffect(() => {
    if (!read) return;
    const controller = new AbortController();
    read(controller.signal).then((emails) => {
      setList((current) => following(current, emails));
      setFailed("");
    }, (error: unknown) => {
      if (!controller.signal.aborted) setFailed(settingsErrorMessage(error, readFailed ?? t("serverSSO.readFailed")));
    });
    return () => controller.abort();
  }, [read, readFailed, reads, version, t]);
  const latestInitial = useRef(initial);
  latestInitial.current = initial;
  const initialText = (initial ?? []).join("\n");
  useEffect(() => {
    if (!read) setList((current) => following(current, latestInitial.current ?? []));
  }, [read, initialText]);
  // The textarea takes the caret once the list is there to edit, as it does
  // at once when the list came with the dialog.
  const loaded = list !== null;
  useEffect(() => {
    if (read && loaded) areaRef.current?.focus();
  }, [read, loaded]);
  const readAgain = useCallback(() => {
    setFailed("");
    setReads((value) => value + 1);
  }, []);
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || list === null) return;
    const { text } = list;
    const { add, remove, spans } = emailListChange(list.was, text);
    setRefused(null);
    setFailure("");
    if (!add.length && !remove.length) {
      onClose();
      return;
    }
    try {
      if (await onSave({ add, remove }, setFailure)) onClose();
    } catch (error) {
      if (!(error instanceof EmailListRefused)) throw error;
      setRefused({ said: error.message, lines: refusedLinesText(text, spans, error.places) });
      const first = spans[Math.min(...error.places)];
      if (first && areaRef.current) chooseTextareaRange(areaRef.current, first[0], first[1]);
    }
  };
  const text = list?.text ?? null;
  return (
    <SettingsFormDialog title={title} busy={busy} wide initialFocus={areaRef} onClose={onClose}>
      <form className={dialogs.dialogBody} onSubmit={(event) => void submit(event)} data-server-sso-emails-dialog>
        <p className={dialogs.dialogNote}>{note}</p>
        {text !== null ? (
          <label className={local.dialogField}>
            {t("serverSSO.emailsField")}
            <textarea ref={areaRef} rows={6} value={text} placeholder="person@example.com"
              onChange={(event) => { const value = event.target.value; setList((current) => current && { ...current, text: value }); }}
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
        ) : <SSODialogFailure>{failure}</SSODialogFailure>}
        <div className={dialogs.dialogActions}>
          <button type="button" className={dialogs.cancel} disabled={busy} onClick={onClose}>{t("common:actions.cancel")}</button>
          <button type="submit" className={dialogs.primary} disabled={busy || text === null}>{t("common:actions.save")}</button>
        </div>
      </form>
    </SettingsFormDialog>
  );
}

/** A list as the dialog opens on it: what it was, and its text, one a line. */
function opened(emails: string[]) {
  return { was: emails, text: emails.join("\n") };
}

/**
 * The dialog's list once the list is read again: still as it opened, it
 * opens on the new one; edited, it keeps its text and what it opened on, the
 * save sending only the lines edited.
 */
function following(current: { was: string[]; text: string } | null, emails: string[]) {
  if (current && current.text !== current.was.join("\n")) return current;
  if (current && current.was.join("\n") === emails.join("\n")) return current;
  return opened(emails);
}

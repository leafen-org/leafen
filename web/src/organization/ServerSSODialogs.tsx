import { type FormEvent, useCallback, useEffect, useId, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

import dialogs from "@/components/settings/DeveloperSettings.module.css";
import { SettingsFormDialog } from "@/components/settings/SettingsFormDialog";
import { ListNotice } from "@/components/settings/SettingsRowNotice";
import local from "@/components/settings/SettingsRows.module.css";
import { settingsErrorMessage, writeUncertainMark } from "@/lib/settingsErrors";
import { chooseTextareaRange } from "@/lib/textareaRangeInView";
import { X } from "@/icons/leafen";
import { ownWords } from "@/lib/textDirection";
import { CompanyGroupPeopleFinder, type FindPeople } from "./CompanyGroupPeopleFinder";
import people from "./CompanyGroupPeople.module.css";
import { groupGuestsSaid } from "./companyGroupGuests";
import { type EmailListChange, emailListChange, emailListEntries, EmailListRefused, type ListedPerson, refusedLinesText } from "./ssoEmailListRefusal";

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
 *
 * A list whose people can be found by name (find, a company group's) has that
 * over the text: one picked goes in the text by their email, and one who has
 * none — they came by a guest link, say — stands under it by name, as those
 * already on the list do; the save names them by their account's ID. The
 * guests of the server on it are named with what the list gives a guest.
 */
export function ServerSSOEmailsDialog({ title, note, initial, read, find, version, readFailed, busy, onSave, onClose }: {
  title: string;
  note: string;
  /** The list as the caller holds it; with read, the list is read from the server instead. */
  initial?: ListedPerson[];
  read?: (signal: AbortSignal) => Promise<ListedPerson[]>;
  find?: FindPeople;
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
  const [list, setList] = useState<OpenList | null>(read ? null : opened(initial ?? []));
  // Who was picked by name, for what is said of them; the list itself is the text and those named under it.
  const [picked, setPicked] = useState<ListedPerson[]>([]);
  const [failed, setFailed] = useState("");
  const [refused, setRefused] = useState<{ said: string; lines: string } | null>(null);
  const [failure, setFailure] = useState("");
  const [reads, setReads] = useState(0);
  const areaRef = useRef<HTMLTextAreaElement>(null);
  const refusedId = useId();
  useEffect(() => {
    if (!read) return;
    const controller = new AbortController();
    read(controller.signal).then((people) => {
      setList((current) => following(current, people));
      setFailed("");
    }, (error: unknown) => {
      if (!controller.signal.aborted) setFailed(settingsErrorMessage(error, readFailed ?? t("serverSSO.readFailed")));
    });
    return () => controller.abort();
  }, [read, readFailed, reads, version, t]);
  const latestInitial = useRef(initial);
  latestInitial.current = initial;
  const initialKey = (initial ?? []).map(keyOf).join("\n");
  useEffect(() => {
    if (!read) setList((current) => following(current, latestInitial.current ?? []));
  }, [read, initialKey]);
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
    const { add, remove, spans } = listChange(list);
    setRefused(null);
    setFailure("");
    if (!add.length && !remove.length) {
      onClose();
      return;
    }
    try {
      if (await onSave({ add, remove, known: [...picked, ...list.was] }, setFailure)) onClose();
    } catch (error) {
      if (!(error instanceof EmailListRefused)) throw error;
      setRefused({ said: error.message, lines: refusedLinesText(text, spans, error.places) });
      const first = spans[Math.min(...error.places)];
      if (first && areaRef.current) chooseTextareaRange(areaRef.current, first[0], first[1]);
    }
  };
  const text = list?.text ?? null;
  const written = new Set(list ? emailListEntries(list.text).emails.map((email) => email.toLowerCase()) : []);
  const onList = (person: ListedPerson) => person.email ? written.has(person.email.toLowerCase())
    : Boolean(list?.named.some((one) => one.userId === person.userId));
  const pick = (person: ListedPerson) => {
    setPicked((current) => [...current.filter((one) => one.userId !== person.userId), person]);
    setList((current) => current && (person.email ? { ...current, text: withLine(current.text, person.email) }
      : { ...current, named: [...current.named, person] }));
  };
  const guests = [...new Map([...(list?.was ?? []), ...picked].map((person) => [person.userId, person])).values()]
    .filter((person) => person.guest && onList(person));
  return (
    <SettingsFormDialog title={title} busy={busy} wide initialFocus={areaRef} onClose={onClose}>
      <form className={dialogs.dialogBody} onSubmit={(event) => void submit(event)} data-server-sso-emails-dialog>
        <p className={dialogs.dialogNote}>{note}</p>
        {find && text !== null ? <CompanyGroupPeopleFinder find={find} onList={onList} busy={busy} onPick={pick} /> : null}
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
        {list?.named.length ? (
          <div className={local.dialogField} data-server-sso-named>
            {t("serverSSO.namedPeople")}
            <div className={people.named}>
              {list.named.map((person) => (
                <span key={person.userId} className={people.chip} data-server-sso-named-person={person.userId}><span {...ownWords()}>{person.name}</span>
                  <button type="button" disabled={busy} aria-label={t("groupCreateRemoveMember", { name: person.name })}
                    onClick={() => setList((current) => current && { ...current, named: current.named.filter((one) => one.userId !== person.userId) })}>
                    <X size="tiny" aria-hidden="true" />
                  </button>
                </span>
              ))}
            </div>
          </div>
        ) : null}
        {guests.length ? <p className={dialogs.dialogNote} data-server-sso-guests>{groupGuestsSaid(guests)}</p> : null}
        <div className={dialogs.dialogActions}>
          <button type="button" className={dialogs.cancel} disabled={busy} onClick={onClose}>{t("common:actions.cancel")}</button>
          <button type="submit" className={dialogs.primary} disabled={busy || text === null}>{t("common:actions.save")}</button>
        </div>
      </form>
    </SettingsFormDialog>
  );
}

/** The list as it opened (was), and what the dialog holds of it now: the text of those with an email, one a line, and those without. */
type OpenList = { was: ListedPerson[]; text: string; named: ListedPerson[] };

function opened(was: ListedPerson[]): OpenList {
  return { was, text: textOf(was), named: was.filter((person) => !person.email) };
}

const keyOf = (person: ListedPerson) => person.email || person.userId;
const textOf = (list: ListedPerson[]) => list.flatMap((person) => person.email || []).join("\n");

/** The text with one more email on a line of its own. */
function withLine(text: string, email: string) {
  const kept = text.trimEnd();
  return kept ? `${kept}\n${email}` : email;
}

/** What the dialog's list changes against the list it opened on: the lines of the text, then those without an email by their account's ID. */
function listChange(list: OpenList) {
  const { add, remove, spans } = emailListChange(list.was.flatMap((person) => person.email || []), list.text);
  const were = list.was.filter((person) => !person.email);
  const missingFrom = (others: ListedPerson[]) => (person: ListedPerson) => !others.some((one) => one.userId === person.userId);
  return { add: [...add, ...list.named.filter(missingFrom(were)).map(keyOf)], remove: [...remove, ...were.filter(missingFrom(list.named)).map(keyOf)], spans };
}

/**
 * The dialog's list once the list is read again: still as it opened, it
 * opens on the new one; edited, it keeps its text and what it opened on, the
 * save sending only the lines edited.
 */
function following(current: OpenList | null, people: ListedPerson[]) {
  if (current) {
    const { add, remove } = listChange(current);
    if (current.text !== textOf(current.was) || add.length || remove.length) return current;
    if (current.was.map(keyOf).join("\n") === people.map(keyOf).join("\n")) return current;
  }
  return opened(people);
}

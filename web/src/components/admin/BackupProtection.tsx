import { useEffect, useRef, useState } from "react";
import { useAttemptNotice } from "@/lib/useNoticeFor";
import { useTranslation } from "react-i18next";
import { api } from "../../api";
import { administratorErrorCodes, type AdministratorScheduledBackup as Schedule } from "../../administratorWire.generated";
import { LeafenApiError } from "../../apiTransport";
import { productErrorMessage } from "../../lib/productErrorPresentation";
import { serverComputerContext } from "../../lib/serverComputer";
import { joinSentences } from "@/lib/sentenceGap";
import type { Session } from "../../types";
import styles from "./AdministratorSettingsPage.module.css";
import { SettingField, SettingRow } from "./AdministratorSettingRows";
import { protectionRequiredText } from "./scheduledBackupFolderWords";
import { listMessage } from "./backupRestoreMessages";
import { backupPlaceUnavailable, backupRefusalDetails, scheduledBackupFailureText } from "./scheduledBackupFailure";
import dataStyles from "./AdministratorDataManagement.module.css";
import { useCopyNotice } from "@/lib/copyNotice";
import { useShownOnce } from "@/lib/shownOnce";

type Translate = (key: string, options?: Record<string, unknown>) => string;

/**
 * The backups' protection: what opens the backups — a recovery
 * code the server makes and shows once, a password, or both — each wrapping
 * the backups' own key, so either opens them and changing one seals nothing
 * again. A new code opens nothing until its person says they saved it: left
 * before that, the one there was goes on. A place off this computer takes no backup until one exists; a
 * caller that needs one first (backing up to a cloud folder) asks for the
 * code and goes on once it is saved.
 */
export function BackupProtection({ session, schedule, onSchedule, askCode, onCodeSaved, onCodeCancelled }: {
  session: Session;
  schedule: Schedule;
  onSchedule: (schedule: Schedule) => void;
  /** Make a recovery code now, as a caller that needs one asks. */
  askCode?: boolean;
  /** With the schedule as keeping the code left it: its revision has moved. */
  onCodeSaved?: (now: Schedule) => void;
  onCodeCancelled?: () => void;
}) {
  const { t, i18n } = useTranslation("serverConsole");
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  // The code the server showed once, what says it is saved, whether it is the first way
  // to open the backups, and whether it takes another code's place.
  const [made, setMade] = useShownOnce<{ code: string; receipt?: string; first: boolean; replaces: boolean }>(`backup-code:${session.user.id}`);
  const code = made?.code ?? "";
  const copy = useCopyNotice();
  const [choosing, setChoosing] = useState(false);
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [error, setError] = useAttemptNotice<string>(password, confirm);
  const mounted = useRef(true);
  const protection = schedule.protection;
  const protectedNow = protection.code || protection.password;
  // Backups made before are sealed in place by the next backup.
  const firstSealed = schedule.snapshots > 0 ? t("protection.firstSealedEarlier") : t("protection.firstSealed");

  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; };
  }, []);

  useEffect(() => {
    if (askCode && !code && !busy) void makeCode();
    // Asked once each time the caller asks.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [askCode]);

  // A code made because the caller asked comes into sight with the focus: the
  // press that asked was elsewhere, and its button goes.
  const copyRef = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (!code || !askCode) return;
    const button = copyRef.current;
    button?.scrollIntoView({ block: "nearest" });
    button?.focus({ preventScroll: true });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [code]);

  async function run(action: () => Promise<Schedule | null>, done?: string) {
    if (busy) return false;
    setBusy(true);
    setError("");
    setMessage("");
    try {
      const next = await action();
      if (!mounted.current) return false;
      if (next) onSchedule(next);
      if (done) setMessage(done);
      return true;
    } catch (cause) {
      if (mounted.current) setError(protectionMessage(cause, t, schedule.target));
      // Another code was kept since: the one shown opens nothing and never will.
      if (cause instanceof LeafenApiError && cause.code === administratorErrorCodes.backupCodeSuperseded) {
        setMade(null);
        const now = await api.scheduledBackup(session).catch(() => null);
        if (now && mounted.current) onSchedule(now.schedule);
      }
      return false;
    } finally {
      if (mounted.current) setBusy(false);
    }
  }

  async function makeCode() {
    await run(async () => {
      const result = await api.createBackupRecoveryCode(session);
      // What opens the backups as the code is shown, which may have changed since this page read it. A
      // server from before answers with its code among it already.
      const there = result.codeReceipt ? result.schedule.protection : protection;
      setMade({ code: result.code, receipt: result.codeReceipt, first: !there.code && !there.password, replaces: there.code });
      return result.schedule;
    });
  }

  async function savePassword() {
    if (password !== confirm) {
      setError(t("protection.passwordMismatch"));
      return;
    }
    const saved = await run(async () => (await api.setBackupPassword(session, password)).schedule,
      protection.password ? t("protection.passwordChanged") : protectedNow ? t("protection.passwordAdded") : firstSealed);
    if (saved) {
      setPassword("");
      setConfirm("");
      setChoosing(false);
    }
  }

  async function copyCode() {
    await copy(code);
  }

  function printCode() {
    // Not "noopener": that makes window.open answer null, and this page
    // writes the code into the window it opens. Its tie back to this page is
    // cut as soon as it is open.
    const page = window.open("", "_blank", "width=480,height=360");
    if (!page) return;
    page.opener = null;
    page.document.title = t("protection.printTitle");
    const heading = page.document.createElement("h1");
    heading.textContent = t("protection.printTitle");
    const shown = page.document.createElement("pre");
    shown.textContent = code;
    shown.style.fontSize = "20px";
    // Beside the code, as the settings say of the one that opens the backups.
    const day = page.document.createElement("p");
    day.textContent = t("protection.madeOn", { date: madeDay(new Date().toISOString(), i18n.language) });
    const note = page.document.createElement("p");
    note.textContent = t("protection.codeHelp");
    page.document.body.append(heading, shown, day, note);
    page.print();
  }

  async function codeSaved() {
    if (!made) return;
    const { receipt, first, replaces } = made;
    // A server from before says nothing to say it with: its code opens the backups as it is made.
    let now = schedule;
    const saved = receipt ? await run(async () => { now = (await api.keepBackupRecoveryCode(session, receipt)).schedule; return now; }) : true;
    if (!saved) return;
    setMade(null);
    setMessage(first ? firstSealed : replaces ? t("protection.codeReplaced") : t("protection.codeAdded"));
    onCodeSaved?.(now);
  }

  function codeLeft() {
    setMade(null);
    setError("");
    if (askCode) onCodeCancelled?.();
  }

  if (schedule.setByEnvironment) return null;
  // 설정's rows: what opens the backups, each with its button (2026-11-05: a box of
  // "설정됨/없음" over a row of up to five buttons).
  const dropping = Boolean(protection.code && protection.password);
  // A password it won't take is said under the field to put right, whatever else failed under the rows.
  const weak = choosing && error === t("protection.weak") ? error : "";
  const unlike = choosing && error === t("protection.passwordMismatch") ? error : "";
  return (
    <section className={styles.section} aria-labelledby="backup-protection-title" data-backup-protection={protectedNow ? "on" : "off"}>
      <div id="backup-protection-title" className={styles.sectionTitle}>{t("protection.title")}</div>
      <div className={styles.settingRows}>
        <SettingRow title={t("protection.code")} description={<span data-backup-protection-code={protection.code ? "on" : "off"}>{!protection.code ? t("protection.none")
          : protection.codeMadeAt ? t("protection.keptSince", { date: madeDay(protection.codeMadeAt, i18n.language) }) : t("protection.kept")}</span>}>
          <span className={styles.settingEnd}>
            {dropping ? (
              <button type="button" className={styles.secondaryButton} disabled={busy || Boolean(code)}
                onClick={() => void run(async () => (await api.dropBackupProtection(session, "code")).schedule)} data-backup-drop-code>
                {t("protection.dropCode")}
              </button>
            ) : null}
            <button type="button" className={styles.secondaryButton} disabled={busy || Boolean(code)}
              onClick={() => void makeCode()} data-backup-make-code>
              {protection.code ? t("protection.newCode") : t("protection.makeCode")}
            </button>
          </span>
        </SettingRow>
        <SettingRow title={t("protection.password")} description={<span data-backup-protection-password={protection.password ? "on" : "off"}>{protection.password ? t("protection.kept") : t("protection.none")}</span>}>
          <span className={styles.settingEnd}>
            {dropping ? (
              <button type="button" className={styles.secondaryButton} disabled={busy}
                onClick={() => void run(async () => (await api.dropBackupProtection(session, "password")).schedule)} data-backup-drop-password>
                {t("protection.dropPassword")}
              </button>
            ) : null}
            <button type="button" className={styles.secondaryButton} disabled={busy || choosing}
              onClick={() => { setChoosing(true); setError(""); }} data-backup-choose-password>
              {protection.password ? t("protection.changePassword") : t("protection.choosePassword")}
            </button>
          </span>
        </SettingRow>
      {code ? (
        <div className={styles.tunnelFields} data-backup-recovery-code>
          <p className={styles.emailProviderMeta}>{t("protection.codeShownOnce")}</p>
          <code className={styles.recoveryCode} data-backup-recovery-code-value>{code}</code>
          {made?.receipt && made.replaces ? <p className={styles.emailProviderMeta} data-backup-recovery-code-replaces>{t("protection.codeReplaces")}</p> : null}
          <div className={dataStyles.actions}>
            <button ref={copyRef} type="button" className={styles.secondaryButton} onClick={() => void copyCode()} data-backup-recovery-code-copy>
              {t("protection.copy")}
            </button>
            <button type="button" className={styles.secondaryButton} onClick={printCode} data-backup-recovery-code-print>
              {t("protection.print")}
            </button>
            {made?.receipt ? (
              <button type="button" className={styles.secondaryButton} disabled={busy} onClick={codeLeft} data-backup-recovery-code-cancel>
                {t("protection.cancel")}
              </button>
            ) : null}
            <button type="button" className={styles.primaryButton} disabled={busy} onClick={() => void codeSaved()} data-backup-recovery-code-saved>
              {t("protection.saved")}
            </button>
          </div>
          <p className={styles.emailProviderMeta}>{t("protection.codeHelp")}</p>
        </div>
      ) : choosing ? (
        <div className={styles.tunnelFields} data-backup-password-form>
          <SettingField title={t("protection.newPassword")} error={weak}>
            <input type="password" autoComplete="new-password" value={password} disabled={busy}
              onChange={(event) => setPassword(event.target.value)} data-backup-password />
          </SettingField>
          <SettingField title={t("protection.confirmPassword")} error={unlike}>
            <input type="password" autoComplete="new-password" value={confirm} disabled={busy}
              onChange={(event) => setConfirm(event.target.value)} data-backup-password-confirm />
          </SettingField>
          <p className={styles.emailProviderMeta}>{t("protection.passwordHelp")}</p>
          {protection.password ? <p className={styles.emailProviderMeta} data-backup-password-replaces>{t("protection.passwordReplaces")}</p> : null}
          <div className={dataStyles.actions}>
            <button type="button" className={styles.secondaryButton} disabled={busy}
              onClick={() => { setChoosing(false); setPassword(""); setConfirm(""); setError(""); }} data-backup-password-cancel>
              {t("protection.cancel")}
            </button>
            <button type="button" className={styles.primaryButton} disabled={busy || !password || !confirm}
              onClick={() => void savePassword()} data-backup-password-save>
              {t("protection.setPassword")}
            </button>
          </div>
        </div>
      ) : null}
        {askCode && !code && onCodeCancelled ? (
          <div><button type="button" className={styles.secondaryButton} disabled={busy} onClick={onCodeCancelled}>{t("protection.cancel")}</button></div>
        ) : null}
        {!protectedNow && protection.required ? (
          <p className={styles.errorText} role="alert" data-error data-backup-protection-required>{protectionRequiredText(t)}</p>
        ) : null}
        <p className={styles.settingNote}>{protectedNow ? t("protection.help") : t("protection.offHelp", { context: serverComputerContext() })}</p>
        {message ? <p className={styles.settingNote} role="status">{message}</p> : null}
        {error && !weak && !unlike ? <p className={styles.errorText} role="alert" data-error>{error}</p> : null}
      </div>
    </section>
  );
}

/**
 * Backups at the place this server can't open yet — another server's, being
 * restored here — opened with their recovery code or password, which this
 * server then keeps to open and go on writing them.
 */
export function BackupOpener({ session, target, onSchedule }: { session: Session; target: string; onSchedule: (schedule: Schedule) => void }) {
  const { t } = useTranslation("serverConsole");
  const [secret, setSecret] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useAttemptNotice<string>(secret);
  const wrong = error === t("protection.openerWrong") ? error : "";
  const mounted = useRef(true);

  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; };
  }, []);

  async function open() {
    if (busy || !secret) return;
    setBusy(true);
    setError("");
    try {
      const result = await api.openBackups(session, secret);
      if (!mounted.current) return;
      setSecret("");
      onSchedule(result.schedule);
    } catch (cause) {
      if (mounted.current) setError(openerMessage(cause, target, t));
    } finally {
      if (mounted.current) setBusy(false);
    }
  }

  return (
    <form className={`${styles.tunnelFields} ${dataStyles.opener}`} data-backup-opener onSubmit={(event) => { event.preventDefault(); void open(); }}>
      <SettingField title={t("protection.openLabel")} error={wrong}>
        <input type="password" autoComplete="off" spellCheck={false} value={secret} disabled={busy}
          onChange={(event) => setSecret(event.target.value)} data-backup-opener-secret />
      </SettingField>
      <div className={dataStyles.actions}>
        <button type="submit" className={styles.secondaryButton} disabled={busy || !secret} data-backup-opener-open>
          {t("protection.open")}
        </button>
      </div>
      <p className={styles.emailProviderMeta}>{t("protection.openHelp")}</p>
      {error && !wrong ? <p className={styles.errorText} role="alert" data-error>{error}</p> : null}
    </form>
  );
}

// Backups whose place didn't give their keys, or gave damaged ones, say so as the list of them does.
function openerMessage(error: unknown, target: string, t: Translate) {
  if (error instanceof LeafenApiError) {
    if (error.code === administratorErrorCodes.scheduledBackupSnapshotUnavailable) {
      return joinSentences([t("protection.keysDamaged"), backupRefusalDetails(error, t)]);
    }
    if (backupPlaceUnavailable(error.code) || error.code === administratorErrorCodes.scheduledBackupWebDAVUnauthorized
      || error.code === administratorErrorCodes.scheduledBackupS3Unauthorized) return listMessage(error, target, t);
  }
  return protectionMessage(error, t);
}

/** The day a code was made, as the person's language writes one. */
function madeDay(at: string, language: string) {
  return new Date(at).toLocaleDateString(language, { dateStyle: "long" });
}

/** Why a change of what opens the backups was refused: target is their place's kind, "" where it isn't known, and left out for what changes nothing. */
export function protectionMessage(error: unknown, t: Translate, target?: string) {
  if (error instanceof LeafenApiError) {
    if (error.code === administratorErrorCodes.backupCodeSuperseded) return t("protection.codeSuperseded");
    if (error.code === administratorErrorCodes.scheduledBackupPlaceOpened) return t("protection.othersBackups");
    // The backups' place didn't take the change: what opened them before still does.
    if (target !== undefined && (backupPlaceUnavailable(error.code) || error.code === administratorErrorCodes.scheduledBackupNoSpace
      || error.code === administratorErrorCodes.scheduledBackupWebDAVUnauthorized
      || error.code === administratorErrorCodes.scheduledBackupS3Unauthorized)) {
      return joinSentences([t("protection.keptOld"), target && scheduledBackupFailureText(error.code, target, t), backupRefusalDetails(error, t)]);
    }
    if (target !== undefined && error.code === administratorErrorCodes.scheduledBackupSnapshotUnavailable) {
      return joinSentences([t("protection.keysDamaged"), backupRefusalDetails(error, t)]);
    }
    if (error.code === administratorErrorCodes.backupOpenerWrong) return t("protection.openerWrong");
    if (error.code === administratorErrorCodes.backupPasswordWeak) return t("protection.weak");
    if (error.code === administratorErrorCodes.backupProtectionLast) return t("protection.last");
  }
  return productErrorMessage(error, "administratorScheduledBackup.save");
}

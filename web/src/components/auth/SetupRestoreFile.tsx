import { type DragEvent, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { formatFileSize } from "@/components/database/files";
import type { SetupRestoreFile as BackupFile } from "@/lib/setupRestore";
import { sendSetupRestoreFile } from "@/lib/setupRestoreUpload";
import styles from "../AuthGate.module.css";
import own from "./SetupRestore.module.css";

/**
 * A backup file on this device, the zip Settings makes, sent to a new server
 * for its restore: chosen or dropped here, with how much of it has gone, and
 * let go of again. What it turned out to be is the restore's to show.
 */
export function SetupRestoreFilePicker({ setupCode, disabled, onSending, onFound, onRefused }: {
  setupCode: string;
  disabled: boolean;
  onSending: () => void;
  /** All of it is there: the backup it is, or null where it is none. */
  onFound: (file: BackupFile | null) => void;
  onRefused: (cause: unknown) => void;
}) {
  const { t } = useTranslation("authGate");
  const input = useRef<HTMLInputElement>(null);
  const [file, setFile] = useState<File | null>(null);
  const [sent, setSent] = useState(0);
  const [over, setOver] = useState(false);
  const sending = useRef<AbortController | null>(null);
  useEffect(() => () => sending.current?.abort(), []);

  async function send(chosen: File | undefined) {
    if (!chosen || disabled) return;
    sending.current?.abort();
    const going = new AbortController();
    sending.current = going;
    onSending();
    setSent(0);
    setFile(chosen);
    try {
      const whole = await sendSetupRestoreFile(chosen, setupCode.trim(), (bytes) => { if (!going.signal.aborted) setSent(bytes); }, going.signal);
      if (!going.signal.aborted) onFound(whole.file ?? null);
    } catch (cause) {
      if (!going.signal.aborted) onRefused(cause);
    } finally {
      if (sending.current === going) {
        sending.current = null;
        setFile(null);
      }
    }
  }

  const drop = (event: DragEvent) => {
    event.preventDefault();
    setOver(false);
    void send(event.dataTransfer.files[0]);
  };
  if (file) {
    const part = Math.floor((sent / file.size) * 100);
    return (
      <div className={own.sending} data-setup-restore-sending>
        <span>{file.name}</span>
        <progress max={file.size} value={sent} aria-label={t("setupRestoreFileSending")} />
        <small role="status">{t("setupRestoreFileSent", { sent: formatFileSize(sent), all: formatFileSize(file.size), part })}</small>
        <button type="button" className={styles.linkButton} onClick={() => sending.current?.abort()} data-setup-restore-sending-stop>{t("setupRestoreFileStop")}</button>
      </div>
    );
  }
  return (
    <div className={own.drop} data-over={over || undefined} onDragOver={(event) => { event.preventDefault(); setOver(true); }} onDragLeave={() => setOver(false)} onDrop={drop}>
      <input ref={input} type="file" accept=".zip,application/zip" hidden tabIndex={-1} aria-hidden="true" data-setup-restore-file
        onChange={(event) => { void send(event.target.files?.[0]); event.target.value = ""; }} />
      <button type="button" className={styles.secondary} disabled={disabled} onClick={() => input.current?.click()} data-setup-restore-file-choose>{t("setupRestoreFileChoose")}</button>
      <p className={styles.fieldHelp}>{t("setupRestoreFileHelp")}</p>
    </div>
  );
}

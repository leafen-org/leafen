import { useState } from "react";
import { useTranslation } from "react-i18next";
import { EyeIcon, EyeSlashIcon } from "@/icons/leafen";
import styles from "../AuthGate.module.css";
import own from "./SetupRestore.module.css";

const WRONG_ID = "setup-restore-secret-wrong";

/**
 * What opens a place's sealed backups, a password or a recovery code, on a
 * new server's restore. A recovery code is copied from paper, so it can be
 * shown as it is typed; one that opens none of them says so under it.
 */
export function SetupRestoreSecret({ value, disabled, wrong, onChange, note, control = { "data-setup-restore-secret": "" } }: {
  value: string;
  disabled: boolean;
  wrong: boolean;
  onChange: (value: string) => void;
  /** Said after its name. */
  note?: string;
  control?: Record<`data-${string}`, string>;
}) {
  const { t } = useTranslation("authGate");
  const [shown, setShown] = useState(false);
  return (
    <div className={own.field}>
      <label className={styles.label} htmlFor="setup-restore-secret">{t("setupRestoreSecret")}{note ? ` · ${note}` : ""}</label>
      <div className={own.secret}>
        <input id="setup-restore-secret" className={styles.input} type={shown ? "text" : "password"} value={value} disabled={disabled} autoComplete="off"
          autoCapitalize="off" autoCorrect="off" spellCheck={false} {...(wrong ? { "aria-invalid": true, "aria-describedby": WRONG_ID } : {})}
          onChange={(event) => onChange(event.target.value)} {...control} />
        <button type="button" disabled={disabled} aria-pressed={shown} aria-label={t(shown ? "setupRestoreSecretHide" : "setupRestoreSecretShow")}
          onClick={() => setShown(!shown)} data-setup-restore-secret-show>
          {shown ? <EyeSlashIcon size="small" aria-hidden="true" /> : <EyeIcon size="small" aria-hidden="true" />}
        </button>
      </div>
      {wrong ? <p id={WRONG_ID} className={styles.error} role="alert" data-setup-restore-secret-wrong>{t("setupRestoreSecretWrong")}</p> : null}
    </div>
  );
}

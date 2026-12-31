import { type FormEvent, useId, useRef, useState } from "react";
import { useAttemptNotice } from "@/lib/useNoticeFor";
import { createRoot, type Root } from "react-dom/client";
import { useTranslation } from "react-i18next";
import { appPlatformBounds, type AppCredential } from "@/appPlatformWire.generated";
import { appText } from "@/components/admin/administratorAppsApi";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import styles from "./AppCredentialDialog.module.css";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";

let host: HTMLDivElement | null = null;
let root: Root | null = null;
let answerOpen: ((saved: boolean) => void) | null = null;
let asked = 0;

/**
 * Leafen's window — never the app's frame — where a person types what an
 * app asks for, such as their mail account. It says the app never sees it
 * and suggests an app password;
 * `save` keeps it on the server, and the window answers whether it did.
 */
export function enterAppCredential(request: {
  appName: string;
  credential: AppCredential;
  language: string;
  save(values: Record<string, string>): Promise<void>;
}): Promise<boolean> {
  if (typeof document === "undefined") return Promise.resolve(false);
  answerOpen?.(false);
  if (!host || !host.isConnected) {
    host = document.createElement("div");
    host.dataset.appCredentialHost = "";
    // Drawn over everything: nothing that hides the page outside a window keeps it hidden (ConfirmActionDialog.tsx).
    host.dataset.reactAriaTopLayer = "";
    document.body.append(host);
    root = createRoot(host);
  }
  return new Promise((resolve) => {
    const answer = (saved: boolean | null) => {
      if (answerOpen !== answer) return;
      answerOpen = null;
      root?.render(null);
      resolve(saved ?? false);
    };
    answerOpen = answer;
    // Each is a window of its own: nothing typed in the last one stands in it.
    root?.render(<AppCredentialDialog key={++asked} {...request} onAnswer={answer} />);
  });
}

function AppCredentialDialog({ appName, credential, language, save, onAnswer }: {
  appName: string;
  credential: AppCredential;
  language: string;
  save(values: Record<string, string>): Promise<void>;
  onAnswer(saved: boolean | null): void;
}) {
  const { t } = useTranslation("common");
  const titleId = useId();
  const dialogRef = useRef<HTMLFormElement>(null);
  const firstRef = useRef<HTMLInputElement>(null);
  const [values, setValues] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const [error, setError] = useAttemptNotice<string>(values);
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [dialogRef.current?.parentElement], restoreFocus: true,
    onEscape: () => { if (!busy) onAnswer(false); }, initialFocus: firstRef,
  });
  const name = appText(credential.name, language);
  const complete = credential.fields.every((field) => (values[field.key] ?? "") !== "");

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (!complete || busy) return;
    // Said here, of the field at fault, rather than as a save that failed.
    for (const field of credential.fields) {
      const bytes = new TextEncoder().encode(values[field.key]).length;
      const why = bytes > appPlatformBounds.credentialValueMaxBytes ? "long" : field.secret && bytes < appPlatformBounds.credentialSecretMin ? "short" : null;
      if (!why) continue;
      setError(t(`appHost.credential.${why}`, { field: appText(field.name, language) }));
      dialogRef.current?.querySelector<HTMLInputElement>(`[data-app-credential-field="${field.key}"]`)?.focus();
      return;
    }
    setBusy(true);
    setError("");
    try {
      await save(values);
      onAnswer(true);
    } catch (failure) {
      setBusy(false);
      setError(String(failure instanceof Error ? failure.message : failure).includes("credentials")
        ? t("appHost.credential.off") : heldRefusalReason(failure) || t("appHost.credential.failed"));
    }
  }

  return (
    <div className={styles.overlay} style={{ zIndex }}>
      <Backdrop className={styles.backdrop} disabled={busy}
        onClick={() => onAnswer(false)} />
      <form ref={dialogRef} className={styles.dialog} role="dialog" aria-modal="true" aria-labelledby={titleId}
        data-app-credential-dialog={credential.key} onSubmit={(event) => void submit(event)}>
        <h2 id={titleId} className={styles.title}>{t("appHost.credential.title", { app: appName, name })}</h2>
        <p className={styles.note}>{t("appHost.credential.sealed", { app: appName })}</p>
        {credential.help ? <p className={styles.note}>{appText(credential.help, language)}</p> : null}
        <p className={styles.note}>{t("appHost.credential.appPassword")}</p>
        {credential.fields.map((field, index) => (
          <label key={field.key} className={styles.field}>
            {appText(field.name, language)}
            <input ref={index === 0 ? firstRef : undefined} type={field.secret ? "password" : "text"}
              autoComplete={field.secret ? "new-password" : "off"} spellCheck={false} disabled={busy}
              value={values[field.key] ?? ""} data-app-credential-field={field.key}
              onChange={(event) => setValues((current) => ({ ...current, [field.key]: event.target.value }))} />
          </label>
        ))}
        {error ? <p className={styles.error} role="alert">{error}</p> : null}
        <div className={styles.actions}>
          <button type="button" className={styles.cancel} disabled={busy} onClick={() => onAnswer(false)}>{t("appHost.credential.cancel")}</button>
          <button type="submit" className={styles.save} disabled={busy || !complete} data-app-credential-save>{t("appHost.credential.save")}</button>
        </div>
      </form>
    </div>
  );
}

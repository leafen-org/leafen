import { type FormEvent, useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { request } from "@/apiTransport";
import { appRegistrationOperations, type AppRegistration } from "@/appRegistrationWire.generated";
import { AppSelect } from "@/components/AppSelect";
import { useProductPages } from "@/components/product/productPagesContext";
import { useHeldKeyDays } from "@/lib/heldKeyDays";
import { newId } from "@/lib/ids";
import {
  createInternalConnection, rememberInternalConnectionSecret, ROTATING_LIFETIMES, type InternalConnectionTokenLifetime,
} from "@/lib/internalConnections";
import { developerConnectionHref, pushRoute } from "@/lib/router";
import { X } from "@/icons/leafen";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { usePromiseKeptOnReadAgain } from "@/lib/readAgainPromise";
import { serverUrl } from "@/lib/serverOrigin";
import { writeUncertainMark } from "@/lib/settingsErrors";
import { type MakeOnce, useSendAgainWhenAnswered } from "@/lib/uncertainWrites";
import type { Session } from "@/types";
import styles from "@/components/settings/DeveloperSettings.module.css";
import { connectionErrorMessage } from "./connectionRefusal";
import portal from "./DeveloperSelect.module.css";
import { WorkspaceMark } from "./DeveloperToolsTables";
import { LifetimeChoice, lifetimesWithin } from "./InternalConnectionLifetimeDialog";
import { NewMark } from "./InternalConnectionTokenCard";
import { AutoRotateRow } from "./InternalConnectionAutoRotate";
import rotation from "./InternalConnectionRotation.module.css";
import own from "./DeveloperConnectionDialog.module.css";
import chip from "./InternalConnection.module.css";

/**
 * "신규 연결": its name, the workspace it is made in
 * ("개발 워크스페이스"), then "인증 방법" —
 * "API 토큰", first, an internal connection of this workspace with its own
 * token, or "OAuth", an app, each opened on its page once made: a token's is
 * shown there once, and an app's client ID is what its maker needs next. An
 * app is made with its return addresses and whom it acts as, and sends people
 * to /oauth/authorize for the native API with a key's scope, the address the
 * window shows. A token connection's "토큰 만료" is how long each of its tokens works, none unless chosen;
 * where the workspace's organization holds keys to fewer days, only those
 * within them, the longest unless chosen.
 */
export function DeveloperConnectionDialog({ session, makeInternal, onCreated, onClose }: {
  session: Session; onCreated(): void; onClose(): void;
  /** Runs a token connection's make so one sent without the answer isn't made twice. */
  makeInternal: MakeOnce;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "common"]);
  const titleId = useId();
  const overlayRef = useRef<HTMLDivElement>(null), dialogRef = useRef<HTMLElement>(null), closeRef = useRef<HTMLButtonElement>(null);
  const [name, setName] = useState("");
  const [redirects, setRedirects] = useState("");
  const [actsAs, setActsAs] = useState<AppRegistration["actsAs"]>("person");
  const pages = useProductPages();
  // An API token connection is a workspace's: someone in none makes an app (OAuth), which is its person's.
  const inNone = pages?.noWorkspace === true;
  const [method, setMethod] = useState<"token" | "oauth">(inNone ? "oauth" : "token");
  const workspaceId = pages?.workspaceId ?? "";
  const workspace = pages?.workspaces?.find((candidate) => candidate.id === workspaceId);
  const heldDays = useHeldKeyDays(session, workspaceId || undefined);
  const [lifetime, setLifetime] = useState<InternalConnectionTokenLifetime>("");
  const [autoRotate, setAutoRotate] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  // A token connection the list read again didn't hold wasn't made: the window stays, its promise kept.
  usePromiseKeptOnReadAgain(error, () => setError(""));
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: () => { if (!busy) onClose(); }, initialFocus: closeRef,
  });
  const appRequest = useRef<{ intent: string; requestId: string } | null>(null);
  const sendAgain = useSendAgainWhenAnswered();
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    await send();
  }
  async function send() {
    if (busy || !name.trim() || (method === "oauth" && !redirects.trim()) || (method === "token" && !workspaceId)) return;
    setBusy(true);
    setError("");
    try {
      if (method === "token") {
        const offered = lifetimesWithin(heldDays);
        const chosen = offered.includes(lifetime) ? lifetime : offered[offered.length - 1];
        const made = await makeInternal(() => createInternalConnection(session, workspaceId, name.trim(), chosen,
          autoRotate && ROTATING_LIFETIMES.has(chosen)));
        if (made.secret) rememberInternalConnectionSecret(made.id, made.secret);
        onCreated();
        pushRoute(developerConnectionHref(made.id));
        return;
      }
      // The same app asked for again goes as the same request, which the
      // server answers with the one it made (lib/uncertainWrites.ts).
      const redirectUris = redirects.split(/\s+/u).filter(Boolean);
      const intent = JSON.stringify([name.trim(), redirectUris, actsAs]);
      if (appRequest.current?.intent !== intent) appRequest.current = { intent, requestId: newId() };
      const app = await request<AppRegistration>(appRegistrationOperations.create.path, {
        method: appRegistrationOperations.create.method,
        body: JSON.stringify({ requestId: appRequest.current.requestId, name: name.trim(), redirectUris, actsAs }),
      }, session);
      onCreated();
      pushRoute(developerConnectionHref(app.id));
    } catch (failure) {
      // An app's registration that went unanswered is sent again, the same,
      // once the server answers (an internal connection is found in the list).
      if (method === "oauth") sendAgain(failure, () => send());
      setError(connectionErrorMessage(failure, t, true));
    } finally {
      setBusy(false);
    }
  }
  const authorize = serverUrl("/oauth/authorize"), resource = serverUrl("/api/leafen/v1");
  return createPortal(
    <div ref={overlayRef} className={styles.overlay} style={{ zIndex }} data-developer-connection-dialog>
      <Backdrop className={styles.backdrop} disabled={busy} onClick={onClose} />
      <section ref={dialogRef} className={`${styles.dialog} ${own.dialog}`} role="dialog" aria-modal="true" aria-labelledby={titleId}
        aria-busy={busy || undefined}>
        {/* The title, its × and the line under it stay while the rest scrolls. */}
        <div className={`${styles.dialogHead} ${own.head}`}>
          <h2 id={titleId} className={`${styles.dialogTitle} ${own.title}`}>{t("developerTools.newConnection")}</h2>
          <button ref={closeRef} type="button" className={`${styles.dialogClose} ${own.close}`} aria-label={t("common:actions.close")} disabled={busy}
            onClick={onClose}><X size="small" aria-hidden="true" /></button>
        </div>
        <p className={`${styles.dialogLead} ${own.lead}`}>{t("developerTools.newConnectionDescription")}</p>
        <form className={`${styles.dialogBody} ${own.body}`} onSubmit={(event) => void submit(event)}>
          <label className={styles.field}>
            <span className={`${styles.fieldLabel} ${own.label}`}>{t("developerTools.connection.name")}</span>
            <input type="text" value={name} maxLength={method === "token" ? 100 : 200} data-app-name className={own.input}
              placeholder={t("developerTools.namePlaceholder", { name: session.user.name || session.user.email })}
              onChange={(event) => setName(event.target.value)} />
          </label>
          {/* Where the connection is made, which it keeps; an
              OAuth app is registered on the server under its person, in no workspace, which its note says. */}
          {workspace ? <div className={styles.field} data-connection-dev-workspace>
            <span className={`${styles.fieldLabel} ${own.label}`}>{t("developerTools.devWorkspace")}</span>
            <span className={`${chip.chipField} ${own.chipBox}`}><span className={chip.chip}><WorkspaceMark workspace={workspace} />{workspace.name}</span></span>
            <span className={`${styles.fieldNote} ${own.note}`} data-dev-workspace-note={method}>
              {t(method === "oauth" ? "developerTools.devWorkspaceOAuthNote" : "developerTools.devWorkspaceNote")}</span>
          </div> : null}
          <div className={styles.field} role="radiogroup" aria-label={t("developerTools.authMethod")}>
            <span className={`${styles.fieldLabel} ${own.label}`}>{t("developerTools.authMethod")}</span>
            {(["token", "oauth"] as const).map((choice) => (
              <label key={choice} className={`${styles.methodChoice} ${own.method}`} data-checked={method === choice ? "true" : undefined} data-auth-method={choice}>
                <input type="radio" name={`${titleId}-method`} checked={method === choice} disabled={inNone && choice === "token"}
                  onChange={() => setMethod(choice)} />
                <span><strong>{t(`developerTools.authMethods.${choice}`)}</strong><small>{t(inNone && choice === "token" ? "developerTools.authMethods.tokenNoWorkspace" : `developerTools.authMethods.${choice}Note`)}</small></span>
              </label>
            ))}
          </div>
          {method === "token" ? <div className={styles.expiryRow} data-connection-token-expiration>
            <span className={styles.expiryText}>
              <span className={`${styles.fieldLabel} ${own.label} ${rotation.marked}`}>{t("developerTools.tokenExpiration")}<NewMark /></span>
              <span className={`${styles.fieldNote} ${own.note}`}>{t("developerTools.tokenExpirationNote")}</span>
            </span>
            <LifetimeChoice value={lifetime} onChange={setLifetime} heldDays={heldDays} label={t("developerTools.tokenExpiration")} />
          </div> : null}
          {/* "자동 교체" under it for a lifetime of 30 days or more. */}
          {method === "token" && ROTATING_LIFETIMES.has(lifetimesWithin(heldDays).includes(lifetime) ? lifetime : lifetimesWithin(heldDays).at(-1) ?? "")
            ? <AutoRotateRow on={autoRotate} onChange={setAutoRotate} labelClass={own.label} noteClass={own.note} /> : null}
          {method === "oauth" ? <>
          {/* Said as the app will act: as each person who allows it, or as its own account where an owner installs it. */}
          <p className={`${styles.dialogNote} ${own.note}`} data-app-description={actsAs}>{t(actsAs === "integration" ? "appsDescriptionIntegration" : "appsDescription")}</p>
          <code className={styles.secret} data-app-authorize-template>
            {`${authorize}?response_type=code&client_id=<id>&redirect_uri=<address>&scope=read|content|structure|admin&resource=${resource}&state=…&code_challenge=…&code_challenge_method=S256`}
          </code>
          <label className={styles.field}>
            <span className={`${styles.fieldLabel} ${own.label}`}>{t("appRedirects")}</span>
            <input type="text" value={redirects} placeholder="https://example.com/callback" data-app-redirects className={own.input}
              onChange={(event) => setRedirects(event.target.value)} />
          </label>
          <label className={styles.field}>
            <span className={`${styles.fieldLabel} ${own.label}`}>{t("appActsAs")}</span>
            <AppSelect aria-label={t("appActsAs")} value={actsAs} data-app-acts-as
              className={`${portal.select} ${own.choice}`} settingsList menuWidth={200} menuGap={0} menuAlign="start" menuFitsWords
              onChange={(event) => setActsAs(event.target.value as AppRegistration["actsAs"])}>
              <option value="person">{t("appActsAsPerson")}</option>
              <option value="integration">{t("appActsAsIntegration")}</option>
            </AppSelect>
            {/* Kept as registered, as the development workspace above is. */}
            <span className={`${styles.fieldNote} ${own.note}`} data-app-acts-as-note>{t("developerTools.actsAsNote")}</span>
          </label>
          </> : null}
          {error ? <div className={styles.error} role="alert" {...writeUncertainMark(error)}>{error}</div> : null}
          {/* Its one button, without "취소": the × closes it. */}
          <div className={styles.dialogActions}>
            <button type="submit" className={`${styles.primary} ${own.create}`}
              disabled={busy || !name.trim() || (method === "oauth" && !redirects.trim())}>{t("developerTools.createConnection")}</button>
          </div>
        </form>
      </section>
    </div>,
    document.body,
  );
}

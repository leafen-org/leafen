import { useState } from "react";
import { useTranslation } from "react-i18next";
import { LeafenApiError } from "@/apiTransport";
import { CalendarIcon, Copy, EyeIcon, EyeSlashIcon } from "@/icons/leafen";
import { RefreshInCircleIcon } from "@/icons/leafen/drawnMarkIcons";
import { copyText } from "@/lib/copyText";
import { activeDateLocale } from "@/lib/i18n";
import {
  INTERNAL_CONNECTION_API_PATH, listInternalConnections, renewInternalConnectionToken, revealInternalConnectionToken, takeInternalConnectionSecret,
  type InternalConnection,
} from "@/lib/internalConnections";
import { isKeyPolicyRefusal } from "@/lib/keyRefusal";
import { serverUrl } from "@/lib/serverOrigin";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import type { Session, Workspace } from "@/types";
import { KeyRefusalNotice, KeyRowFailure } from "@/components/settings/KeyRefusalNotice";
import { WorkspaceMark } from "./DeveloperToolsTables";
import { askTokenRefresh } from "./DeveloperQuestions";
import { InternalConnectionLifetimeDialog, lifetimeWord } from "./InternalConnectionLifetimeDialog";
import styles from "./DeveloperTools.module.css";
import own from "./InternalConnection.module.css";
import rotation from "./InternalConnectionRotation.module.css";
import { GuideInlineLink } from "@/components/GuideHelp";

/** The small blue "New" mark after a field's name, on what was added lately. */
export function NewMark() {
  const { t } = useTranslation("workspaceSettingsDialog");
  return <span className={rotation.newMark}>{t("developerTools.internal.newMark")}</span>;
}

/**
 * "API 통합 토큰": two columns — its
 * workspace and its client ID, then its token and "새 토큰 만료일" — the
 * token masked until its eye is pressed, made just now too, as an MCP
 * token's key is: a screen shared or captured
 * shows dots. One made again on purpose (renew) shows, to be copied. Under
 * the token, when it ends ("만료되지 않음" for one that doesn't); under the
 * lifetime, that it holds for each new token. Last, the address its requests
 * go to, as an MCP token's page has its server's.
 */
export function InternalConnectionTokenCard({ session, workspace, connection, onConnection }: {
  session: Session; workspace: Workspace; connection: InternalConnection; onConnection(connection: InternalConnection): void;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "common"]);
  const [secret, setSecret] = useState(() => takeInternalConnectionSecret(connection.id));
  const [shown, setShown] = useState(false);
  const [unsealed, setUnsealed] = useState(false);
  const [lifetimeOpen, setLifetimeOpen] = useState(false);
  // What a press on the token's row met, said there: a refresh keys turned
  // off refuse, or another failure of the row's.
  const [refreshRefused, setRefreshRefused] = useState(false);
  const [tokenError, setTokenError] = useState("");
  const apiAddress = serverUrl(INTERNAL_CONNECTION_API_PATH);
  const longDate = (value: number) => new Intl.DateTimeFormat(activeDateLocale(), { dateStyle: "long" }).format(value);

  // Asked when the token it replaces stops: in seven days, or at once.
  // Where its organization allows no keys it isn't made again: refused at
  // the press with why, beside the token and with nothing asked, as the
  // server refuses it — the page read again behind it, so a policy changed
  // since clears the refusal and the next press asks.
  async function renew() {
    setTokenError("");
    const reread = () => void listInternalConnections(session, workspace.id).then((items) => {
      const read = items.find((item) => item.id === connection.id);
      if (read) onConnection(read);
      if (read && read.keyRefusal !== "keysOff") setRefreshRefused(false);
    }, () => undefined);
    if (connection.keyRefusal === "keysOff") {
      setRefreshRefused(true);
      return reread();
    }
    setRefreshRefused(false);
    const revokeOld = await askTokenRefresh("internal", connection.revokeLaterBy);
    if (!revokeOld) return;
    try {
      const renewed = await renewInternalConnectionToken(session, workspace.id, connection.id, revokeOld);
      onConnection(renewed);
      setSecret(renewed.secret ?? "");
      setShown(true);
    } catch (failure) {
      if (!isKeyPolicyRefusal(failure)) return setTokenError(settingsErrorMessage(failure, t("appFailed")));
      setRefreshRefused(true);
      reread();
    }
  }
  // revealed is the token, asked of the server the first time it is shown or
  // copied; one made before tokens were kept can't be shown again.
  async function revealed() {
    if (secret) return secret;
    try {
      const value = await revealInternalConnectionToken(session, workspace.id, connection.id);
      setSecret(value);
      return value;
    } catch (failure) {
      if (failure instanceof LeafenApiError && failure.status === 404) setUnsealed(true);
      else setTokenError(settingsErrorMessage(failure, t("appFailed")));
      return "";
    }
  }
  async function toggleShown() {
    if (shown) setShown(false);
    else if (await revealed()) setShown(true);
  }

  return (
    <section className={styles.card} data-connection-card="token">
      <h2 className={styles.cardTitle}>{t("developerTools.internal.token")}</h2>
      <p className={styles.description}>{t("developerTools.internal.tokenDescription")}<GuideInlineLink place="connections" words="connections"
        after={t("developerTools.internal.tokenDescription")} /></p>
      <div className={styles.fieldGrid}>
        <div className={styles.cardField}>
          <span>{t("developerTools.internal.workspace")}</span>
          <span className={own.chipField}><span className={own.chip}><WorkspaceMark workspace={workspace} />{workspace.name}</span></span>
        </div>
        <div className={styles.cardField}>
          <span className={rotation.marked}>{t("developerTools.connection.clientId")}<NewMark /></span>
          <span className={styles.secretRow} data-connection-client-id>
            <code className={own.token}>{connection.clientId}</code>
            <span className={own.tokenActions}>
              <button type="button" className={styles.icon} aria-label={t("developerTools.connection.copy")} title={t("developerTools.connection.copy")}
                onClick={() => void copyText(connection.clientId)}><Copy size="small" aria-hidden="true" /></button>
            </span>
          </span>
        </div>
        <div className={styles.cardField}>
          <span>{t("developerTools.internal.tokenLabel")}</span>
          <span className={styles.secretRow} data-connection-token>
            <code className={own.token}>{secret && shown ? secret : unsealed ? connection.tokenHint : "•".repeat(32)}</code>
            <span className={own.tokenActions}>
              {unsealed ? null : <button type="button" className={styles.icon} aria-label={t(shown ? "developerTools.internal.hide" : "developerTools.internal.show")}
                title={t(shown ? "developerTools.internal.hide" : "developerTools.internal.show")} data-connection-token-show onClick={() => void toggleShown()}>
                {shown ? <EyeSlashIcon size="small" aria-hidden="true" /> : <EyeIcon size="small" aria-hidden="true" />}</button>}
              <button type="button" className={styles.icon} aria-label={t("developerTools.internal.renew")}
                title={t("developerTools.internal.renewedAt", { date: longDate(connection.tokenMadeAt) })}
                data-connection-token-renew onClick={() => void renew()}><RefreshInCircleIcon size="small" aria-hidden="true" /></button>
              <button type="button" className={styles.icon} aria-label={t("developerTools.connection.copy")} title={t("developerTools.connection.copy")}
                disabled={unsealed} onClick={() => void revealed().then((value) => { if (value) void copyText(value); })}><Copy size="small" aria-hidden="true" /></button>
            </span>
          </span>
          {unsealed ? <small className={own.note}>{t("developerTools.internal.tokenOnce")}</small> : null}
          {/* When it ends: that its organization's key policy set the day only where it did, else the day its lifetime gave it. */}
          {connection.expiresAt ? <small className={own.note} data-connection-token-expires={connection.expiryHeld ? "policy" : "chosen"}>
            {t(connection.expiryHeld ? "developerTools.internal.tokenExpires" : "developerTools.internal.tokenEnds", { date: longDate(connection.expiresAt) })}</small>
            : <small className={own.note} data-connection-token-expires="never">{t("developerTools.internal.tokenNoExpiry")}</small>}
          {/* "자동 교체" on: when a new token replaces it (internal/app/notion_internal_connection_auto_rotation.go). */}
          {connection.rotatesAt ? <small className={own.note} data-connection-token-rotates>
            {t("developerTools.internal.tokenRotates", { date: longDate(connection.rotatesAt) })}</small> : null}
          {/* Where its organization's key policy refuses the token, why, and — past its days — that refreshing it here makes one within them;
              a refresh keys turned off refused, that it can't be made again until they are allowed. */}
          <KeyRowFailure message={tokenError} />
          <KeyRefusalNotice refusal={refreshRefused ? "keysOff" : connection.keyRefusal} next={refreshRefused ? "refresh" : "here"}
            workspaces={workspace.name} alert={refreshRefused} />
        </div>
        <div className={styles.cardField}>
          <span className={rotation.marked}>{t("developerTools.internal.lifetime")}<NewMark /></span>
          <span>
            <button type="button" className={rotation.lifetimeButton} data-connection-token-lifetime={connection.tokenLifetime || "never"}
              onClick={() => setLifetimeOpen(true)}>
              <CalendarIcon size="small" aria-hidden="true" />{lifetimeWord(t, connection.tokenLifetime)}</button>
          </span>
          <small className={own.note}>{t("developerTools.internal.lifetimeNote")}</small>
        </div>
        <div className={styles.cardField}>
          <span>{t("developerTools.internal.apiAddress")}</span>
          <span className={styles.secretRow} data-connection-api-address>
            <code className={own.token}>{apiAddress}</code>
            <span className={own.tokenActions}>
              <button type="button" className={styles.icon} aria-label={t("developerTools.connection.copy")} title={t("developerTools.connection.copy")}
                onClick={() => void copyText(apiAddress)}><Copy size="small" aria-hidden="true" /></button>
            </span>
          </span>
          <small className={own.note}>{t("developerTools.internal.apiAddressNote")}</small>
        </div>
      </div>
      {lifetimeOpen ? <InternalConnectionLifetimeDialog session={session} workspaceId={workspace.id} connection={connection}
        onSaved={onConnection} onClose={() => setLifetimeOpen(false)} /> : null}
    </section>
  );
}

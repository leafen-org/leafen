import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { AppSelect } from "@/components/AppSelect";
import { EyeIcon, EyeSlashIcon } from "@/icons/leafen";
import { connectionKey } from "@/lib/agentConnection";
import { type AgentReach, REACHES_ALL, reachPageIds, reachUndecided } from "@/lib/agentReach";
import { type AgentKeyLifetime, keyLifetimeOffered, keyLifetimesWithin, useHeldKeyDays } from "@/lib/heldKeyDays";
import type { Session } from "@/types";
import { AgentReachChoice } from "./AgentReachChoice";
import { KEY_LIFETIME_KEYS, keyLifetimeEnd } from "./KeyLifetimeRow";
import type { useWorkspaceAIConnections } from "./useWorkspaceAIConnections";
import { styles } from "./workspaceSettingsOverviewStyles";

// The key while hidden: as many dots as an MCP token's page shows for its key.
const KEY_HIDDEN = "•".repeat(32);

/**
 * Agents' "Keys you make": a key made by hand, each an MCP token, with its
 * name, the pages it reaches and how long it lives; once made, its connection URI and its key, each
 * with a copy, and the way to its own page, where an MCP token's tools and pages are
 * chosen — the page the refusals of what only its person chooses send them to
 * (internal/app/user_key_person_only_screens.go).
 */
export function WorkspaceManualKeys({ session, connections, workspaceId, capacityFull, copy, onOpenPage, onChooseApps }: {
  session: Session;
  connections: ReturnType<typeof useWorkspaceAIConnections>;
  workspaceId: string;
  capacityFull: boolean;
  copy(value: string, said: string): unknown;
  /** Opens a connection's own page, outside the settings window. */
  onOpenPage(id: string): void;
  /** Chooses the apps of the key just made, where apps may be installed. */
  onChooseApps?: (id: string) => void;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const [formOpen, setFormOpen] = useState(false);
  const [name, setName] = useState("");
  // The pages it reaches, every one its person reads here unless chosen: held to them from its first moment.
  const [reach, setReach] = useState<AgentReach>(REACHES_ALL);
  const [picking, setPicking] = useState(false);
  useEffect(() => setReach(REACHES_ALL), [workspaceId]);
  // Closing the key's choices hands focus back to the button that opened them.
  const openRef = useRef<HTMLButtonElement>(null);
  // How long the key lives: a year unless chosen, or with no
  // expiry, within the days this workspace's organization holds keys to (lib/heldKeyDays).
  const [chosenLifetime, setLifetime] = useState<AgentKeyLifetime>("1y");
  const heldDays = useHeldKeyDays(session, workspaceId);
  const lifetime = keyLifetimeOffered(chosenLifetime, heldDays, true);
  const ends = keyLifetimeEnd(lifetime, heldDays);
  const createdUri = connections.createdConnectionUri;
  const createdKey = connectionKey(createdUri);
  // The key just made shows in a line of its own, hidden with an eye that
  // shows it, as an MCP token's page shows its key; the URI that carries it
  // hides it the same (2026-12-02: the key read only inside the URI's
  // "#key=", where some took another value for it, and stood on the screen
  // for anyone looking). The copy buttons copy them whole. A new key starts
  // hidden.
  const [shownFor, setShownFor] = useState("");
  const keyShown = Boolean(createdKey) && shownFor === createdUri;
  const uriShown = createdKey && !keyShown ? createdUri.replace(createdKey, KEY_HIDDEN) : createdUri;
  return (
    <div className={styles.plainGroup}>
      <div className={styles.securityRow}>
        <div className={styles.securityInstruction}>
          <strong>{t("manualTokensTitle")}</strong>
          <span>{t("manualTokensDesc")}</span>
        </div>
        {formOpen ? null : (
          <button ref={openRef} type="button" className={styles.secondaryButton} data-manual-key-open
            onClick={() => { setName(t("manualKeyName")); setReach(REACHES_ALL); setFormOpen(true); }} disabled={capacityFull}>
            {t("createToken")}
          </button>
        )}
      </div>
      {/* The key's choices show once its button is pressed, as a settings list's form does. */}
      {formOpen ? <>
        {/* Its name, as the developer tools' new MCP token takes one: it names the key in the
            list above, on its page and in the records, so it is shown to keep or change. */}
        <div className={styles.securityRow}>
          <label className={styles.securityInstruction}>
            <strong>{t("developerTools.mcpTokenName")}</strong>
            <span>{t("developerTools.mcpTokenNameHint")}</span>
            <span className={styles.securitySecret}>
              <input type="text" value={name} maxLength={255} autoFocus data-manual-key-name
                placeholder={t("developerTools.mcpTokenNamePlaceholder")} onFocus={(event) => event.currentTarget.select()}
                onChange={(event) => setName(event.target.value)} />
            </span>
          </label>
        </div>
        <AgentReachChoice inRows forKey session={session} workspaceId={workspaceId} reach={reach} onChange={setReach}
          picking={picking} onPicking={setPicking} />
        <div className={styles.securityRow}>
          <label className={styles.securityInstruction}>
            <strong>{t("personalAccessTokenExpiryLabel")}</strong>
            <span>{ends ? t("personalAccessTokenExpiryNote", { date: ends }) : t("keyNoExpiryNote")}</span>
            <AppSelect aria-label={t("personalAccessTokenExpiryLabel")} value={lifetime} data-key-lifetime
              onChange={(event) => setLifetime(event.target.value as AgentKeyLifetime)}>
              {keyLifetimesWithin(heldDays, true).map((each) => <option key={each} value={each}>{t(KEY_LIFETIME_KEYS[each])}</option>)}
            </AppSelect>
          </label>
        </div>
        <div className={styles.keyFormActions} data-manual-key-actions>
          <button type="button" className={styles.secondaryButton}
            onClick={() => { setFormOpen(false); requestAnimationFrame(() => openRef.current?.focus()); }}>{t("common:actions.cancel")}</button>
          <button type="button" className={styles.primaryButton}
            onClick={() => {
              if (reachUndecided(reach)) return setPicking(true);
              void connections.createManualConnection({ clientName: name.trim(), expiresIn: lifetime, pageIds: reachPageIds(reach) }).then(() => setFormOpen(false));
            }}
            disabled={connections.busyActions.has("manual-token") || capacityFull || !name.trim()}>
            {t("createToken")}
          </button>
        </div>
      </> : null}
      {createdUri ? (
        <div className={styles.recoveryCodes}>
          <div className={styles.recoveryHeader}>
            <div>
              <strong>{t("newManualTokenTitle")}</strong>
              <span>{t("newManualTokenDesc")}</span>
            </div>
            <span className={styles.recoveryActions}>
              <button type="button" className={styles.secondaryButton}
                onClick={() => void copy(createdUri, t("mcpSnippetCopied"))}>
                {t("copyUri")}
              </button>
            </span>
          </div>
          <code data-created-uri>{uriShown}</code>
          {createdKey ? <div className={styles.recoveryHeader} data-created-api-key>
            <div>
              <strong>{t("apiKeyTitle")}</strong>
              <span>{t("apiKeyDesc")}</span>
            </div>
            <span className={styles.recoveryActions}>
              <button type="button" className={styles.secondaryButton} aria-label={t("developerTools.mcpToken.showOrHide")}
                aria-pressed={keyShown} data-created-api-key-show onClick={() => setShownFor(keyShown ? "" : createdUri)}>
                {keyShown ? <EyeSlashIcon size="small" aria-hidden="true" /> : <EyeIcon size="small" aria-hidden="true" />}
              </button>
              <button type="button" className={styles.secondaryButton}
                onClick={() => void copy(createdKey, t("apiKeyCopied"))}>
                {t("copyApiKey")}
              </button>
            </span>
          </div> : null}
          {createdKey ? <code data-created-api-key-value={keyShown ? "shown" : "hidden"}>{keyShown ? createdKey : KEY_HIDDEN}</code> : null}
          {/* Its tools and pages are chosen on its page, as one made in the developer tools goes there. */}
          {connections.createdConnectionId ? <div className={styles.recoveryHeader} data-created-connection-page>
            <div>
              <strong>{t("agents.openPage")}</strong>
              <span>{t("agents.openPageNewKey")}</span>
            </div>
            <span className={styles.recoveryActions}>
              <button type="button" className={styles.secondaryButton}
                onClick={() => onOpenPage(connections.createdConnectionId)}>{t("agents.openPage")}</button>
            </span>
          </div> : null}
          {onChooseApps && connections.createdConnectionId ? <div className={styles.recoveryHeader}>
            <div>
              <strong>{t("connectionApps.open")}</strong>
              <span>{t("connectionApps.newKey")}</span>
            </div>
            <span className={styles.recoveryActions}>
              <button type="button" className={styles.secondaryButton} data-created-connection-apps
                onClick={() => onChooseApps(connections.createdConnectionId)}>
                {t("connectionApps.choose")}
              </button>
            </span>
          </div> : null}
        </div>
      ) : null}
    </div>
  );
}

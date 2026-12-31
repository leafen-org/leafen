import { useEffect, useRef, useState } from "react";
import { Trans, useTranslation } from "react-i18next";

import { api } from "../../api";
import { mcpConsentService, runMCPConsentAction } from "../../lib/mcpConsentService";
import { useReadGeneration, useRequestGeneration } from "../../lib/useReadGeneration";
import { mcpOAuthErrorCodes, type MCPAuthorizationConsent } from "../../mcpOAuth";
import type { Session, Workspace } from "../../types";
import styles from "./MCPAuthorizationPage.module.css";
import { ConsentReturnPlace } from "./ConsentReturnPlace";
import { keysFocusHolder } from "@/lib/lastPress";
import { useAgentMessengerLine } from "@/lib/agentMessengerLine";
import { errorField } from "@/lib/errorField";
import { PAGES_PATH } from "@/lib/pagesEntrance";
import { sentenceGap } from "@/lib/sentenceGap";
import { ownWords } from "@/lib/textDirection";
import { pagesAddress } from "@/lib/pagesAddressSpace.mjs";

// A workspace's box the keys' focus is in takes the keyboard's ring (data-keys-within).
keysFocusHolder(styles.workspace);

type MCPAuthorizationPageProps = {
  authorizationRequest: string;
  session: Session;
};

// How few connections left before the screen says so.
const CONNECTIONS_NOTICE_LEFT = 4;

function mergeWorkspaces(current: Workspace[], next: Workspace[]) {
  const byId = new Map(current.map((workspace) => [workspace.id, workspace]));
  for (const workspace of next) byId.set(workspace.id, workspace);
  return [...byId.values()];
}

// A workspace an app keeps its data in, one an import is staging in, or the person's own.
function consentWorkspaceKind(workspace: Workspace): "own" | "app" | "staging" {
  if (workspace.appInstallId) return "app";
  return workspace.staging ? "staging" : "own";
}

export function MCPAuthorizationPage({ authorizationRequest, session }: MCPAuthorizationPageProps) {
  const { t } = useTranslation("authGate");
  const headingRef = useRef<HTMLHeadingElement>(null);
  const [consent, setConsent] = useState<MCPAuthorizationConsent | null>(null);
  const [workspaces, setWorkspaces] = useState<Workspace[]>([]);
  const [selected, setSelected] = useState<string[]>([]);
  // An app that acts as itself is installed in one workspace as a guest
  // (it sees the pages shared with it) or a member.
  const [role, setRole] = useState<"guest" | "member">("guest");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  // The person's tick that they know where the code goes back, which the
  // server asks for a self-given name returning off this computer.
  const [trusted, setTrusted] = useState(false);
  // The answer to a web agent waiting at the tunnel's address.
  const [answered, setAnswered] = useState<"allowed" | "denied" | null>(null);
  const messengerLine = useAgentMessengerLine();
  const beginConsentRead = useReadGeneration({
    principalId: session.user.id,
    sessionToken: session.token,
    route: `mcp-consent:${authorizationRequest}`,
  });
  const beginConsentAction = useRequestGeneration({
    principalId: session.user.id,
    sessionToken: session.token,
    route: `mcp-consent-action:${authorizationRequest}`,
  });

  useEffect(() => {
    const read = beginConsentRead();
    setConsent(null);
    setWorkspaces([]);
    setSelected([]);
    setTrusted(false);
    setBusy(false);
    setError("");
    mcpConsentService.initial(session, authorizationRequest, read.signal)
      .then((next) => {
        if (!read.isCurrent()) return;
        setConsent(next);
        setWorkspaces(next.workspaces);
        // The person's own workspaces start chosen; an app's or an import's
        // space only when they choose it (2026-10-16: nothing was chosen,
        // and those looked like the rest).
        if (!next.integration) setSelected(next.workspaces.filter((place) => consentWorkspaceKind(place) === "own").map((place) => place.id).sort());
        window.requestAnimationFrame(() => headingRef.current?.focus());
      })
      .catch(() => {
        if (read.isCurrent()) setError(t("mcpConsent.loadFailed"));
      });
  }, [authorizationRequest, beginConsentRead, session]);

  // The person's connections are full: approving would fail, so the screen
  // says why and reads the count again when they come back from settings,
  // at once each time: they left to make room, and wait to approve.
  const connectionsFull = Boolean(consent && consent.connectionLimit > 0
    && consent.activeConnections >= consent.connectionLimit);
  const connectionsLeft = consent ? consent.connectionLimit - consent.activeConnections : 0;
  useEffect(() => {
    if (!connectionsFull) return;
    const recount = () => {
      mcpConsentService.initial(session, authorizationRequest)
        .then((next) => setConsent((current) => current ? { ...current, activeConnections: next.activeConnections } : current))
        .catch(() => undefined);
    };
    window.addEventListener("focus", recount);
    return () => window.removeEventListener("focus", recount);
  }, [authorizationRequest, connectionsFull, session]);

  function toggleWorkspace(workspaceId: string, checked: boolean) {
    if (consent?.integration) {
      setSelected(checked ? [workspaceId] : []);
      return;
    }
    setSelected((current) => checked
      ? [...current, workspaceId].sort()
      : current.filter((id) => id !== workspaceId));
  }

  function navigateToClient(redirectUrl: string) {
    window.location.assign(redirectUrl);
  }

  async function loadMore() {
    if (!consent?.hasMore || !consent.nextCursor || busy) return;
    const read = beginConsentRead();
    setBusy(true);
    setError("");
    try {
      const result = await mcpConsentService.continueOrRestart(
        session,
        authorizationRequest,
        consent.nextCursor,
        consent.membershipSnapshot,
        read.signal,
      );
      if (!read.isCurrent()) return;
      const next = result.consent;
      const nextWorkspaces = result.restarted
        ? next.workspaces
        : mergeWorkspaces(workspaces, next.workspaces);
      setWorkspaces(nextWorkspaces);
      setSelected((current) => current.filter((id) => (
        nextWorkspaces.some((workspace) => workspace.id === id)
      )));
      setConsent(next);
    } catch {
      if (read.isCurrent()) setError(t("mcpConsent.moreWorkspacesFailed"));
    } finally {
      if (read.isCurrent()) setBusy(false);
    }
  }

  async function approve() {
    if ((!agent && selected.length === 0) || busy || untrusted) return;
    const action = beginConsentAction();
    setBusy(true);
    setError("");
    await runMCPConsentAction({
      execute: (signal) => api.approveMCPAuthorization(
        session,
        authorizationRequest,
        selected,
        { signal, integrationRole: consent?.integration ? role : undefined },
      ),
      generation: action,
      navigate: navigateToClient,
      answeredRemotely: () => setAnswered("allowed"),
      publishFailure: (cause) => {
        const code = errorField(cause, "code");
        if (code === mcpOAuthErrorCodes.connectionCapacity) {
          setConsent((current) => current ? { ...current, activeConnections: Math.max(current.activeConnections, current.connectionLimit) } : current);
        } else if (errorField(cause, "causeKey") === "organizationKeysOff") {
          // No organization of the workspaces chosen takes keys (internal/app/mcp_oauth_consent_key_policy.go).
          setError(t("workspaceSettingsDialog:agents.allowCodeRefused.organizationKeysOff"));
        } else {
          setError(t(code === mcpOAuthErrorCodes.requestCapacity ? "mcpConsent.waitingFull" : "mcpConsent.approveFailed"));
        }
        setBusy(false);
      },
    });
  }

  async function deny() {
    if (busy) return;
    const action = beginConsentAction();
    setBusy(true);
    setError("");
    await runMCPConsentAction({
      execute: (signal) => api.denyMCPAuthorization(session, authorizationRequest, { signal }),
      generation: action,
      navigate: navigateToClient,
      answeredRemotely: () => setAnswered("denied"),
      publishFailure: () => {
        setError(t("mcpConsent.denyFailed"));
        setBusy(false);
      },
    });
  }

  // An app asking for the native API names the key scope it would get.
  const app = Boolean(consent?.resource.endsWith("/api/leafen/v1"));
  // An agent's program asking for Leafen's MCP makes an agent connection: it
  // works as the person in all their workspaces, so none are chosen here
  // (internal/app/connection_person_rights.go). An app registered with
  // Leafen (lapp_) still chooses them.
  const agent = Boolean(consent && !app && !consent.integration && !consent.client.id.startsWith("lapp_"));
  // An agent connection that would reach none of the person's workspaces —
  // they are only a guest here and the organization that shared pages with
  // them turned guests' agents off, or they have none yet — or whose
  // workspaces' organizations all turned keys off, can't be made:
  // the screen says why in place of an "연결 허용" lying pressed down, and
  // "거부" answers the agent's program (mcp_oauth_consent_standing.go).
  const refusal = agent ? consent?.agentRefusal : undefined;
  // Allowing waits for the tick the server asked for, if it asked.
  const untrusted = Boolean(consent?.client.confirmReturn && !trusted);
  // A guest's agent works on the pages shared with them, with the guest's
  // own access, and is let go in their agents' settings as a member's is;
  // the screen says so for one who is only a guest here, as the code's
  // confirm and the agent's question do (the server's agentConnectGuestOnly).
  const guestOnly = agent && workspaces.length > 0 && workspaces.every((place) => place.guest);
  if (answered) {
    return (
      <main className={styles.layout}>
        <section className={styles.card} aria-labelledby="mcp-authorization-title" data-mcp-consent-remote={answered}>
          <img className={styles.mark} src="/mark-128.png" alt="" width="48" height="48" />
          <h1 id="mcp-authorization-title" tabIndex={-1}>{app ? t("mcpConsent.appTitle") : t("mcpConsent.title")}</h1>
          <p className={styles.intro} role="status">{t(answered === "allowed" ? "mcpConsent.remoteAllowed" : "mcpConsent.remoteDenied")}</p>
          <div className={styles.actions}>
            <button className={styles.allow} type="button" onClick={() => window.location.assign(PAGES_PATH)}>{t("mcpConsent.backToWorkspace")}</button>
          </div>
        </section>
      </main>
    );
  }
  return (
    <main className={styles.layout}>
      <section className={styles.card} aria-labelledby="mcp-authorization-title">
        <img className={styles.mark} src="/mark-128.png" alt="" width="48" height="48" />
        <h1 id="mcp-authorization-title" ref={headingRef} tabIndex={-1}>
          {app ? t("mcpConsent.appTitle") : t("mcpConsent.title")}
        </h1>
        {consent ? (
          <>
            <p className={styles.intro}>
              <Trans t={t} i18nKey={agent ? "mcpConsent.agentIntro" : "mcpConsent.chooseWorkspaces"} values={{ client: consent.client.name }}
                components={{ client: <span className={styles.clientName} /> }} />
            </p>
            {refusal ? (
              <p className={styles.error} role="alert" data-mcp-consent-refusal={refusal}>
                {t(refusal === "guest" ? "mcpConsent.agentRefusedGuest" : `workspaceSettingsDialog:agents.allowCodeRefused.${refusal}`)}
              </p>
            ) : (
              <p className={styles.permissionNote} data-app-scope={app ? consent.scopes[0] : undefined}>
                {consent.integration ? t(`mcpConsent.integrationAccess.${consent.scopes[0]}`)
                  : app ? t(`mcpConsent.appAccess.${consent.scopes[0]}`) : guestOnly ? t("mcpConsent.agentAccessGuest")
                  : agent && workspaces.length === 0 ? t("mcpConsent.agentAccessNoWorkspace")
                  : agent ? t("mcpConsent.agentAccess") : t("mcpConsent.access")}
              </p>
            )}
            {/* An agent's connection reaches the messenger too, where it writes in its person's name unasked. */}
            {agent && !refusal && messengerLine ? (
              <p className={styles.permissionNote} data-agent-messenger-line>{messengerLine}</p>
            ) : null}
            {connectionsFull ? (
              <p className={styles.error} role="alert" data-mcp-consent-capacity="full">
                {t("mcpConsent.connectionsFull", { limit: consent.connectionLimit })}{sentenceGap(t("mcpConsent.connectionsFull", { limit: consent.connectionLimit }))}
                <a href={pagesAddress("/settings?section=connections")} target="_blank" rel="noopener">{t("mcpConsent.manageConnections")}</a>
              </p>
            ) : consent.connectionLimit > 0 && connectionsLeft <= CONNECTIONS_NOTICE_LEFT ? (
              <p className={styles.permissionNote} data-mcp-consent-capacity="near">
                {t("mcpConsent.connectionsNear", { count: connectionsLeft, left: connectionsLeft, limit: consent.connectionLimit })}
              </p>
            ) : null}
            {consent.integration ? (
              <fieldset className={styles.workspaceSet} disabled={busy} data-integration-role>
                <legend>{t("mcpConsent.integrationLegend")}</legend>
                <p className={styles.permissionNote}>{t("mcpConsent.integrationNote")}</p>
                <div>
                  {(["guest", "member"] as const).map((kind) => (
                    <label className={styles.workspace} key={kind} data-chosen={role === kind || undefined}>
                      <input type="radio" name="integration-role" checked={role === kind} onChange={() => setRole(kind)} />
                      <span>{t(kind === "guest" ? "mcpConsent.integrationGuest" : "mcpConsent.integrationMember")}</span>
                    </label>
                  ))}
                </div>
              </fieldset>
            ) : null}
            {agent ? null : <fieldset className={styles.workspaceSet} disabled={busy}>
              <legend>{t("mcpConsent.workspacesLegend")}</legend>
              {(["own", "app", "staging"] as const).map((kind) => {
                const places = workspaces.filter((workspace) => consentWorkspaceKind(workspace) === kind);
                if (places.length === 0) return null;
                return (
                  <div key={kind} data-mcp-consent-workspaces={kind}>
                    {kind !== "own" ? <p className={styles.permissionNote}>{t(`mcpConsent.${kind}SpacesNote`)}</p> : null}
                    {places.map((workspace) => (
                      <label className={styles.workspace} key={workspace.id}
                        data-chosen={consent.integration && selected.includes(workspace.id) || undefined}>
                        <input
                          type={consent.integration ? "radio" : "checkbox"}
                          name={consent.integration ? "integration-workspace" : undefined}
                          checked={selected.includes(workspace.id)}
                          onChange={(event) => toggleWorkspace(workspace.id, event.target.checked)}
                        />
                        <span {...ownWords()}>{workspace.name}</span>
                      </label>
                    ))}
                  </div>
                );
              })}
              {consent.hasMore && (
                <button className={styles.more} type="button" onClick={() => void loadMore()} disabled={busy}>
                  {t("mcpConsent.moreWorkspaces")}
                </button>
              )}
            </fieldset>}
            {refusal ? null : (
              <ConsentReturnPlace host={consent.client.returnHost} here={consent.client.returnsHere}
                name={consent.client.verifiedDomain ? "verified" : "unverified"} verifiedDomain={consent.client.verifiedDomain}
                confirm={consent.client.confirmReturn ? { checked: trusted, disabled: busy, onChange: setTrusted } : undefined} />
            )}
            <div className={styles.actions}>
              <button className={styles.deny} data-mcp-consent-deny type="button" onClick={() => void deny()} disabled={busy}>
                {t("mcpConsent.deny")}
              </button>
              {refusal ? null : (
                <button className={styles.allow} data-mcp-consent-allow type="button" onClick={() => void approve()} disabled={busy || (!agent && selected.length === 0) || connectionsFull || untrusted}>
                  {busy ? t("mcpConsent.processing") : t("mcpConsent.allow")}
                </button>
              )}
            </div>
          </>
        ) : !error ? (
          <p className={styles.status} role="status">{t("mcpConsent.loading")}</p>
        ) : null}
        {error && <p className={styles.error} role="alert">{error}</p>}
      </section>
    </main>
  );
}

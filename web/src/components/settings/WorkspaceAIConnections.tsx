import { useCallback, useEffect, useId, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { SettingsRowMenu } from "./SettingsRowMenu";
import { ListNotice } from "./SettingsRowNotice";
import { confirmAction } from "@/components/ConfirmActionDialog";
import type { MCPConnectionListItem, MCPConnectionListWorkspace } from "@/mcpConnectionListWire.generated";
import type { Session, Workspace } from "@/types";
import { connectedByWords, withConnectionLetIn } from "./connectionLetIn";
import { styles } from "./workspaceSettingsOverviewStyles";
import { useWorkspaceAIConnections } from "./useWorkspaceAIConnections";
import { WorkspaceUserKeyPolicy } from "./WorkspaceUserKeyPolicy";
import { PersonAppConnections } from "./PersonAppConnections";
import { ConnectionAppsDialog } from "@/components/mcp/ConnectionAppsDialog";
import { ConnectionServicesDialog } from "@/components/mcp/ConnectionServicesDialog";
import { useAppPlatformAvailable } from "@/lib/appPlatformAvailability";
import { linkOrigin, serverOrigin } from "@/lib/serverOrigin";
import { claudeConnectorBlockingPort } from "@/lib/claudeConnector";
import { AgentConnect } from "./AgentConnect";
import { NATIVE_MCP_PATH, agentConnectAddress, connectionKey } from "@/lib/agentConnection";
import { SettingsSectionTitle } from "@/components/settings/SettingsSectionTitle";
import { displayDate, displayDateTime } from "@/lib/displayDate";
import { useCopyNotice } from "@/lib/copyNotice";
import { developerMcpTokenHref, pushRoute } from "@/lib/router";
import { rememberMcpTokenKey } from "@/lib/mcpTokens";
import { NeedsWorkspace } from "./NeedsWorkspace";
import { WorkspaceManualKeys } from "./WorkspaceManualKeys";
import { useRowNotice } from "@/lib/useNoticeFor";
import { agentEntryNames, agentServerLatinName } from "@/lib/agentEntryNames";
import { fetchRuntimeConfig } from "@/lib/runtimeConfigService";
import { QuickAddressNote } from "../remoteAccess/QuickAddressNote";
import { useKeyRefusalWords } from "./KeyRefusalNotice";
import { listed } from "@/lib/sentenceGap";
import { readServerAdministrator } from "@/lib/serverAdministrator";
import { ownWords } from "@/lib/textDirection";

// How few places left before the connection limit is said.
const CAPACITY_NOTICE_LEFT = 4;

/** The key a connection URI carries after "#key=", for the native API. */
// The Leafen MCP endpoint, as the agent connect button gives (2026-10-16:
// this section gave the strict /mcp, whose agents had no Leafen memory).
export function currentMCPServerUrl() {
  if (typeof window === "undefined") return "";
  // At the address links are made at, unless agents can't take that one while
  // this page's can (agentConnectAddress), as the agents' text gives it.
  const linked = linkOrigin();
  return agentConnectAddress(linked === serverOrigin() ? "" : linked, serverOrigin()).origin + NATIVE_MCP_PATH;
}

function activeConnections<T extends { status: string }>(connections: T[]): T[] {
  return connections.filter((connection) => connection.status !== "revoked");
}

// Coming back within this long of a refresh reads nothing again.
const SECTION_REFRESH_GAP = 2000;
// While a one-time code may be used, the list is read this often, for as
// long as the code lives (the first run's agents step reads every 3 seconds).
const AWAIT_CONNECTION_EVERY_MS = 3000;
const CODE_LIFETIME_MS = 10 * 60_000;
// While the section shows, the list is read this often, so "last used" follows
// an agent at work beside it: the server keeps a use at most once a minute.
const LAST_USED_EVERY_MS = 60_000;

export function WorkspaceAIConnections({
  session,
  workspace,
  onNavigate,
}: {
  session: Session;
  /** Null for someone in no workspace: their agents work in the messenger, the drive and the apps. */
  workspace: Workspace | null;
  /** Goes to a page outside the settings window, closing it. */
  onNavigate?: (path: string) => void;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const refusalWords = useKeyRefusalWords();
  const sectionId = useId();
  const connections = useWorkspaceAIConnections({ session, workspace, createdKeptAs: "settings" });
  // Told once it is known they aren't one, so an administrator never sees it come and go.
  const [administratorSees, setAdministratorSees] = useState(false);
  useEffect(() => {
    let live = true;
    void readServerAdministrator(session).then((administers) => { if (live) setAdministratorSees(!administers); });
    return () => { live = false; };
  }, [session]);
  const copyNotice = useCopyNotice();
  const appPlatform = useAppPlatformAvailable();
  const [appsFor, setAppsFor] = useState<{ id: string; name: string } | null>(null);
  const [servicesFor, setServicesFor] = useState<{ id: string; name: string } | null>(null);
  const mcpServerUrl = currentMCPServerUrl();
  const mcpConnectorPort = claudeConnectorBlockingPort(mcpServerUrl);
  const createdKey = connectionKey(connections.createdConnectionUri);
  // The entry's name the connection text and `leafen connect` give
  // (lib/agentEntryNames.ts), so a snippet goes in beside them, not as another "leafen".
  const [entryName, setEntryName] = useState("leafen");
  useEffect(() => {
    let current = true;
    void fetchRuntimeConfig(true).then(({ config }) => {
      if (current) setEntryName(agentEntryNames(agentServerLatinName({ name: config.serverName ?? "", alias: config.serverAlias ?? "" }), config.serverCode ?? "")[0]);
    }, () => undefined);
    return () => { current = false; };
  }, []);
  const snippets = useMemo(() => [
    {
      key: "claude-code",
      label: t("mcpSnippetClaudeCode"),
      value: `claude mcp add --transport http ${entryName} ${mcpServerUrl}`,
    },
    {
      key: "cursor",
      label: t("mcpSnippetCursor"),
      value: JSON.stringify({ mcpServers: { [entryName]: { url: mcpServerUrl } } }, null, 2),
    },
    {
      key: "generic",
      label: t("mcpSnippetGeneric"),
      value: JSON.stringify({
        mcpServers: {
          [entryName]: { command: "npx", args: ["-y", "mcp-remote", mcpServerUrl] },
        },
      }, null, 2),
    },
  ], [entryName, mcpServerUrl, t]);

  // The buttons keep their words while a toast says what was copied (lib/copyNotice):
  // a line above the section pushed everything under it down.
  function copyMCPText(value: string, said: string) {
    return copyNotice(value, said);
  }

  // A connection's own page, outside the settings window; the key just made
  // goes with it, so that page shows it at once as one made there does.
  const openConnectionPage = (id: string) => {
    if (id === connections.createdConnectionId && createdKey) rememberMcpTokenKey(id, createdKey);
    (onNavigate ?? pushRoute)(developerMcpTokenHref(id));
  };

  // A disconnected agent leaves the list; the ones still connected stay.
  const connected = activeConnections(connections.connections);
  // The connections read again when the person comes back to the window,
  // once a minute while it shows, and every few seconds while a one-time code
  // made here may be used or an agent allowed here by its code is yet to
  // connect, until a new connection shows: an agent connects in its own (2026-10-16: a
  // connection made in a terminal showed only after "새로고침"; 2026-11-06:
  // Leafen's own screens have no "새로고침", as the first run's agents step
  // reads them the same way).
  const lastRefresh = useRef(0);
  const refreshSection = useCallback(() => {
    lastRefresh.current = Date.now();
    void connections.refresh();
  }, [connections.refresh]);
  useEffect(() => {
    const comeBack = () => {
      if (document.visibilityState === "visible" && Date.now() - lastRefresh.current > SECTION_REFRESH_GAP) refreshSection();
    };
    window.addEventListener("focus", comeBack);
    document.addEventListener("visibilitychange", comeBack);
    const lastUsed = window.setInterval(() => { if (document.visibilityState === "visible") refreshSection(); }, LAST_USED_EVERY_MS);
    return () => {
      window.removeEventListener("focus", comeBack);
      document.removeEventListener("visibilitychange", comeBack);
      window.clearInterval(lastUsed);
    };
  }, [refreshSection]);
  const [awaitingUntil, setAwaitingUntil] = useState(0);
  const connectedCount = activeConnections(connections.connections).length;
  const countWhenCodeMade = useRef(0);
  // The connections there were when a text was made here: one beyond them
  // is the agent that took it, which "Copy text" says connected.
  const [idsWhenCodeMade, setIdsWhenCodeMade] = useState<ReadonlySet<string> | null>(null);
  const activeIds = useMemo(() => activeConnections(connections.connections).map((connection) => connection.id), [connections.connections]);
  const awaitConnection = useCallback(() => {
    countWhenCodeMade.current = connectedCount;
    setIdsWhenCodeMade((known) => known ?? new Set(activeIds));
    setAwaitingUntil(Date.now() + CODE_LIFETIME_MS);
  }, [connectedCount, activeIds]);
  useEffect(() => {
    if (!awaitingUntil) return undefined;
    if (connectedCount > countWhenCodeMade.current) { setAwaitingUntil(0); return undefined; }
    const every = window.setInterval(() => {
      if (Date.now() > awaitingUntil) { setAwaitingUntil(0); return; }
      if (document.visibilityState === "visible") refreshSection();
    }, AWAIT_CONNECTION_EVERY_MS);
    return () => window.clearInterval(every);
  }, [awaitingUntil, connectedCount, refreshSection]);
  // Each workspace by its name, as the server reads them for the
  // connection (2026-10-16: workspaces besides this one showed their ids).
  const placeNames = (connection: MCPConnectionListItem, held: (place: MCPConnectionListWorkspace) => boolean = () => true) =>
    listed((connection.workspaces ?? []).filter(held)
      .map((place) => place.name || (place.id === workspace?.id ? workspace.name : place.id)));
  const workspaceNames = (connection: MCPConnectionListItem) => placeNames(connection);
  const blockedNames = (connection: MCPConnectionListItem) => placeNames(connection, (place) => Boolean(place.blocked));
  // A row's action that failed (disconnect, taking back the migration rights)
  // sits under that row until it reads otherwise or the next one starts.
  const [rowNotice, setRowNotice] = useRowNotice<string>((id) => {
    const connection = connected.find((item) => item.id === id);
    return connection && [connection.accessScope, connection.pages, connection.expiresAt,
      connection.reconnect, blockedNames(connection)];
  });
  const rowAction = async (id: string, run: () => Promise<string>) => {
    setRowNotice(id, null);
    const failed = await run();
    if (failed) setRowNotice(id, failed);
  };
  // The limit stays out of sight until a few places are left.
  const capacity = connections.capacity;
  const capacityFull = Boolean(capacity && capacity.limit > 0 && capacity.active >= capacity.limit);
  const capacityNear = Boolean(capacity && capacity.limit > 0 && !capacityFull
    && capacity.limit - capacity.active <= CAPACITY_NOTICE_LEFT);
  // A group as the settings window's own screens keep them: its title over a
  // faint line, rows 24px apart, no box (baseline "리펜 고유 화면"). A count
  // only says something when the list is cut short, which this one never is.
  const connectedList = (
    <section className={styles.rowGroup} data-agent-connected>
      <div className={styles.sectionTitle}>{t("agents.connectedTitle")}</div>
      {capacity && (capacityFull || capacityNear) ? (
        <ListNotice tone={capacityFull ? "error" : "notice"} data-agent-capacity={capacityFull ? "full" : "near"}>
          {capacityFull
            ? t("agents.capacityFull", { count: capacity.limit, limit: capacity.limit })
            : t("agents.capacityNear", { count: capacity.limit, active: capacity.active, limit: capacity.limit, left: capacity.limit - capacity.active })}
        </ListNotice>
      ) : null}
      {connected.some((connection) => connection.reconnect) ? (
        <ListNotice data-agent-reconnect-notice>{t("agents.reconnectNotice")}</ListNotice>
      ) : null}
      {/* A failed read is said here with a way to read again, never as no agents. */}
      {connections.readFailed ? (
        <ListNotice role="alert" onRetry={connections.readAgain} data-agent-connections-read-failed>{connections.readFailed}</ListNotice>
      ) : null}
      {connected.length ? (
        <div className={styles.plainList}>
          {connected.map((connection) => (
            <div className={styles.securityRow} key={connection.id}>
              <div className={styles.securityInstruction}>
                <strong {...ownWords()}>{connection.clientName || connection.clientId}</strong>
                <span>
                  {/* Its kind before where it works: an agent connection does what its person may in all
                      their workspaces, an MCP token is kept to its one workspace and what its page
                      chooses (internal/app/connection_kind_ways.go). */}
                  {connection.kind ? <><span data-connection-kind={connection.kind}>{t(`agents.connectionKind.${connection.kind}`)}</span>{workspaceNames(connection) ? " · " : null}</> : null}
                  <span {...ownWords()}>{workspaceNames(connection)}</span>
                </span>
                <span data-connection-key-scope>
                  {/* A person's connection does what they may; an outside app's grant says
                      what it was granted (internal/app/connection_person_rights.go). */}
                  {connection.accessScope ? t("keyScopeShown", { scope: t(`keyScope.${connection.accessScope}`) }) : null}
                  {/* Held to chosen pages, it says so, and leads to its token page, where
                      they are chosen (2026-11-13: both read "권한 전부"). */}
                  {connection.pages !== undefined ? <>
                    {connection.accessScope ? " · " : null}
                    <a href={developerMcpTokenHref(connection.id)} className={styles.auditLink} data-connection-pages={connection.pages}
                      onClick={(event) => { event.preventDefault(); (onNavigate ?? pushRoute)(developerMcpTokenHref(connection.id)); }}>
                      {connection.pages ? t("agents.pagesShown", { count: connection.pages }) : t("agents.noPagesShown")}
                    </a>
                  </> : null}
                  {/* An OAuth connection renews itself while its agent uses it; a key ends on its day,
                      or says it has no expiry, cut off here like any other. */}
                  {connection.accessScope || connection.pages !== undefined ? " · " : ""}
                  <span data-connection-key-end={connection.clientId !== connection.id ? "renews" : connection.expiresAt ? "date" : "never"}>
                    {connection.clientId !== connection.id
                      ? t("keyRenewsShown")
                      : connection.expiresAt ? t("keyExpiresShown", { date: displayDate(connection.expiresAt) }) : t("keyNoExpiry")}
                  </span>
                </span>
                {/* A token or an app's grant whose workspace they are no longer in, or that was deleted. */}
                {connection.kind !== "agent" && !connection.workspaceIds.length ? <span className={styles.errorText} data-connection-lost>{t("agents.workspaceLost")}</span> : null}
                {/* The list is every connection of theirs, in whichever workspace it opens: one that
                    doesn't reach this one says so (a page plugin's workspace showed no agents at all). */}
                {workspace && connection.workspaceIds.length && !connection.workspaceIds.includes(workspace.id)
                  ? <span data-connection-not-here>{t("agents.notHere")}</span> : null}
                {connection.reconnect ? (
                  <span className={styles.errorText} data-connection-reconnect>{t("agents.reconnectNeeded")}</span>
                ) : null}
                {/* Through an earlier address that still forwards, it goes on and may move. */}
                {connection.moves ? <span data-connection-moves>{t("agents.movesAddress")}</span> : null}
                {blockedNames(connection) ? (
                  // An administrator turned this kind of connection off where
                  // it works: the agent is told why, and so is its person.
                  <span className={styles.errorText} data-connection-blocked>
                    {t("agents.blockedByAdmin", { workspaces: blockedNames(connection) })}
                  </span>
                ) : null}
                {/* Where its organizations' key policy refuses its key now, and what is left to do
                    (internal/app/mcp_connection_list_key_policy.go). */}
                {(["keysOff", "keyDays"] as const).map((refusal) => {
                  const names = placeNames(connection, (place) => place.keyRefusal === refusal);
                  return names ? (
                    <span key={refusal} className={styles.errorText} data-connection-key-refused={refusal}>
                      {refusalWords(refusal, connection.kind === "token" ? "page" : "connect", names, true)}
                    </span>
                  ) : null;
                })}
                {/* Its key ran out: it does nothing, and stays until it is disconnected or connected again. */}
                {connection.status === "expired" ? <span className={styles.errorText} data-connection-expired>{t("tokenStatusExpired")}</span> : null}
                {/* The agent that connected it, where one did. */}
                {connection.connectedBy ? <span data-connection-by>{connectedByWords(connection.connectedBy, t)}</span> : null}
                {/* When it was made tells two of one name apart. */}
                <span>
                  <span data-connection-made>{t("agents.made", { date: displayDate(connection.createdAt) })}</span>
                  {" · "}
                  <span data-connection-last-used>
                    {connection.lastUsedAt
                      ? t("agents.lastUsed", { date: displayDateTime(connection.lastUsedAt) })
                      : t("agents.neverUsed")}
                  </span>
                </span>
                {rowNotice(connection.id) ? (
                  <div className={styles.errorText} role="alert" data-connection-error>{rowNotice(connection.id)}</div>
                ) : null}
              </div>
              {/* A row's actions sit behind one "…" button, as the members table keeps them. */}
              <SettingsRowMenu label={t("organizationMemberMenu", { name: connection.clientName || connection.clientId })}
                data={{ "data-connection-menu": connection.id }} rows={[
                  // A key's own page — its name, its key again, an MCP token's tools and pages — which
                  // the refusals of what only its person chooses send them to; an app has none.
                  ...(connection.kind !== "app" ? [{ key: "page", label: t("agents.openPage"), data: { "data-connection-page-open": "" },
                    run: () => openConnectionPage(connection.id) }] : []),
                  ...(appPlatform ? [{ key: "apps", label: t("connectionApps.open"), data: { "data-connection-apps-open": "" },
                    run: () => setAppsFor({ id: connection.id, name: connection.clientName || connection.clientId }) }] : []),
                  { key: "services", label: t("connectionServices.open"), data: { "data-connection-services-open": "" },
                    run: () => setServicesFor({ id: connection.id, name: connection.clientName || connection.clientId }) },
                  { key: "disconnect", label: t("disconnect"), danger: true, separatorBefore: true, disabled: connections.busyActions.has(`revoke:${connection.id}`),
                    run: () => void confirmAction({ message: t("agentDisconnectConfirm", { name: connection.clientName || connection.clientId }),
                      detail: withConnectionLetIn(t("agentDisconnectConfirmDetail"), connection.clientName || connection.clientId, connection.letIn, t),
                      confirmLabel: t("disconnect"), danger: true })
                      .then((confirmed) => { if (confirmed) void rowAction(connection.id, () => connections.revokeConnection(connection.id)); }) },
                ]} />
            </div>
          ))}
        </div>
      ) : connections.readFailed ? null : (
        <div className={styles.plainEmpty}>
          {connections.loading ? t("loadingConnections") : t("agents.emptyHint")}
        </div>
      )}
      <div className={styles.organizationMeta}>{t("agents.move")}</div>
      {/* What the server's administrator reads of these (AdministratorAccountDevices.tsx), said to whoever isn't one. */}
      {administratorSees ? <div className={styles.organizationMeta} data-agent-administrator-sees>{t("agents.administratorSees")}</div> : null}
    </section>
  );
  const currentError = connections.error;
  const currentNotice = connections.notice;
  return (
    <section
      id="mcp"
      className={styles.section}
      aria-labelledby={sectionId}
      aria-busy={connections.loading || connections.busyActions.size > 0}
    >
      {/* The page's line under its title says what it is for (settingsWindowLabels); the list keeps itself current. */}
      <SettingsSectionTitle id={sectionId} className={styles.sectionTitle}>{t("navAiConnections")}</SettingsSectionTitle>

      {currentError ? <ListNotice role="alert">{currentError}</ListNotice> : null}
      {currentNotice ? <ListNotice tone="notice">{currentNotice}</ListNotice> : null}
      {appsFor ? <ConnectionAppsDialog session={session} connectionId={appsFor.id} name={appsFor.name} onClose={() => setAppsFor(null)} /> : null}
      {servicesFor ? (
        <ConnectionServicesDialog session={session} connectionId={servicesFor.id} name={servicesFor.name} onClose={() => setServicesFor(null)} />
      ) : null}

      <AgentConnect session={session} workspaceId={workspace?.id ?? null} onCodeMade={awaitConnection} guest={workspace?.guest === true}
        connectedNow={idsWhenCodeMade ? connected.filter((connection) => !idsWhenCodeMade.has(connection.id))
          .map((connection) => connection.clientName || connection.clientId) : []} />
      {connectedList}
      {/* The installed apps working as them, beside the agents that do. */}
      <PersonAppConnections session={session} apps={connections.apps} busy={connections.busyActions} revoke={connections.revokeConnection} />
      {workspace ? <WorkspaceUserKeyPolicy session={session} organizationId={workspace.organizationId} /> : null}

      <details className={styles.securityDetails} data-agent-advanced>
        <summary>{t("agents.advanced")}</summary>
        <div className={styles.plainGroup}>
          <div className={styles.securityRow}>
            <div className={styles.securityInstruction}>
              <strong>{t("mcpServerUrlTitle")}</strong>
              <span>{t("mcpServerUrlDesc")}</span>
              {/* Claude, named above, doesn't connect a connector at a port (lib/claudeConnector). */}
              {mcpConnectorPort ? <span data-mcp-connector-port={mcpConnectorPort}>{t("agents.connectorPort", { port: mcpConnectorPort })}</span> : null}
              {/* The address below and the snippets made with it change with a quick tunnel's. */}
              <QuickAddressNote address={mcpServerUrl} />
            </div>
            <button
              type="button"
              className={styles.secondaryButton}
              onClick={() => void copyMCPText(mcpServerUrl, t("mcpUrlCopied"))}
              disabled={!mcpServerUrl}
            >
              {t("copyUrl")}
            </button>
          </div>
          <code className={styles.securityCode}>{mcpServerUrl || t("mcpUrlUnavailable")}</code>
          {workspace ? <div className={styles.securityInstruction}>
            {/* The workspace a hand-set client names; which connections the list above shows is not this box's to say. */}
            <span><span {...ownWords()}>{workspace.name}</span> · <code>workspace_id: {workspace.id}</code></span>
          </div> : null}
        </div>

        {mcpServerUrl ? (
          <div className={styles.plainGroup} data-testid="mcp-client-snippets">
            <div className={styles.securityInstruction}>
              <strong>{t("mcpSnippetsTitle")}</strong>
              <span>{t("mcpSnippetsDesc")}</span>
            </div>
            {snippets.map((snippet) => (
              <div className={styles.securityRow} key={snippet.key}>
                <div className={styles.securityInstruction}>
                  <strong>{snippet.label}</strong>
                  <code className={styles.securityCode}>{snippet.value}</code>
                </div>
                <button
                  type="button"
                  className={styles.secondaryButton}
                  onClick={() => void copyMCPText(snippet.value, t("mcpSnippetCopied"))}
                >
                  {t("copySnippet")}
                </button>
              </div>
            ))}
          </div>
        ) : null}

        {/* A key made by hand is an MCP token, kept to one workspace: it takes one. */}
        {workspace ? <WorkspaceManualKeys session={session} connections={connections} workspaceId={workspace.id} capacityFull={capacityFull} copy={copyMCPText}
          onOpenPage={openConnectionPage}
          onChooseApps={appPlatform ? (id) => setAppsFor({ id, name: t("connectionApps.newKeyName") }) : undefined} />
          : <NeedsWorkspace session={session} what="mcpToken" onNavigate={onNavigate} />}
      </details>
    </section>
  );
}

import { Fragment, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { request } from "@/apiTransport";
import { appRegistrationOperations, type AppRegistration, type AppRegistrationListResponse } from "@/appRegistrationWire.generated";
import { WorkspaceIconGlyph } from "@/components/page/PageIcon";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import { AgentConnectDialog } from "@/components/settings/AgentConnectDialog";
import { NeedsWorkspace } from "@/components/settings/NeedsWorkspace";
import { PersonalAccessTokenDialog } from "@/components/settings/PersonalAccessTokenDialog";
import { KeyRefusalTableRow } from "@/components/settings/KeyRefusalNotice";
import { ArrowDown, CheckIcon, FilterIcon, GlobeIcon, Plus, Search } from "@/icons/leafen";
import { useOverlayLayer } from "@/lib/overlayLayer";
import { placeAround, popoverPlacementStyle, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import { PopoverLayer } from "@/lib/popoverLayer";
import { activeDateLocale } from "@/lib/i18n";
import { listInternalConnections, type InternalConnection } from "@/lib/internalConnections";
import { listAllMCPConnections } from "@/lib/mcpConnectionListTransport";
import { onMcpConnectionsChanged } from "@/lib/mcpTokens";
import { listPersonalAccessTokens, type PersonalAccessToken } from "@/lib/personalAccessTokens";
import { developerConnectionHref, developerMcpTokenHref, pushRoute } from "@/lib/router";
import { useMadeWithoutAnswer } from "@/lib/uncertainWrites";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import type { MCPConnectionListItem } from "@/mcpConnectionListWire.generated";
import type { Session, Workspace } from "@/types";
import { ConnectionMark } from "./ConnectionIcon";
import { DeveloperConnectionDialog } from "./DeveloperConnectionDialog";
import { DeveloperMcpTokenDialog } from "./DeveloperMcpTokenDialog";
import { PersonalAccessTokenRowMenu } from "./DeveloperTokenRowMenu";
import styles from "./DeveloperTools.module.css";
import shared from "./DeveloperTokenTables.module.css";
import { listed } from "@/lib/sentenceGap";
import { fieldEnter, fieldEscape } from "@/lib/fieldKeyBoundary";
import { nameInitial } from "@/lib/nameInitial";
import { ownWords } from "@/lib/textDirection";

const date = (value: number) => new Intl.DateTimeFormat(activeDateLocale(), { dateStyle: "long" }).format(new Date(value));

/** A workspace's icon in a small grey square. */
export function WorkspaceMark({ workspace }: { workspace: Pick<Workspace, "name" | "icon"> }) {
  return <span className={styles.workspaceMark} aria-hidden="true">
    <WorkspaceIconGlyph icon={workspace.icon} size={12} emojiBox={16} fallback={nameInitial(workspace.name)} /></span>;
}

/** The bar over a list: its filter, search, then the tab's blue "+" button. */
function ListBar({ query, onQuery, action, filter }: { query: string; onQuery(value: string): void; action: ReactNode; filter?: ReactNode }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const [searching, setSearching] = useState(query !== "");
  // The search takes the keys as it opens.
  const inputRef = useRef<HTMLInputElement>(null);
  useEffect(() => { if (searching) inputRef.current?.focus(); }, [searching]);
  return (
    <div className={styles.bar}>
      {filter}
      {searching ? (
        <input ref={inputRef} className={styles.search} value={query} placeholder={t("developerTools.search")}
          aria-label={t("developerTools.search")} onChange={(event) => onQuery(event.target.value)}
          onBlur={() => { if (!query) setSearching(false); }}
          onKeyDown={(event) => { if (fieldEscape(event)) { onQuery(""); setSearching(false); } }} />
      ) : (
        <button type="button" className={styles.icon} aria-label={t("developerTools.search")} onClick={() => setSearching(true)}>
          <Search size="regular" aria-hidden="true" />
        </button>
      )}
      {action}
    </div>
  );
}

function Me({ session }: { session: Session }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  return (
    <span className={styles.person}>
      <PersonAvatar userId={session.user.id} size={20} />
      <span {...ownWords()}>{session.user.name}</span>
      <span className={styles.muted}>{t("developerTools.me")}</span>
    </span>
  );
}

function Table({ columns, empty, children, rows, sortedBy, shares }: {
  columns: string[]; empty: string; children: ReactNode; rows: number;
  /** The column the rows are sorted by, newest first, marked "↓". */
  sortedBy?: string;
  /** Each column's share of the content in percent, kept whatever the rows hold, and the width the table keeps at least
   *  (DeveloperTokenTables.module.css). */
  shares?: { columns: readonly number[]; minWidth: number };
}) {
  // Empty, the table keeps its head over a line under it, outside what scrolls sideways: a table scrolled to its rows'
  // buttons as the last of them went, on a phone, would take the line out of the window.
  return (<>
    <div className={styles.tableScroll}>
      <table className={shares ? `${styles.table} ${shared.table}` : styles.table} style={shares ? { minWidth: shares.minWidth } : undefined}>
        {shares ? <colgroup>{shares.columns.map((share, index) => <col key={index} style={{ width: `${share}%` }} />)}</colgroup> : null}
        <thead><tr>{columns.map((column) => <th key={column} scope="col" aria-sort={column === sortedBy ? "descending" : undefined}>
          {column}{column === sortedBy ? <ArrowDown size="tiny" aria-hidden="true" className={styles.sortMark} /> : null}</th>)}</tr></thead>
        <tbody>{children}</tbody>
      </table>
    </div>
    {rows ? null : <div className={styles.none} data-developer-list-empty>{empty}</div>}
  </>);
}

// The tokens' and the MCP tokens' columns: 이름 · 워크스페이스 · 기능 · 상태 · 생성 날짜 · 최근 사용 일자
// · its button, at least 878 wide, and MCP 클라이언트 이름 · 생성 위치 · 인증 유형
// · 만든 사용자 · 생성 시점, at least 924.
const TOKEN_SHARES = { columns: [24, 19, 16, 11, 12, 12, 6], minWidth: 878 } as const;
const MCP_TOKEN_SHARES = { columns: [30, 22, 14, 20, 14], minWidth: 924 } as const;

/** A row of the connections' list: an API token connection or an app (OAuth). */
type ConnectionRow = { createdAt: number; internal?: InternalConnection; app?: AppRegistration };

type ConnectionFilter = { authType: "all" | "oauth" | "token"; workspace: "all" | "every"; owner: "all" | "me" };
const NO_FILTER: ConnectionFilter = { authType: "all", workspace: "all", owner: "all" };

/**
 * The connections' filter (a 180px menu under the button): "인증 유형" 전체 ·
 * OAuth · API 토큰, "설치 가능 워크스페이스:" 전체 · 모든 워크스페이스,
 * "소유자" 모든 사용자 · 나.
 */
function ConnectionFilterMenu({ filter, onFilter }: { filter: ConnectionFilter; onFilter(filter: ConnectionFilter): void }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const groups: FilterGroup[] = [
    { key: "authType", label: t("developerTools.columns.authType"), choices: [
      { value: "all", label: t("developerTools.filter.all") }, { value: "oauth", label: t("developerTools.oauth") },
      { value: "token", label: t("developerTools.filter.apiToken") }] },
    { key: "workspace", label: t("developerTools.columns.workspaces"), choices: [
      { value: "all", label: t("developerTools.filter.all") },
      { value: "every", label: t("developerTools.allWorkspaces"), icon: <GlobeIcon size="small" aria-hidden="true" /> }] },
    { key: "owner", label: t("developerTools.columns.owner"), choices: [
      { value: "all", label: t("developerTools.filter.everyone") }, { value: "me", label: t("developerTools.filter.me") }] },
  ];
  const active = filter.authType !== "all" || filter.workspace !== "all" || filter.owner !== "all";
  return <ListFilterMenu groups={groups} values={filter} active={active}
    onChoose={(key, value) => onFilter({ ...filter, [key]: value })} />;
}

type FilterGroup = { key: string; label: string; choices: Array<{ value: string; label: string; icon?: ReactNode }> };

/** A list's filter button and its menu: groups of choices, one chosen in each. */
function ListFilterMenu({ groups, values, active, onChoose }: {
  groups: readonly FilterGroup[]; values: Readonly<Record<string, string>>; active: boolean; onChoose(key: string, value: string): void;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const [open, setOpen] = useState(false);
  const button = useRef<HTMLButtonElement>(null), menu = useRef<HTMLDivElement>(null);
  const place = usePopoverPlacement(menu, open && button.current
    ? (size, viewport) => placeAround(popoverRectOf(button.current)!, size, viewport, { gap: 4 }) : null, [open], undefined, false);
  const { zIndex } = useOverlayLayer(open, { kind: "menu", ref: menu, inside: () => [button.current], onEscape: () => setOpen(false),
    onOutsidePress: () => setOpen(false), returnFocusRef: button, initialFocus: "first" });
  return <>
    <button ref={button} type="button" className={styles.icon} aria-label={t("developerTools.filter.label")} title={t("developerTools.filter.label")}
      aria-haspopup="menu" aria-expanded={open} data-active={active ? "true" : undefined} data-developer-filter onClick={() => setOpen((value) => !value)}>
      <FilterIcon size="regular" aria-hidden="true" />
    </button>
    {open ? <PopoverLayer>
      <div ref={menu} role="menu" className={styles.filterMenu} style={{ ...popoverPlacementStyle(place), zIndex }} data-developer-filter-menu>
        {groups.map((group) => (
          <div key={group.key} role="group" aria-label={group.label}>
            <div className={styles.filterGroup}>{group.label}</div>
            {group.choices.map((choice) => (
              <button key={choice.value} type="button" role="menuitemradio" aria-checked={values[group.key] === choice.value}
                className={styles.filterChoice} onClick={() => onChoose(group.key, choice.value)}>
                {choice.icon}<span>{choice.label}</span>
                {values[group.key] === choice.value ? <CheckIcon size="small" aria-hidden="true" /> : null}
              </button>
            ))}
          </div>
        ))}
      </div>
    </PopoverLayer> : null}
  </>;
}

const matches = (query: string, ...texts: string[]) => !query.trim() || texts.join(" ").toLowerCase().includes(query.trim().toLowerCase());

/** "연결": the apps the person registered, which people connect to their workspaces. */
export function DeveloperConnectionsTab({ session, workspace, creating, onCreatingChange }: {
  session: Session; workspace: Workspace | null; creating: boolean; onCreatingChange(creating: boolean): void;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const [apps, setApps] = useState<AppRegistration[] | null>(null);
  const [internal, setInternal] = useState<InternalConnection[]>([]);
  const [query, setQuery] = useState("");
  const [error, setError] = useState("");
  async function load() {
    try {
      const listed = await request<AppRegistrationListResponse>(appRegistrationOperations.list.path,
        { method: appRegistrationOperations.list.method }, session);
      setApps(listed.apps);
      // An internal connection is a workspace's: someone in none has only the apps.
      if (workspace) setInternal(await listInternalConnections(session, workspace.id));
    } catch (failure) {
      setError(settingsErrorMessage(failure, t("appLoadFailed")));
    }
  }
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(() => { void load(); }, [session, workspace?.id]);
  // A connection made without the server's answer and found in the list read
  // again goes on to its own page as the answer would have (lib/uncertainWrites.ts).
  const makeInternal = useMadeWithoutAnswer({
    items: internal,
    idOf: (connection) => connection.id,
    readAgain: () => void load(),
    landed: (made) => { onCreatingChange(false); pushRoute(developerConnectionHref(made.id)); },
  });
  const [filter, setFilter] = useState<ConnectionFilter>(NO_FILTER);
  // An internal connection is this workspace's, with its token ("API 토큰");
  // an app is one a person authorizes (OAuth), open to every workspace and
  // listed for the person who made it.
  const shown = (apps ?? []).filter((app) => matches(query, app.name) && filter.authType !== "token");
  const shownInternal = internal.filter((connection) => matches(query, connection.name) && filter.authType !== "oauth"
    && filter.workspace !== "every" && (filter.owner !== "me" || connection.creator.id === session.user.id));
  const capabilitySummary = (connection: InternalConnection) => listed([
    connection.capabilities.readContent && t("developerTools.internal.capability.readContent"),
    connection.capabilities.updateContent && t("developerTools.internal.capability.updateContent"),
    connection.capabilities.insertContent && t("developerTools.internal.capability.insertContent"),
    connection.capabilities.readComments && t("developerTools.internal.capability.readComments"),
    connection.capabilities.insertComments && t("developerTools.internal.capability.insertComments"),
    connection.capabilities.userInfo !== "none" && t("developerTools.internal.capability.userInfo"),
  ].filter(Boolean));
  return (
    <section role="tabpanel" data-developer-connections>
      <ListBar query={query} onQuery={setQuery} filter={<ConnectionFilterMenu filter={filter} onFilter={setFilter} />} action={
        <button type="button" className={styles.primary} data-developer-new-connection onClick={() => onCreatingChange(true)}>
          <Plus size="small" aria-hidden="true" />{t("developerTools.newConnection")}
        </button>} />
      {apps ? (
        <Table rows={shown.length + shownInternal.length} empty={t("developerTools.connectionsEmpty")} columns={[t("developerTools.columns.connection"),
          t("developerTools.columns.authType"), t("developerTools.columns.owner"), t("developerTools.columns.created")]}
          sortedBy={t("developerTools.columns.created")}>
          {/* Newest first; the place it is made in under its kind. */}
          {[...shownInternal.map((connection): ConnectionRow => ({ createdAt: connection.createdAt, internal: connection })),
            ...shown.map((app): ConnectionRow => ({ createdAt: app.createdAt, app }))].sort((a, b) => b.createdAt - a.createdAt).map((row) => {
            const internal = row.internal, app = row.app;
            return internal ? (
            <Fragment key={internal.id}>
              <tr data-internal-connection-row={internal.id} className={styles.openRow} tabIndex={0}
                onClick={() => pushRoute(developerConnectionHref(internal.id))}
                onKeyDown={(event) => { if (fieldEnter(event)) pushRoute(developerConnectionHref(internal.id)); }}>
                <td>
                  <span className={styles.connection} data-mark="row">
                    <ConnectionMark name={internal.name} icon={internal.icon} size="row" />
                    <span>
                      <strong {...ownWords()}>{internal.name}</strong>
                      <small>{capabilitySummary(internal)}</small>
                    </span>
                  </span>
                </td>
                <td><span className={styles.authType}>{t("developerTools.authMethods.token")}
                  <small {...ownWords()}>{t("developerTools.internalTo", { workspace: workspace?.name })}</small></span></td>
                <td>{internal.creator.id === session.user.id ? <Me session={session} />
                  : <span className={styles.person}><PersonAvatar userId={internal.creator.id} size={20} /><span {...ownWords()}>{internal.creator.name}</span></span>}</td>
                <td>{date(internal.createdAt)}</td>
              </tr>
              {/* Where the organization's key policy refuses its token, why, and that its page makes it again. */}
              <KeyRefusalTableRow refusal={internal.keyRefusal} next="page" workspaces={workspace?.name ?? ""} columns={4} />
            </Fragment>
          ) : app ? (
            // A row opens its connection's page.
            <tr key={app.id} data-app-registration={app.id} className={styles.openRow} tabIndex={0}
              onClick={() => pushRoute(developerConnectionHref(app.id))}
              onKeyDown={(event) => { if (fieldEnter(event)) pushRoute(developerConnectionHref(app.id)); }}>
              <td>
                <span className={styles.connection} data-mark="row">
                  <ConnectionMark name={app.name} size="row" />
                  <span>
                    <strong {...ownWords()}>{app.name}</strong>
                    <small>{app.actsAs === "integration" ? t("appActsAsIntegration") : t("appActsAsPerson")} · {listed(app.redirectUris)}</small>
                  </span>
                </span>
              </td>
              <td><span className={styles.authType}>{t("developerTools.oauth")}<small>{t("developerTools.allWorkspaces")}</small></span></td>
              <td><Me session={session} /></td>
              <td>{date(app.createdAt)}</td>
            </tr>
          ) : null;
          })}
        </Table>
      ) : null}
      {error ? <p className={styles.error} role="alert">{error}</p> : null}
      {creating ? <DeveloperConnectionDialog session={session} makeInternal={makeInternal} onClose={() => onCreatingChange(false)}
        onCreated={() => { onCreatingChange(false); void load(); }} /> : null}
    </section>
  );
}

const STATUS_KEYS: Record<PersonalAccessToken["status"], string> = {
  active: "personalAccessTokenStatusActive",
  expired: "personalAccessTokenStatusExpired",
  revoked: "personalAccessTokenStatusRevoked",
};

/** "개인 액세스 토큰": the person's tokens for this workspace, each revocable. */
export function DeveloperTokensTab({ session, workspace }: { session: Session; workspace: Workspace }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const [tokens, setTokens] = useState<PersonalAccessToken[] | null>(null);
  const [query, setQuery] = useState("");
  const [error, setError] = useState("");
  const [creating, setCreating] = useState(false);
  useEffect(() => {
    const controller = new AbortController();
    listPersonalAccessTokens(session, workspace.id, controller.signal)
      .then((result) => setTokens(result.items))
      .catch((failure) => { if (!controller.signal.aborted) setError(settingsErrorMessage(failure, t("personalAccessTokenLoadFailed"))); });
    return () => controller.abort();
  }, [session, workspace.id, t]);
  // A token renamed or revoked from its row's menu takes its new state in place.
  const changed = (next: PersonalAccessToken) => setTokens((current) => current?.map((item) => (item.id === next.id ? next : item)) ?? current);
  // The list starts on the active ones, its "상태" 전체 · 활성 · 만료됨 · 철회됨.
  const [status, setStatus] = useState("active");
  const shown = (tokens ?? []).filter((token) => matches(query, token.name) && (status === "all" || token.status === status));
  return (
    <section role="tabpanel" data-developer-tokens>
      <ListBar query={query} onQuery={setQuery} filter={<ListFilterMenu active={status !== "all"} values={{ status }}
        onChoose={(_key, value) => setStatus(value)} groups={[{ key: "status", label: t("developerTools.columns.status"), choices: [
          { value: "all", label: t("developerTools.filter.all") },
          ...(Object.keys(STATUS_KEYS) as Array<PersonalAccessToken["status"]>).map((value) => ({ value, label: t(STATUS_KEYS[value]) })),
        ] }]} />} action={
        <button type="button" className={styles.primary} data-developer-new-token onClick={() => setCreating(true)}>
          <Plus size="small" aria-hidden="true" />{t("personalAccessTokenNew")}
        </button>} />
      {tokens ? (
        <Table rows={shown.length} empty={t("developerTools.tokensEmpty")} shares={TOKEN_SHARES} columns={[t("developerTools.columns.name"),
          t("developerTools.columns.workspace"), t("developerTools.columns.capabilities"), t("developerTools.columns.status"),
          t("developerTools.columns.createdDate"), t("developerTools.columns.lastUsed"), ""]} sortedBy={t("developerTools.columns.createdDate")}>
          {shown.map((token) => (<Fragment key={token.id}>
            <tr data-personal-access-token={token.id} data-status={token.status}>
              <td><strong {...ownWords()}>{token.name}</strong></td>
              {/* Its workspace by its mark and name, the capability it was made with as a chip, and "—" for a token never used. */}
              <td><span className={shared.place}><WorkspaceMark workspace={workspace} /><span className={shared.cut} {...ownWords()}>{workspace.name}</span></span></td>
              <td><span className={shared.capability}>{t("personalAccessTokenCapabilityApi")}</span></td>
              <td>{t(STATUS_KEYS[token.status])}</td>
              <td className={shared.when}>{date(token.createdAt)}</td>
              <td className={shared.when}>{token.lastUsedAt ? date(token.lastUsedAt) : <span className={shared.unused}>—</span>}</td>
              <td className={`${styles.rowAction} ${shared.action}`}>
                {token.status === "active" ? <PersonalAccessTokenRowMenu session={session} workspaceId={workspace.id} token={token}
                  onChanged={changed} onFailed={setError} /> : null}
              </td>
            </tr>
            <KeyRefusalTableRow refusal={token.keyRefusal} next="new" workspaces={workspace.name} columns={7} />
          </Fragment>))}
        </Table>
      ) : null}
      {error ? <p className={styles.error} role="alert">{error}</p> : null}
      {creating ? <PersonalAccessTokenDialog session={session} workspaceId={workspace.id}
        onCreated={(token) => setTokens((current) => [token, ...(current ?? [])])} onClose={() => setCreating(false)} /> : null}
    </section>
  );
}

/** "MCP 토큰": the person's agent connections, each opening its own page; "+ 새 MCP 토큰" makes one there. */
export function DeveloperMcpTokensTab({ session, workspace }: { session: Session; workspace: Workspace | null }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const [connections, setConnections] = useState<MCPConnectionListItem[] | null>(null);
  const [query, setQuery] = useState("");
  const [error, setError] = useState("");
  const [creating, setCreating] = useState(false);
  const [generation, setGeneration] = useState(0);
  const identity = `${session.user.id}:${session.token}`;
  useEffect(() => {
    const controller = new AbortController();
    const current = () => ({ sessionIdentity: identity, userId: session.user.id, requestGeneration: 1 });
    listAllMCPConnections({ session, sessionIdentity: identity, requestGeneration: 1, signal: controller.signal, current })
      .then((snapshot) => setConnections(snapshot.connections.filter((connection) => connection.status !== "revoked")))
      .catch((failure) => { if (!controller.signal.aborted) setError(settingsErrorMessage(failure, t("developerTools.mcpLoadFailed"))); });
    return () => controller.abort();
  }, [generation, identity, session, t]);
  // A token disconnected elsewhere (settings › 에이전트) leaves this list at once.
  useEffect(() => onMcpConnectionsChanged(() => setGeneration((value) => value + 1)), []);
  // Where it was made, and who made it; these
  // are the person's own, none of them for every workspace.
  const [filter, setFilter] = useState({ workspace: "all", owner: "all" });
  const shown = useMemo(() => (connections ?? []).filter((connection) => matches(query, connection.clientName) && filter.workspace === "all"),
    [connections, filter.workspace, query]);
  const filterGroups: FilterGroup[] = [
    { key: "workspace", label: t("developerTools.columns.createdIn"), choices: [
      { value: "all", label: t("developerTools.filter.all") },
      { value: "every", label: t("developerTools.allWorkspaces"), icon: <GlobeIcon size="small" aria-hidden="true" /> }] },
    { key: "owner", label: t("developerTools.columns.createdBy"), choices: [
      { value: "all", label: t("developerTools.filter.everyone") }, { value: "me", label: t("developerTools.filter.me") }] },
  ];
  return (
    <section role="tabpanel" data-developer-mcp-tokens>
      <ListBar query={query} onQuery={setQuery} filter={<ListFilterMenu groups={filterGroups} values={filter}
        active={filter.workspace !== "all" || filter.owner !== "all"} onChoose={(key, value) => setFilter({ ...filter, [key]: value })} />} action={
        <button type="button" className={styles.primary} data-developer-new-mcp-token={workspace ? "" : undefined}
          data-developer-connect-agent={workspace ? undefined : ""} onClick={() => setCreating(true)}>
          <Plus size="small" aria-hidden="true" />{workspace ? t("developerTools.newMcpToken") : t("agents.connect")}
        </button>} />
      {workspace ? null : <div className={styles.needsWorkspace}><NeedsWorkspace session={session} what="mcpToken" /></div>}
      {connections ? (
        <Table rows={shown.length} empty={t("developerTools.mcpEmpty")} shares={MCP_TOKEN_SHARES} columns={[t("developerTools.columns.mcpClient"),
          t("developerTools.columns.createdIn"), t("developerTools.columns.authType"), t("developerTools.columns.createdBy"),
          t("developerTools.columns.created")]} sortedBy={t("developerTools.columns.created")}>
          {shown.map((connection) => (
            // A row opens its token's page: its square (its icon, or its first letter), its name and
            // what it may do, where it was made beside its workspace's mark, and "MCP 토큰".
            <Fragment key={connection.id}><tr data-mcp-connection={connection.id} className={styles.openRow} tabIndex={0}
              onClick={() => pushRoute(developerMcpTokenHref(connection.id))}
              onKeyDown={(event) => { if (fieldEnter(event)) pushRoute(developerMcpTokenHref(connection.id)); }}>
              <td>
                <span className={styles.connection}>
                  <ConnectionMark name={connection.clientName} icon={connection.icon} />
                  <span>
                    <strong>{connection.clientName}</strong>
                    {/* An MCP token says what its tools let it do (internal/app/mcp_connection_list_capabilities.go),
                        in the words of a connection's capabilities; the others their description. */}
                    {connection.kind === "token" ? connection.capabilities?.length ? <small data-mcp-connection-capabilities>
                      {listed(connection.capabilities.map((capability) => t(`developerTools.internal.capability.${capability}`)))}</small> : null
                      : connection.description ? <small>{connection.description}</small> : null}
                    {connection.status === "expired" ? <small data-mcp-connection-expired>{t("tokenStatusExpired")}</small> : null}
                  </span>
                </span>
              </td>
              {/* "—" for an agent of someone in no workspace, and for a token whose workspace is lost. */}
              <td>{workspace && connection.workspaces.length ? <span className={styles.person}><WorkspaceMark workspace={workspace} />
                <span className={shared.cut}>{listed(connection.workspaces.map((place) => place.name)) || workspace.name}</span></span>
                : <span className={shared.unused}>—</span>}</td>
              {/* Its kind as the list says it (internal/app/connection_kind_ways.go): an agent connection, made by
                  a connection code, `leafen connect` or a chat app's connector, is no MCP token; an app is an
                  OAuth client's. */}
              <td data-mcp-connection-kind={connection.kind}>{connection.kind === "agent" ? t("agents.connectionKind.agent")
                : connection.kind === "app" ? t("developerTools.oauth") : t("developerTools.mcpTokenKind")}</td>
              <td><Me session={session} /></td>
              <td className={shared.when}>{date(connection.createdAt)}</td>
            </tr>
            {/* Where its organizations' key policy refuses its key, as the agent list says it. */}
            {(["keysOff", "keyDays"] as const).map((refusal) => {
              const names = listed(connection.workspaces.filter((place) => place.keyRefusal === refusal).map((place) => place.name || place.id));
              return names ? <KeyRefusalTableRow key={refusal} refusal={refusal} next={connection.kind === "token" ? "page" : "connect"}
                workspaces={names} columns={5} /> : null;
            })}
            </Fragment>
          ))}
        </Table>
      ) : null}
      {error ? <p className={styles.error} role="alert">{error}</p> : null}
      {creating && !workspace ? <AgentConnectDialog session={session} workspaceId={null}
        onClose={() => { setCreating(false); setGeneration((value) => value + 1); }} /> : null}
      {creating && workspace ? <DeveloperMcpTokenDialog session={session} workspace={workspace}
        onClose={(made) => { setCreating(false); if (made) setGeneration((value) => value + 1); }}
        onMade={(id) => { setCreating(false); pushRoute(developerMcpTokenHref(id)); }} /> : null}
    </section>
  );
}

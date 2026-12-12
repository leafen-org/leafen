import { useEffect, useMemo, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { TopBar } from "@/components/page/TopBar";
import { useProductPages } from "@/components/product/productPagesContext";
import { setDocumentChrome } from "@/lib/documentChrome";
import {
  deleteInternalConnection, listInternalConnections, updateInternalConnection,
  type InternalConnection, type InternalConnectionCapabilities,
} from "@/lib/internalConnections";
import { developerToolsHref, pushRoute } from "@/lib/router";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import { DeveloperConnectionCrumbs } from "./DeveloperConnectionPage";
import { InternalConnectionShare } from "./InternalConnectionShare";
import { InternalConnectionContentAccess as ContentAccess } from "./InternalConnectionContentAccess";
import { InternalConnectionWebhooks } from "./InternalConnectionWebhooks";
import { ConnectionIconEdit } from "./ConnectionIcon";
import { askDeveloperDelete } from "./DeveloperQuestions";
import { DeveloperDangerZone } from "./DeveloperDangerZone";
import { InternalConnectionTokenCard } from "./InternalConnectionTokenCard";
import { InternalConnectionSigningKeys } from "./InternalConnectionSigningKeys";
import styles from "./DeveloperTools.module.css";
import pageTabs from "./DeveloperPageTabs.module.css";
import own from "./InternalConnection.module.css";

type Tab = "config" | "access" | "webhooks";
const TABS: readonly Tab[] = ["config", "access", "webhooks"];

/**
 * An internal connection's own page: its name, then 구성 —
 * 정보 표시, API 통합 토큰 (InternalConnectionTokenCard), 프로그래밍 방식 토큰
 * 교체 (InternalConnectionSigningKeys), 기능 and 위험 구역 —
 * 콘텐츠 사용 권한 (the pages it reaches, "편집 권한" to choose them) and
 * 웹훅 (InternalConnectionWebhooks); who manages it is under the bar's
 * "공유" (InternalConnectionShare). There is no 에이전트 사용 권한 tab and no
 * "에이전트 기능" group in 기능: Leafen holds no agent.
 */
export function InternalConnectionPage({ session, connectionId }: { session: Session; connectionId: string }) {
  const { t } = useTranslation(["workspaceSettingsDialog", "common"]);
  const pages = useProductPages();
  const workspace = useMemo(() => pages?.workspaces?.find((candidate) => candidate.id === pages.workspaceId), [pages?.workspaces, pages?.workspaceId]);
  const [connection, setConnection] = useState<InternalConnection | null | undefined>(undefined);
  const [tab, setTab] = useState<Tab>("config");
  const [error, setError] = useState("");
  useEffect(() => {
    if (!workspace) return;
    const controller = new AbortController();
    void listInternalConnections(session, workspace.id, controller.signal)
      .then((items) => setConnection(items.find((candidate) => candidate.id === connectionId) ?? null))
      .catch((failure) => { if (!controller.signal.aborted) { setConnection(null); setError(settingsErrorMessage(failure, t("appLoadFailed"))); } });
    return () => controller.abort();
  }, [connectionId, session, t, workspace]);
  useEffect(() => { if (connection) setDocumentChrome({ title: connection.name }); }, [connection]);

  async function save(change: { name?: string; icon?: string; capabilities?: InternalConnectionCapabilities }) {
    if (!connection || !workspace) return;
    const before = connection;
    setConnection({ ...connection, ...change });
    setError("");
    try {
      setConnection(await updateInternalConnection(session, workspace.id, connection.id, change));
    } catch (failure) {
      setConnection(before);
      setError(settingsErrorMessage(failure, t("appFailed")));
    }
  }
  async function remove() {
    if (!connection || !workspace || !await askDeveloperDelete()) return;
    try {
      await deleteInternalConnection(session, workspace.id, connection.id);
      pushRoute(developerToolsHref("connections"));
    } catch (failure) {
      setError(settingsErrorMessage(failure, t("appFailed")));
    }
  }

  const name = connection?.name ?? "";
  const capabilities = connection?.capabilities;
  // A capability is one button: its box, its name and the line
  // under it. Tab stops at every row, each radio too, and Enter or Space
  // picks it.
  const choice = (role: "checkbox" | "radio", checked: boolean, label: string, note: string,
    data: Record<`data-${string}`, string>, pick: () => void) => (
    <button key={label} type="button" role={role} aria-checked={checked} className={own.capability} {...data} onClick={pick}>
      <span className={own.box} aria-hidden="true">
        {!checked ? null : role === "radio" ? <span className={own.dot} /> : (
          <svg viewBox="0 0 12 12" width="12" height="12" fill="none">
            <path d="M2 6l2.5 2.5L10 3" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" />
          </svg>)}
      </span>
      <span className={own.capabilityText}><strong>{label}</strong><small>{note}</small></span>
    </button>
  );
  const check = (key: Exclude<keyof InternalConnectionCapabilities, "userInfo">) => choice("checkbox", Boolean(capabilities?.[key]),
    t(`developerTools.internal.capability.${key}`), t(`developerTools.internal.capability.${key}Note`), { "data-capability": key },
    () => capabilities && void save({ capabilities: { ...capabilities, [key]: !capabilities[key] } }));
  const group = (label: string, role: "group" | "radiogroup", rows: ReactNode) => (
    <div className={own.group} role={role} aria-label={label}>
      <h3 className={own.groupName}>{label}</h3>
      <div className={own.capabilities}>{rows}</div>
    </div>
  );
  return (
    <>
      <TopBar title={name || t("developerTools.title")} crumbs={<DeveloperConnectionCrumbs name={name} />}
        screenActions={connection && workspace ? <InternalConnectionShare session={session} workspace={workspace} connectionId={connection.id} /> : undefined} />
      <main className={styles.page} data-internal-connection={connectionId}>
        {connection === null ? <p className={styles.description}>{error || t("developerTools.connection.missing")}</p> : connection && workspace ? <>
          <h1 className={styles.title}>{connection.name}</h1>
          <nav className={`${styles.tabs} ${pageTabs.tabs}`} role="tablist" aria-label={connection.name}>
            {TABS.map((candidate) => (
              <button key={candidate} type="button" role="tab" aria-selected={candidate === tab} className={styles.tab}
                data-internal-connection-tab={candidate} onClick={() => setTab(candidate)}>{t(`developerTools.internal.tabs.${candidate}`)}</button>
            ))}
          </nav>
          {tab === "config" ? <>
            <section className={styles.card} data-connection-card="display">
              <h2 className={styles.cardTitle}>{t("developerTools.connection.display")}</h2>
              <div className={styles.fieldGrid}>
                <div className={styles.displayRow}>
                  <ConnectionIconEdit kind="internal" name={connection.name} icon={connection.icon} onChange={(icon) => void save({ icon })} />
                  <label className={styles.cardField}>
                    <span>{t("developerTools.connection.name")}</span>
                    <input defaultValue={connection.name} maxLength={100} data-connection-name
                      onBlur={(event) => { const value = event.currentTarget.value.trim(); if (value && value !== connection.name) void save({ name: value }); }} />
                  </label>
                </div>
              </div>
            </section>
            <InternalConnectionTokenCard session={session} workspace={workspace} connection={connection} onConnection={setConnection} />
            <InternalConnectionSigningKeys session={session} workspaceId={workspace.id} connection={connection} onConnection={setConnection} />
            <section className={styles.card} data-connection-card="capabilities">
              <h2 className={styles.cardTitle}>{t("developerTools.internal.capabilities")}</h2>
              <p className={styles.description}>{t("developerTools.internal.capabilitiesDescription")}</p>
              <div className={own.capabilityGrid}>
                {group(t("developerTools.internal.contentGroup"), "group", <>{check("readContent")}{check("updateContent")}{check("insertContent")}</>)}
                {group(t("developerTools.internal.commentGroup"), "group", <>{check("readComments")}{check("insertComments")}</>)}
              </div>
              <div className={own.capabilityGrid}>
                {group(t("developerTools.internal.userGroup"), "radiogroup", (["none", "no_email", "email"] as const).map((level) => (
                  choice("radio", capabilities?.userInfo === level, t(`developerTools.internal.userInfo.${level}`),
                    t(`developerTools.internal.userInfo.${level}Note`), { "data-user-info": level },
                    () => capabilities && capabilities.userInfo !== level && void save({ capabilities: { ...capabilities, userInfo: level } }))
                )))}
              </div>
            </section>
            <DeveloperDangerZone kind="connection" description={t("developerTools.internal.dangerDescription")} onRemove={() => void remove()} />
          </> : tab === "access" ? (
            <ContentAccess session={session} workspaceId={workspace.id} connection={connection}
              onPages={(count) => setConnection((current) => current && { ...current, pages: count })} />
          ) : (
            <InternalConnectionWebhooks session={session} workspaceId={workspace.id} connection={connection} />
          )}
          {error ? <p className={styles.error} role="alert">{error}</p> : null}
        </> : null}
      </main>
    </>
  );
}

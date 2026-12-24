import { useCallback, useState } from "react";
import { useTranslation } from "react-i18next";
import { Plus } from "@/icons/leafen";
import type { MCPService } from "@/mcpServicesApi";
import type { Session } from "@/types";
import { PersonSteps } from "../admin/PersonSteps";
import table from "./DeveloperSettings.module.css";
import { MCPServiceAddDialog } from "./MCPServiceAddDialog";
import { MCPServiceToolsDialog } from "./MCPServiceToolsDialog";
import { MCPServiceRows, useMCPServices } from "./MCPServices";
import services from "./MCPServices.module.css";
import styles from "./SettingsItemRows.module.css";
import { ListNotice } from "./SettingsRowNotice";
import { styles as settingsStyles } from "./workspaceSettingsOverviewStyles";

/**
 * "연결" for someone in no workspace, and for a guest of one, whose list has no line for it: the outside services they
 * signed in to, or their agent added for them, and what waits for them to enter — theirs, and no workspace's
 * (WorkspaceConnectionsSection has these among a workspace's). A notice about either opens here.
 */
export function OwnConnectionsSection({ session }: { session: Session }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const mine = useMCPServices(session);
  const [adding, setAdding] = useState<{ again: MCPService | null } | null>(null);
  const [managing, setManaging] = useState<MCPService | null>(null);
  const closeAdding = useCallback(() => setAdding(null), []);
  const closeManaging = useCallback(() => setManaging(null), []);
  return (
    <div data-own-connections>
      <div className={services.addBar}>
        <button type="button" className={services.addButton} onClick={() => setAdding({ again: null })} data-connection-add-mcp>
          <Plus size="small" aria-hidden="true" />{t("mcpService.add")}
        </button>
      </div>
      <PersonSteps session={session} section="integrations" outsideConsole onDone={() => void mine.reload()} />
      <section className={settingsStyles.section} role="region" aria-label={t("navIntegrations")}>
        {mine.services ? <MCPServiceRows session={session} services={mine.services} onChanged={mine.reload}
          onReconnect={(again) => setAdding({ again })} onManage={setManaging} /> : null}
        {mine.nextCursor ? (
          <button type="button" className={table.secondary} data-mcp-services-more onClick={() => void mine.loadMore()}>{t("loadMore")}</button>
        ) : null}
        {mine.error ? <ListNotice role="alert" onRetry={() => void mine.reload()}>{mine.error}</ListNotice> : null}
        {mine.services?.length === 0 ? <div className={styles.empty}>{t("connectionsEmpty")}</div> : null}
      </section>
      {adding ? <MCPServiceAddDialog session={session} again={adding.again} onChanged={mine.reload} onClose={closeAdding} /> : null}
      {managing ? <MCPServiceToolsDialog session={session} service={managing} onChanged={mine.reload} onClose={closeManaging} /> : null}
    </div>
  );
}

import { useRef } from "react";
import { useTranslation } from "react-i18next";
import { AdministratorWorkspaceFiles } from "@/components/admin/AdministratorWorkspaceFiles";
import { AdministratorWorkspacePages } from "@/components/admin/AdministratorWorkspacePages";
import { useSettingsStepTab } from "./settingsSteps";
import { NativeTab, useNativeTabs } from "@/lib/nativeTabs";
import type { Session, Workspace } from "@/types";
import { SettingsSectionTitle } from "./SettingsSectionTitle";
import rows from "./SettingsRows.module.css";
import tabStyles from "./WorkspaceAnalytics.module.css";
import { styles } from "./workspaceSettingsOverviewStyles";

const TABS = ["pages", "files"] as const;
type ContentTab = typeof TABS[number];

/**
 * 사용량's pages and files, for the workspace's owners: its pages by where
 * they are, each read and put in the trash or, from the trash, deleted, and
 * its files, the largest first or by person, to download or, unused, delete.
 * Another member's own private pages, and the files on them, stay theirs; what
 * an owner does here goes to the organization's audit log.
 */
export function WorkspaceContentSection({ session, workspace }: { session: Session; workspace: Workspace }) {
  const { t } = useTranslation(["workspaceSettingsDialog", "serverConsole"]);
  const [tab, setTab] = useSettingsStepTab<ContentTab>("content", "pages");
  const tabListRef = useRef<HTMLDivElement>(null);
  const tabList = useNativeTabs<ContentTab>({
    tabs: TABS.map((key) => ({ key, text: t(`serverConsole:workspaceContent.tabs.${key}`) })),
    selected: tab, onSelect: setTab, label: t("workspaceContentTitle"), listRef: tabListRef,
  });
  return (
    <section className={styles.section} aria-labelledby="workspace-content-title" data-settings-part="pages-and-files" data-workspace-content>
      <SettingsSectionTitle id="workspace-content-title" className={styles.sectionTitle}>{t("workspaceContentTitle")}</SettingsSectionTitle>
      <p className={rows.lead}>{t("serverConsole:workspaceContent.notice")}</p>
      <div {...tabList.tabListProps} ref={tabListRef} className={tabStyles.tabs}>
        {TABS.map((key) => (
          <NativeTab key={key} state={tabList.state} tabKey={key} className={tabStyles.tab} data-workspace-content-tab={key}>
            {t(`serverConsole:workspaceContent.tabs.${key}`)}
          </NativeTab>
        ))}
      </div>
      <div role="tabpanel">
        {tab === "pages" ? <AdministratorWorkspacePages session={session} workspaceId={workspace.id} />
          : <AdministratorWorkspaceFiles session={session} workspaceId={workspace.id} />}
      </div>
    </section>
  );
}

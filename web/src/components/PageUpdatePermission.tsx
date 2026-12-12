import type { MouseEvent, ReactNode } from "react";
import { Trans, useTranslation } from "react-i18next";
import { koreanActorSubject } from "@/lib/koreanParticles";
import type { WorkspaceActivityRecord } from "@/workspaceActivityWire.generated";
import { InboxPermissionChanges } from "./updates/InboxPermissionChange";
import { ActivityTarget } from "./updates/ActivityTarget";
import type { Page } from "@/types";
import { permissionLineContext, permissionLineSentence } from "./updates/permissionLine";
import styles from "./PageAnalyticsPanel.module.css";

/**
 * A permission line of the page in its updates: permissions changed, or access the pages above gave taken
 * away or restored (permissionLineSentence) — its time and place, and each
 * share it changed under it, as the workspace's updates draw them
 * (WorkspaceActivityFeed.tsx). The reader's own lines, as
 * theirs are there (workspace_activity_permission_notices.go).
 */
export function PageUpdatePermission({ record, page, icon, href, meta, readerId, nameOf, workspaceName, onFollow }: {
  record: WorkspaceActivityRecord;
  /** The page's name, as the panel's other lines name it, and its icon before it. */
  page: string;
  icon?: Page;
  href: string;
  /** Its time and place line. */
  meta: ReactNode;
  readerId: string;
  /** A person's name, "" when not known. */
  nameOf(userId: string): string;
  /** The page's workspace's name, for everyone in it. */
  workspaceName: string;
  onFollow(event: MouseEvent<HTMLAnchorElement>): void;
}) {
  const { t } = useTranslation("updatesPanel");
  const self = record.actorId === readerId;
  const named = nameOf(record.actorId);
  const person = self ? t("inbox.activity.self") : named || t("inbox.someone");
  const changes = record.permissions?.length ? record.permissions : [record];
  return <>
    <p className={styles.updateSummary}>
      <Trans t={t} i18nKey={`inbox.sentences.${permissionLineSentence(record)}`} context={permissionLineContext(record.actorId, readerId)}
        values={{ name: person, title: page, subject: koreanActorSubject(self ? "reader" : named ? "person" : "unnamed") }}
        // Trans supplies the page's name as the link text; the reader in the line's weight, anyone else bold.
        components={{ name: self ? <span /> : <strong className={styles.updateWho} />,
          page: <ActivityTarget page={icon} href={href} onFollow={onFollow} /> }} />
    </p>
    {meta}
    <InboxPermissionChanges changes={changes.map((change) => ({
      reader: change.entityType === "generalAccess" ? t("inbox.activity.everyoneInWorkspace", { name: workspaceName }) : nameOf(change.entityId),
      from: change.fromRole ?? "", to: change.toRole ?? "" }))} />
  </>;
}

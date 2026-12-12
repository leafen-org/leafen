import { useTranslation } from "react-i18next";
import { useProductPagesSelect } from "@/components/product/productPagesStore";
import { copyText } from "@/lib/copyText";
import { useOptionalProductToast } from "@/lib/productToast";
import { styles as account } from "@/components/account/accountSettingsStyles";
import { canManageWorkspace } from "./workspaceSettingsPageModel";
import styles from "./SettingsTouchWorkspaceInfo.module.css";

/**
 * "SAML SSO와 SCIM 설정 정보" in a touch screen's 기본 설정: the workspace's ID and its
 * address's name, each a grey name and its value side by side in two even
 * columns, the value underlined; pressing a value copies it, told in a
 * toast. Its title is a section's of the window (a phone's long screen gives
 * it its 20px one, AccountSettingsPhone.module.css). Nothing for a member, a
 * guest or no workspace.
 */
export function SettingsTouchWorkspaceInfo({ workspaceId }: { workspaceId: string | null }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const toast = useOptionalProductToast();
  const workspace = useProductPagesSelect((product) => product?.workspaces?.find((item) => item.id === workspaceId) ?? null);
  if (!workspace || workspace.guest || !canManageWorkspace(workspace)) return null;
  const copy = (value: string, copied: string) => void copyText(value)
    .then((done) => toast?.notify(done ? copied : t("common:couldNotCopy"), done ? "default" : "error"));
  const rows: Array<[string, string, string]> = [[t("identityWorkspaceId"), workspace.id, t("workspaceIdCopied")]];
  if (workspace.domain) rows.push([t("identityWorkspaceDomain"), workspace.domain, t("common:copiedToClipboard")]);
  return (
    <section className={account.section} role="region" aria-label={t("identitySetupTitle")} data-preferences-group="workspace-info">
      <div className={account.sectionTitle}>{t("identitySetupTitle")}</div>
      <div className={styles.grid}>
        {rows.map(([name, value, copied]) => [
          <span key={`${name}:name`} className={styles.name}>{name}</span>,
          <span key={`${name}:value`}>
            <button type="button" className={styles.value} onClick={() => copy(value, copied)}>{value}</button>
          </span>,
        ])}
      </div>
    </section>
  );
}

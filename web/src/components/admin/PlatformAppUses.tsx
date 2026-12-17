import { useTranslation } from "react-i18next";
import type { PlatformUseNamed } from "./platformAppsApi";
import styles from "./AdministratorApps.module.css";
import reviewStyles from "./AppPackageReviewDialog.module.css";

type Use = PlatformUseNamed;
type Translate = (key: string, values?: Record<string, unknown>) => string;

/** A service an app uses and how far, in the reader's words: "페이지 읽기". */
export function platformUseText(use: Use, t: Translate): string {
  const service = t(`apps.platform.services.${use.service}`, { defaultValue: use.title || use.service });
  return t(use.may === "change" ? "apps.platform.useChange" : "apps.platform.useRead", { service });
}

/**
 * What an app on the app platform does as the people at it — each service it
 * uses and how far, one a line, what is new against the version installed
 * marked — and that each person lets it the first time they open it.
 */
export function PlatformAppUses({ uses, was, outside }: { uses: readonly Use[]; was?: readonly Use[]; outside?: boolean }) {
  const { t } = useTranslation("serverConsole");
  // An app that reaches outside does more than keep its own data, which the lines after say.
  if (!uses.length) return <p className={styles.note} data-platform-app-uses="none">{t(outside ? "apps.platform.usesNoService" : "apps.platform.usesNothing")}</p>;
  const fresh = (use: Use) => was !== undefined && !was.some((each) => each.service === use.service && (each.may === use.may || each.may === "change"));
  return (
    <>
      <div className={styles.permissionsTitle}>{t("apps.platform.usesTitle")}</div>
      <ul className={styles.note} data-platform-app-uses>
        {uses.map((use) => (
          <li key={use.service}>
            {platformUseText(use, t)}
            {use.here === false ? ` · ${t("apps.platform.serviceGone")}` : ""}
            {fresh(use) ? <span className={reviewStyles.added}>{t("apps.platform.fresh")}</span> : null}
            {use.says ? <span className={reviewStyles.agentText}>{use.says}</span> : null}
          </li>
        ))}
      </ul>
      <p className={styles.note}>{t("apps.platform.usesNote")}</p>
    </>
  );
}

import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { PlatformUseNamed } from "./platformAppsApi";
import type { PlatformAskedItem } from "./platformAskedApi";
import { useAskedWords } from "@/lib/useAskedWords";
import { askedPieces, askedText } from "../../../../shared-web/src/askedWords";
import reviewStyles from "./AppPackageReviewDialog.module.css";

type Use = PlatformUseNamed;
type Translate = (key: string, values?: Record<string, unknown>) => string;

/** A service an app uses and how far, in the reader's words: "페이지 읽기". */
export function platformUseText(use: Use, t: Translate): string {
  if (use.service === "invitations") return t("apps.platform.useInvitations");
  const service = t(`apps.platform.services.${use.service}`, { defaultValue: use.title || use.service });
  return t(use.may === "change" ? "apps.platform.useChange" : "apps.platform.useRead", { service });
}

/**
 * What an app on the app platform does as the people at it — each service it
 * uses and how far, a line each with what the service says of it, `marks`
 * beside it — and that each person lets it the first time they open it.
 */
export function PlatformAppUses({ uses, items, marks }: { uses: readonly Use[]; items: readonly PlatformAskedItem[]; marks(item: PlatformAskedItem): ReactNode }) {
  const { t } = useTranslation("serverConsole");
  const words = useAskedWords();
  const says = (use: Use) => {
    const said = askedPieces(use.saysMeans, words);
    return said ? askedText(said) : use.says;
  };
  return (
    <>
      {items.map((item) => {
        const use = uses.find((each) => each.service === item.key) ?? { service: item.key, may: item.does === "change" ? "change" as const : "read" as const, title: item.name };
        return (
          <li key={item.key} data-platform-app-review-ask="uses">
            {platformUseText(use, t)}
            {use.here === false ? ` · ${t("apps.platform.serviceGone")}` : ""}
            {marks(item)}
            {use.says ? <span className={reviewStyles.agentText}>{says(use)}</span> : null}
          </li>
        );
      })}
      <li>{t("apps.platform.usesNote")}</li>
    </>
  );
}

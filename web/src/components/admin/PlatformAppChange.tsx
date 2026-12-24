import { useTranslation } from "react-i18next";
import type { PlatformAskedItem } from "./platformAskedApi";
import reviewStyles from "./AppPackageReviewDialog.module.css";
import own from "./PlatformAppReview.module.css";

/** Marks a line an update asks anew, or asks more of than the version installed; nothing beside what it asked before. */
export function ChangeMark({ change }: Pick<PlatformAskedItem, "change">) {
  const { t } = useTranslation("serverConsole");
  return change ? <span className={reviewStyles.added} data-platform-app-review-change={change}>{t(change === "new" ? "apps.platform.fresh" : "apps.platform.freshMore")}</span> : null;
}

/** What is said beside an item: what an update makes of it, and that the install alone leaves it off. */
export function ItemMarks({ item }: { item: Pick<PlatformAskedItem, "change" | "stands"> }) {
  const { t } = useTranslation("serverConsole");
  return (
    <>
      <ChangeMark change={item.change} />
      {item.stands ? <span className={own.stands} data-platform-app-review-stands={item.stands}>{t(item.stands === "boxed" ? "apps.platform.standsBoxed" : item.stands === "off" ? "apps.platform.standsOff" : "apps.platform.standsShut")}</span> : null}
    </>
  );
}

import { useTranslation } from "react-i18next";
import { FillChevronDown, LockIcon } from "@/icons/leafen";
import { styles } from "./topBarStyles";

/**
 * A private page's place after its path: a top page only its reader can open
 * reads "🔒 개인 페이지 ⌄", is tipped "본인만 액세스 가능 / 클릭하여 옮기기"
 * beside it, and opens the move popover under it — locked too, before its
 * lock's chip, where the page's menu has no 옮기기 (TopBar's `movable`). A
 * page under another, or one others share, has none.
 * Its ⌄ is a filled chevron at 11px in the third icon colour, 5 after the
 * words.
 */
export function TopBarPrivatePlace({ onMove }: { onMove: (from: HTMLElement) => void }) {
  const { t } = useTranslation(["topBar", "sidebar"]);
  return (
    <button type="button" className={styles.privatePlace} data-topbar-private-place aria-haspopup="dialog"
      data-icon-tip={t("topBar:privatePlaceTip")} data-tip-keys={t("topBar:clickToMove")} data-tip-side="end"
      onClick={(event) => onMove(event.currentTarget)}>
      <LockIcon size="small" weight="fill" aria-hidden="true" />
      <span>{t("sidebar:privatePages")}</span>
      <FillChevronDown size="micro" aria-hidden="true" />
    </button>
  );
}

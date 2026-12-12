import { useTranslation } from "react-i18next";
import { RepeatIcon, TeamspaceIcon } from "@/icons/leafen";
import { NativeActionMenu, NativeActionMenuItem } from "@/lib/nativeActionMenu";
import { keepLayerKeys } from "@/lib/overlayLayer";
import { RowMenuBesideSubmenu } from "./RowMenuSubmenus";
import styles from "./RowMenu.module.css";
import convertStyles from "./RowMenuConvert.module.css";

/**
 * "전환 ›" beside a sidebar page's menu, for an owner of the teamspace the
 * page is in: 300 wide, "팀스페이스" with what it makes under its
 * name, then "위키" — "위키 되돌리기" on a wiki's own page. Choosing either
 * closes the menu; the teamspace asks first (usePageTeamspaceConversion).
 */
export function RowMenuConvertSubmenu({ row, busy, wikiLabel, onTeamspace, onWiki, onClose, hold }: {
  row: HTMLElement;
  busy: boolean;
  wikiLabel: string;
  onTeamspace(): void;
  onWiki(): void;
  onClose(): void;
  /** Keeps it open while the pointer is on it (useSubmenuHover). */
  hold(): void;
}) {
  const { t } = useTranslation(["rowMenu", "blockHandle"]);
  return (
    <span className={styles.submenuHost} onKeyDown={keepLayerKeys} onPointerMove={hold}>
      <RowMenuBesideSubmenu row={row} width={300} label={t("blockHandle:menu.turnInto")} onClose={onClose} ownMenu>
        <NativeActionMenu aria-label={t("blockHandle:menu.turnInto")}>
          <NativeActionMenuItem type="button" className={`${styles.submenuItem} ${convertStyles.noted}`} data-menu-item
            data-sidebar-page-action="teamspace" role="menuitem" disabled={busy} onClick={onTeamspace}>
            <TeamspaceIcon size="regular" aria-hidden="true" />
            <span className={convertStyles.words}>
              <span>{t("rowMenu:convert.teamspace")}</span>
              <span className={convertStyles.note}>{t("rowMenu:convert.teamspaceNote")}</span>
            </span>
          </NativeActionMenuItem>
          <NativeActionMenuItem type="button" className={styles.submenuItem} data-menu-item
            data-sidebar-page-action="wiki" role="menuitem" disabled={busy} onClick={onWiki}>
            <RepeatIcon size="regular" aria-hidden="true" />
            <span>{wikiLabel}</span>
          </NativeActionMenuItem>
        </NativeActionMenu>
      </RowMenuBesideSubmenu>
    </span>
  );
}

import type common from "@/locales/en/common.json";
import { i18next } from "@/i18n";
import styles from "./MenuPartTitle.module.css";

/** The names the parts of menus, panels and lists go by (common's menuParts). */
export type MenuPartName = keyof typeof common["menuParts"];

/** A part's name in the reader's language. */
export function menuPartTitle(name: MenuPartName) {
  return i18next.t(`common:menuParts.${name}`);
}

/** The name over a part of a menu or a panel, after a line between the parts where it follows another (`line`). */
export function MenuPartTitle({ name, className, line = false }: { name: MenuPartName; className?: string; line?: boolean }) {
  return <>
    {line ? <div className={styles.line} role="separator" /> : null}
    <div className={`${styles.title} ${className ?? ""}`} data-menu-title={name}>{menuPartTitle(name)}</div>
  </>;
}

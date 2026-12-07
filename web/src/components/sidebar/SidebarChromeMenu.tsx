import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { SlidersIcon } from "@/icons/leafen";
import { SidebarActionMenu } from "./SidebarActionMenu";
import { styles } from "./sidebarStyles";

// A section's heading carries the classes of each of the sidebar's sheets that style it.
const HEADING = styles.sectionLabel.split(/\s+/).filter(Boolean);

// A shortcut's row or a section's heading, which a right press opens the sidebar's own menu on.
function sidebarChromeAt(target: EventTarget | null) {
  if (!(target instanceof Element)) return null;
  for (let element: Element | null = target; element; element = element.parentElement) {
    const { classList } = element;
    if (element.hasAttribute("data-sidebar-shortcut") || HEADING.every((name) => classList.contains(name))) return element;
    if (element.matches('[role="menu"], [role="dialog"]')) return null;
  }
  return null;
}

/**
 * The sidebar's own menu, which a right press on a shortcut's row or a
 * section's heading opens at the pointer, as Notion's (seen 2026-11-30 in
 * Chrome at 1440, a shortcut row and a section heading in two tabs: a 240px
 * menu, its top left at the pointer itself, its first row lit): "사이드바 사용자 지정", opening the
 * sidebar's customize mode. Notion's second row, a picture of the sidebar,
 * Leafen has not. A row with a menu of its own (a teamspace's head) keeps
 * its own; while customizing, the browser's.
 */
export function SidebarChromeMenu({ onCustomize }: { onCustomize?: () => void }) {
  const { t } = useTranslation("sidebar");
  const [at, setAt] = useState<{ x: number; y: number } | null>(null);
  const opener = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (!onCustomize) return undefined;
    const pressed = (event: MouseEvent) => {
      if (event.defaultPrevented || !sidebarChromeAt(event.target)) return;
      event.preventDefault();
      setAt({ x: event.clientX, y: event.clientY });
    };
    document.addEventListener("contextmenu", pressed);
    return () => document.removeEventListener("contextmenu", pressed);
  }, [onCustomize]);
  if (!at || !onCustomize) return null;
  const close = () => setAt(null);
  return createPortal(
    <SidebarActionMenu button={opener} label={t("customizeSidebar")} width={240} highlightFirst at={at} data={{ "data-sidebar-chrome-menu": "" }}
      close={close}
      rows={[{ key: "customize", label: t("customizeSidebar"), icon: <SlidersIcon size="regular" aria-hidden="true" />,
        data: { "data-sidebar-chrome-action": "customize" }, run: () => { close(); onCustomize(); } }]} />,
    document.body,
  );
}

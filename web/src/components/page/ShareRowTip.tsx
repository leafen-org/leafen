import { type ReactNode, useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { placeRowTip, popoverPlacementStyle, usePopoverPlacement } from "@/lib/popoverPlacement";
import { mouseBringsTips, useTipPress } from "@/lib/tipTiming";
import { publicMutationRoles, type PublicMutationRole } from "@/publicMutationWire.generated";
import styles from "./ShareRowTip.module.css";

/**
 * What a share window row's access means, in a dark tip while the pointer is
 * over the row: beside the row where the window has room, else under its middle. It
 * goes as the app's other tips go (lib/tipTiming.ts): off the row or with a
 * press anywhere. Where only the words carry it (`wordsOnly`), over them.
 */
export function ShareRowTip({ text, className, children, wordsOnly = false }: {
  text: ReactNode; className?: string; children: ReactNode; wordsOnly?: boolean;
}) {
  const [anchor, setAnchor] = useState<DOMRect | null>(null);
  const tipRef = useRef<HTMLDivElement>(null), own = useRef<HTMLSpanElement>(null);
  // The row it stands beside: a person's, or a group's or general access's (data-share-tip-row).
  const row = () => own.current?.closest<HTMLElement>("[data-share-row], [data-share-tip-row]") ?? own.current;
  const hovered = () => wordsOnly ? own.current : row();
  const show = (event: { buttons: number }) => {
    const place = row();
    if (place && mouseBringsTips(event)) setAnchor(place.getBoundingClientRect());
  };
  const hide = () => setAnchor(null);
  const latestShow = useRef(show);
  useEffect(() => { latestShow.current = show; });
  useEffect(() => {
    const area = wordsOnly ? null : row();
    if (!area) return;
    const enter = (event: MouseEvent) => latestShow.current(event), leave = () => setAnchor(null);
    area.addEventListener("mouseenter", enter);
    area.addEventListener("mouseleave", leave);
    return () => {
      area.removeEventListener("mouseenter", enter);
      area.removeEventListener("mouseleave", leave);
    };
  }, [wordsOnly]);
  useTipPress(anchor !== null, hide, hovered);
  // 6px off the row.
  const place = usePopoverPlacement(tipRef, anchor ? (size, viewport) => placeRowTip(anchor, size, viewport, 6) : null,
    [anchor], undefined, false);
  return <span ref={own} className={className} {...(wordsOnly ? { onMouseEnter: show, onMouseLeave: hide } : {})}>
    {children}
    {anchor && typeof document !== "undefined" ? createPortal(
      <div ref={tipRef} className={styles.tip} style={popoverPlacementStyle(place)} role="tooltip" data-share-row-tip>
        <span className={styles.text}>{text}</span></div>,
      document.body) : null}
  </span>;
}

/** A page named in a tip, with its icon. */
export function ShareRowTipPage({ icon, children }: { icon?: ReactNode; children?: ReactNode }) {
  return <strong className={styles.page}>{icon ? <span className={styles.pageIcon} aria-hidden="true">{icon}</span> : null}{children}</strong>;
}

/** "〈name〉 님은 이 페이지를 …" for a person's own role on the page. */
export function useShareRoleTip() {
  const { t } = useTranslation("topBar");
  return (name: string, role: PublicMutationRole) => t(
    role === publicMutationRoles.fullAccess ? "rowTipFullAccess" : role === publicMutationRoles.edit ? "rowTipEdit"
      : role === publicMutationRoles.comment ? "rowTipComment" : "rowTipView", { name });
}

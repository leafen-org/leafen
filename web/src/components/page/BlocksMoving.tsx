import { useEffect } from "react";
import { useTranslation } from "react-i18next";

import { hearBlocksMovedHere, useBlocksMovingHere } from "@/lib/blocksMoving";
import { useOptionalProductToast } from "@/lib/productToast";
import type { PageBlocksMoving } from "@/workspaceMembershipWire.generated";

import styles from "./PageCopying.module.css";

/** Where the bar names a page's last edit, blocks on their way to or from it count, as a copy of it does (PageCopying.tsx). */
export function BlocksMovingPercent({ moving }: { moving: PageBlocksMoving }) {
  const { t } = useTranslation("topBar");
  return (
    <span className={styles.percent} data-blocks-moving-percent={moving.goingBack ? "back" : moving.copying ? "copying" : "moving"}>
      {t(moving.goingBack ? "blocksGoingBack" : moving.copying ? "copying" : "blocksMoving")}
      <span className={styles.spinner} aria-hidden="true" />
      {moving.percent}%
    </span>
  );
}

const NOTICE_AFTER_MS = 2_000;

/**
 * Blocks take a minute and more to move where there are many: past the moment
 * one expects, the tab that asked says so until they are there, wherever it is
 * by then, and then that they are. One that comes to nothing says so itself,
 * where it was asked for.
 */
export function BlocksMovingNotice() {
  const { t } = useTranslation("blockMoveToDialog");
  const toast = useOptionalProductToast();
  const under = useBlocksMovingHere();
  useEffect(() => {
    if (!under || !toast) return undefined;
    const progress = t(`underWay.${under}`);
    const timer = window.setTimeout(() => toast.notify(progress, "default",
      { label: t("underWay.dismiss"), onClick: () => {}, autoDismissMs: null, dismissible: false }, "progress"), NOTICE_AFTER_MS);
    return () => {
      window.clearTimeout(timer);
      toast.dismissMessage(progress);
    };
    // Once for each stretch of moving.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [under]);
  useEffect(() => hearBlocksMovedHere(({ copying, lasted }) => {
    if (lasted >= NOTICE_AFTER_MS) toast?.notify(t(copying ? "underWay.copied" : "underWay.moved"), "default");
  }), [t, toast]);
  return null;
}

import { Suspense, useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { ChevronDown } from "@/icons/leafen";
import { movePopoverAnchorOf } from "@/components/movePopoverPlacement";
import { lazyScreen } from "@/lib/lazyScreen";
import { PageTitleText } from "@/components/page/TitleWithCustomEmoji";
import type { ProductStatusSink } from "@/lib/productStatus";
import { dimmedButtonTip, usePageMoveRow } from "@/lib/dimmedRowTips";
import { usePageFullAccess } from "@/lib/pageActionAccessContext";
import { useWorkspaceGuest } from "@/lib/pageReaderChrome";
import type { Page, Session } from "@/types";
import { PageIconGlyph } from "./PageIcon";
import styles from "./PagePeekAddTo.module.css";

const MoveToDialog = lazyScreen(() => import("@/components/MoveToDialog").then(({ MoveToDialog: Dialog }) => ({ default: Dialog })), { typedOnOpen: true });

/**
 * "추가 대상 ⌄" in the bar of a peek over a page the sidebar's "+" just made: after a line, grey "추가 대상", the page it
 * went into with its icon and a faint ⌄; pressed, the move list hangs under
 * it and moves the page where it is chosen. Pressed, it leaves the focus
 * where it was — in the page, mostly — which gets it back as the list closes.
 * A page made where one may only edit is theirs to edit, not to move: dim
 * with why, by the rule of its menus' "옮기기" (usePageMoveRow).
 */
export function PagePeekAddTo({ page, pages, session, onPageChange, onStatus }: {
  page: Page;
  pages: Page[];
  session: Session;
  onPageChange: (page: Page) => void;
  onStatus: ProductStatusSink;
}) {
  const { t } = useTranslation("sidebar");
  const buttonRef = useRef<HTMLButtonElement>(null);
  const [open, setOpen] = useState(false);
  const parent = useParentPage(session, pages, page.parentId);
  const { moves, tip } = usePageMoveRow(page, useWorkspaceGuest(page.workspaceId), usePageFullAccess(page.id, true));
  return (
    <span className={styles.addTo}>
      <button ref={buttonRef} type="button" className={styles.addToButton} data-page-peek-add-to data-press-keeps-focus
        aria-haspopup="dialog" aria-expanded={open} aria-disabled={!moves || undefined} {...dimmedButtonTip(tip)} onClick={() => { if (moves) setOpen(true); }}>
        <span className={styles.addToLabel}>{t("addWindow.addTo")}</span>
        {parent ? <PageIconGlyph page={parent} size={18} emojiBox={20} /> : null}
        <span className={styles.addToTitle}>{parent ? <PageTitleText page={parent} /> : page.parentId ? null : t("privatePages")}</span>
        <ChevronDown size="tiny" className={styles.addToChevron} aria-hidden="true" />
      </button>
      {/* Drawn outside the peek's bar, whose buttons' look its rows would take. */}
      {open && moves ? createPortal(
        <Suspense fallback={null}>
          <MoveToDialog pageId={page.id} pages={pages} session={session} anchor={movePopoverAnchorOf(buttonRef.current)} addTo
            onClose={() => setOpen(false)} onMoved={() => setOpen(false)} onPageChange={onPageChange} onStatus={onStatus} />
        </Suspense>,
        document.body,
      ) : null}
    </span>
  );
}

/**
 * The page a page went into, from the list, or read for its name where the
 * list doesn't hold it: a database's page a sidebar link's "+" adds into.
 */
function useParentPage(session: Session, pages: Page[], parentId: string | null | undefined) {
  const listed = pages.find((candidate) => candidate.id === parentId);
  const [read, setRead] = useState<Page>();
  useEffect(() => {
    if (listed || !parentId) return undefined;
    let current = true;
    void api.readPage(session, parentId).then((page) => { if (current) setRead(page); }, () => undefined);
    return () => { current = false; };
  }, [listed, parentId, session]);
  return listed ?? (read && read.id === parentId ? read : undefined);
}

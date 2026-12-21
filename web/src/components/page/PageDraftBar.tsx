import { type ComponentProps, useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { asPartOfStep } from "@/components/editor/pageUndo";
import { X } from "@/icons/leafen";
import { backOverGoneStep, useHistoryReach } from "@/lib/historyReach";
import { PAGES_PATH, pushRoute, replaceRoute } from "@/lib/router";
import type { Page, Session } from "@/types";
import { followFreshPageEdits, freshPageGoes, isFreshPage, leaveFreshPage } from "./freshPages";
import { endPageDraft, usePageDraft } from "./pageDrafts";
import { isDraftMadeHere, useDraftPageLeaving } from "./draftPageLeaving";
import { TopBar } from "./TopBar";
import styles from "./PageDraftBar.module.css";

/**
 * The open page's bar: its own (TopBar), or, for a draft, ✕ alone
 * (pageDrafts.ts). A page "새로 › 페이지" made is a draft until something
 * is put in it, and goes as it is left with nothing (draftPageLeaving.ts).
 */
export function PageBar(props: ComponentProps<typeof TopBar>) {
  const draft = usePageDraft(props.page?.id);
  useDraftPageLeaving(props.page, props.session);
  return draft && props.page && props.session
    ? <PageDraftBar page={props.page} session={props.session} onTrashChange={props.onTrashChange} />
    : <TopBar {...props} />;
}

/**
 * A draft's bar: 44px, a line under it, and at its end ✕ in a 32px grey
 * circle. ✕ goes back to the page open before (or home, with none), and an
 * untouched draft goes with it, not even to the trash (freshPages.ts); one
 * written in stays where it was made.
 */
function PageDraftBar({ page, session, onTrashChange }: {
  page: Page;
  session: Session;
  onTrashChange: ComponentProps<typeof TopBar>["onTrashChange"];
}) {
  const { t } = useTranslation("common");
  const barRef = useRef<HTMLDivElement>(null);
  const reach = useHistoryReach();
  // The page under the bar is what the draft's words are read from as ✕ goes.
  useEffect(() => {
    const room = barRef.current?.parentElement;
    return room ? followFreshPageEdits(room, page.id) : undefined;
  }, [page.id]);
  // An untouched draft leaves no step behind it either: the step it stood on
  // goes back to where it came from, or home in its place.
  const close = () => {
    const from = endPageDraft(page.id), goes = freshPageGoes(page);
    // A draft this tab made goes on the server as it is left (draftPageLeaving.ts).
    if (isFreshPage(page.id) && onTrashChange && !isDraftMadeHere(page.id)) {
      void leaveFreshPage(session, page, (made) => asPartOfStep(() => onTrashChange(made, true, new AbortController().signal))).catch(() => undefined);
    }
    if (reach.back) {
      if (goes && from) backOverGoneStep(from); else window.history.back();
    } else if (goes) replaceRoute(PAGES_PATH);
    else pushRoute(PAGES_PATH);
  };
  return (
    <div ref={barRef} className={styles.bar} data-page-draft-bar>
      <button type="button" className={styles.close} aria-label={t("actions.close")} title={t("actions.close")} onClick={close}>
        <X aria-hidden="true" />
      </button>
    </div>
  );
}

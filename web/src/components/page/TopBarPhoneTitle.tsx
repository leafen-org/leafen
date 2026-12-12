import { useLayoutEffect, useState, type RefObject } from "react";
import { usePageNames } from "@/lib/pageNames";
import type { Page } from "@/types";
import styles from "./TopBarPhoneTitle.module.css";

/** The page a phone's bar names, and the pages its parent is found among. */
export type PhoneTitlePage = { page: Page; pages: readonly Page[] };

/** The class of a phone bar's path box, whose look follows its `data-phone-title` ("top" or "away"). */
export const phonePathClass = styles.path;

/**
 * Whether the page's own title has gone up under a phone's bar. At the
 * page's top the title stands right under the bar, so the bar names nothing
 * and keeps only its buttons; once the title has scrolled up out of sight
 * the bar takes over naming the page. Read from the page's scroller beside
 * the bar (its title editor — a page's or a database row's — or the scroll
 * alone while the title is not drawn yet), once a frame while it scrolls.
 * The bar is marked at the page's top as well (markPhoneBarTop).
 */
export function usePhoneTitleAway(on: boolean, path: RefObject<HTMLElement | null>, pageId: string | undefined) {
  const [away, setAway] = useState(false);
  useLayoutEffect(() => {
    if (!on) return undefined;
    const bar = path.current?.closest<HTMLElement>("[data-topbar-bar]");
    const scroller = bar?.parentElement?.querySelector<HTMLElement>(":scope > [data-page-scroll]") ?? null;
    if (!bar || !scroller) return undefined;
    let frame = 0;
    const measure = () => {
      frame = 0;
      const title = scroller.querySelector<HTMLElement>("[data-page-title-editor], [data-row-page-title]");
      setAway(title ? title.getBoundingClientRect().bottom <= scroller.getBoundingClientRect().top : scroller.scrollTop > 0);
      markPhoneBarTop(bar, scroller);
    };
    const onScroll = () => { if (!frame) frame = window.requestAnimationFrame(measure); };
    measure();
    scroller.addEventListener("scroll", onScroll, { passive: true });
    return () => {
      scroller.removeEventListener("scroll", onScroll);
      if (frame) window.cancelAnimationFrame(frame);
      bar.removeAttribute(PHONE_BAR_TOP);
    };
  }, [on, path, pageId]);
  return on && away;
}

/**
 * A phone's bar over a page at its top is marked so (`data-phone-top`): the
 * bar and the page read as one there, and the hairline under the bar shows
 * only once the page has scrolled under it (TopBarChrome.module.css, a row
 * page's in DatabaseRowProperties.module.css).
 */
const PHONE_BAR_TOP = "data-phone-top";

function markPhoneBarTop(bar: HTMLElement, scroller: HTMLElement) {
  bar.toggleAttribute(PHONE_BAR_TOP, scroller.scrollTop <= 0);
}

/**
 * The same mark on any other bar on a phone with a page's scroller beside it
 * — a database row opened as its own page — given as the ref of the ☰ the
 * bar starts with (TopBarSidebarToggle): it follows that scroller, once a
 * frame while it scrolls.
 */
export function phoneBarTopRef(inBar: HTMLElement | null) {
  const bar = inBar?.closest<HTMLElement>("[data-topbar-bar]");
  const scroller = bar?.parentElement?.querySelector<HTMLElement>(":scope > [data-page-scroll]");
  if (!bar || !scroller) return undefined;
  let frame = 0;
  const onScroll = () => {
    if (!frame) frame = window.requestAnimationFrame(() => { frame = 0; markPhoneBarTop(bar, scroller); });
  };
  markPhoneBarTop(bar, scroller);
  scroller.addEventListener("scroll", onScroll, { passive: true });
  return () => {
    scroller.removeEventListener("scroll", onScroll);
    if (frame) window.cancelAnimationFrame(frame);
    bar.removeAttribute(PHONE_BAR_TOP);
  };
}

/** The second line under the page's name on a phone's bar: the page it sits under, where that is one of the reader's pages. */
export function PhoneParentLine({ page, pages }: PhoneTitlePage) {
  const pageNames = usePageNames();
  const parent = page.parentId ? pages.find(({ id }) => id === page.parentId) : undefined;
  if (!parent) return null;
  return <span className={styles.parent} data-topbar-phone-parent>{pageNames.title(parent)}</span>;
}

// Less room than this from its database's top to the window's foot, the panel
// opened by the pointer first scrolls that top to the top of the page's view.
const LOW_ROOM = 400;
// The height a database just made counts at as it is brought up: its
// first drawing's. Shorter views end the page. A calendar and a chart now
// draw their body after the panel opens and count nothing.
const FIRST_DRAWN = 180;
const DRAWN_LATER = '[data-view-type="calendar"], [data-view-type="chart"]';
// How long a database drawing more of itself is followed.
const FOLLOW_MS = 1000;

function scrollerOf(element: HTMLElement): HTMLElement | null {
  for (let at = element.parentElement; at; at = at.parentElement) {
    const { overflowY } = getComputedStyle(at);
    if ((overflowY === "auto" || overflowY === "scroll") && at.scrollHeight > at.clientHeight) return at;
  }
  return document.scrollingElement instanceof HTMLElement ? document.scrollingElement : null;
}

/**
 * Brings a database just made from "/" up as its start panel opens, when it
 * stands low in the window. Near the page's end it goes as far as the page
 * would go with the database at its first drawing's height and no further as
 * it grows: a long page's end leaves it 110 short of the end for a linked
 * view, 5 for a board, 34 for a table. A database still drawing itself (a
 * waiting view's empty table) is followed for its first second up to that
 * place, never leaving it low with the panel over it.
 * Returns what stops the following.
 */
export function bringNewDatabaseUp(host: HTMLElement): (() => void) | undefined {
  if (window.innerHeight - host.getBoundingClientRect().top >= LOW_ROOM) return undefined;
  const scroller = scrollerOf(host);
  if (!scroller) return undefined;
  const scrollerTop = scroller === document.scrollingElement ? 0 : scroller.getBoundingClientRect().top;
  const hostRect = host.getBoundingClientRect();
  const startAt = scroller.scrollTop + hostRect.top - scrollerTop
    - (parseFloat(getComputedStyle(host).scrollMarginTop) || 0) - (parseFloat(getComputedStyle(scroller).scrollPaddingTop) || 0);
  const counted = host.querySelector(DRAWN_LATER) ? 0 : Math.min(hostRect.height, FIRST_DRAWN);
  const endAt = scroller.scrollHeight - scroller.clientHeight - (hostRect.height - counted);
  const place = Math.max(scroller.scrollTop, Math.min(startAt, endAt));
  scroller.scrollTop = place;
  const grown = new ResizeObserver(() => { if (scroller.scrollTop < place) scroller.scrollTop = place; });
  grown.observe(host);
  const done = window.setTimeout(() => grown.disconnect(), FOLLOW_MS);
  return () => { window.clearTimeout(done); grown.disconnect(); };
}

/**
 * On a phone, a page just made scrolls its title up to where the options over
 * it stood (40px, the title just under the top bar and "아이콘 추가 · 커버
 * 추가 · 댓글 추가" scrolled away above it).
 */
export function scrollPastPageOptionsOnPhone(title: HTMLElement) {
  if (!title.closest('[data-phone="true"]')) return;
  const scroller = title.closest<HTMLElement>("[data-page-scroll]");
  const options = scroller?.querySelector<HTMLElement>("[data-page-header-controls]");
  if (!scroller || !options) return;
  scroller.scrollTop += title.getBoundingClientRect().top - options.getBoundingClientRect().top;
}

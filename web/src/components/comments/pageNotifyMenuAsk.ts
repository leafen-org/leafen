import { useEffect } from "react";

// A page's address with "#page-notifications" — the link under a notice
// mail's button ("이 페이지에 대한 알림 설정
// 업데이트") — opens the page's discussions with its "페이지 알림 설정" menu
// open (commentLinks.ts). The ask waits for the page's bell: one drawn
// already opens at once, else the one the discussions draw.

export const PAGE_NOTIFICATIONS_LINK = "#page-notifications";
const PAGE_NOTIFY_MENU_EVENT = "leafen:page-notify-menu";
let asked: string | null = null;

/** Asks the page's bell to open its menu. */
export function askPageNotifyMenu(pageId: string) {
  asked = pageId;
  window.dispatchEvent(new CustomEvent<string>(PAGE_NOTIFY_MENU_EVENT, { detail: pageId }));
}

function takeAsk(pageId: string) {
  if (asked !== pageId) return false;
  asked = null;
  return true;
}

/** Opens a page's bell's menu when its notification settings were asked for. */
export function usePageNotifyMenuAsk(pageId: string, open: () => void) {
  useEffect(() => {
    if (takeAsk(pageId)) open();
    const onAsk = (event: Event) => {
      if ((event as CustomEvent<string>).detail === pageId && takeAsk(pageId)) open();
    };
    window.addEventListener(PAGE_NOTIFY_MENU_EVENT, onAsk);
    return () => window.removeEventListener(PAGE_NOTIFY_MENU_EVENT, onAsk);
    // `open` is the bell's own setter, the same every time.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pageId]);
}

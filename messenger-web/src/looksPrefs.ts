// What 환경설정 › 접근성 changes on every screen at once, by classes on the
// page's root: links in messages underlined, and no animation — emoji's,
// reactions' and effects' — where the reader turned it off.
import { onPrefs, prefNow, useMyPref } from "./myPrefs";

/** Follows the reader's choices for as long as the page is open. */
export function followLooks() {
  const root = document.documentElement;
  const draw = () => {
    root.classList.toggle("m-underline-links", prefNow("underline_links") === "true");
    root.classList.toggle("m-still", prefNow("animations") === "false");
  };
  onPrefs(draw);
  draw();
}

/** 환경설정 › 메시지 및 미디어 › 테마: whether messages are drawn compact, with no pictures (looks.css). */
export const useCompact = () => useMyPref("message_theme") === "compact";

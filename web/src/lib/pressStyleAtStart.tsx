import { useRef } from "react";
import { flushSync } from "react-dom";
import { createRoot } from "react-dom/client";
import { usePress } from "react-aria/usePress";

// React Aria puts its pressables' style in the head the first time one is
// drawn, and a style put in restyles the whole page: on a long page that was
// its first block menu, drawn out of sight after the start (blockMenuRehearsal),
// 1.28 s of a 30,000-line page's reload at CPU ×1 (2026-12-07). One pressable
// drawn as the app starts, while the page is empty, puts it in then; React
// Aria finds it there after.
function Pressable() {
  const ref = useRef<HTMLSpanElement>(null);
  const { pressProps } = usePress({ ref });
  return <span ref={ref} {...pressProps} />;
}

/** Has React Aria put its pressables' style in now, out of the page, before anything is drawn. */
export function putPressStyleInAtStart() {
  const root = createRoot(document.createElement("div"));
  flushSync(() => root.render(<Pressable />));
  root.unmount();
}

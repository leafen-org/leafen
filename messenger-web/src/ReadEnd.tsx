// The end of a list read a page at a time (useRead): reading on as it comes
// into view, saying why when a page couldn't be read — in words of what the
// list is, each list naming its own, else plain ones —, with trying again.
import { useEffect, useRef } from "react";

import { ReadFailed } from "./FailedLine";
import type { Read } from "./useRead";
import type { Words } from "./words";

export function ReadEnd({ t, read, words }: { t: Words; read: Pick<Read<unknown>, "left" | "reading" | "why" | "next" | "again">; words?: string }) {
  const end = useRef<HTMLDivElement>(null);
  const next = useRef(read.next);
  next.current = read.next;
  useEffect(() => {
    if (!end.current) return;
    const seen = new IntersectionObserver((entries) => entries.some((one) => one.isIntersecting) && next.current(), { rootMargin: "400px" });
    seen.observe(end.current);
    return () => seen.disconnect();
    // A page that didn't fill the view is followed by the next.
  }, [read.left, read.reading]);
  if (read.why) return <ReadFailed t={t} why={read.why} words={words ?? t("readFailedAny")} onRetry={read.again} />;
  return read.left || read.reading ? <div ref={end} className="m-older" aria-busy="true" /> : null;
}

// What a service's page says once a window, a menu or another part over it or
// beside it couldn't be drawn and went alone (boxApart.tsx, whose boundaries
// come with it): a line at the foot of the page, with "Report issue"
// (reportIssue.tsx).
import { useEffect, useSyncExternalStore } from "react";
import { boxFaultRead, boxFaultSaid, followBoxFault } from "./boxApart";
import { boxFaultWords } from "./boxFaultWords";
import { ReportIssueLink, type ReportPart } from "./reportIssue";

export { afterBoxFault, Apart, Boxes } from "./boxApart";

/** How long the line stays, in ms: long enough to press what it offers. */
const saidFor = 10_000;

/** The line's words while it is said, for a page that has them said by another: one framed in it. */
export function useBoxFaultWords(): string | undefined {
  const now = useSyncExternalStore(followBoxFault, boxFaultSaid);
  return now ? boxFaultWords(now.closed) : undefined;
}

/** The line that says a box closed, or a part wasn't shown, since it couldn't be drawn; in the service's own toast (`className`). One for a page. */
export function BoxFaultSaid({ part, className }: { part: ReportPart; className: string }) {
  const now = useSyncExternalStore(followBoxFault, boxFaultSaid), words = useBoxFaultWords();
  useEffect(() => {
    if (!now) return;
    const timer = window.setTimeout(boxFaultRead, saidFor);
    return () => window.clearTimeout(timer);
  }, [now]);
  if (!now) return null;
  return (
    <div className={className} role="status" data-box-fault={now.closed ? "closed" : "hidden"}>
      <span>{words}</span>
      <span style={{ flex: "none", whiteSpace: "nowrap" }}><ReportIssueLink part={part} reference={now.reference} /></span>
    </div>
  );
}

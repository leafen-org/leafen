import type { ComponentType } from "react";
import { Apart } from "../../../shared-web/src/boxApart";

type Way = (closed?: null | false) => void;

/** What a window, a menu or a card is given to close it or to go back from it, by the names the pages give that; and what says there that nothing was chosen. */
const WAYS = [["onClose"], ["close"], ["onCancel"], ["onLeave"], ["leave"], ["onBack"], ["onExit", null], ["onFinish", null], ["onAnswer", null], ["onOpenChange", false]] as const;

/**
 * A window, a menu, a card or another part drawn over the page or beside it,
 * apart from the page (shared-web boxApart.tsx): one that can't be drawn is
 * closed as the person would have it closed, a toast says so
 * (components/BoxFaultToast.tsx), and the page under it stays, what was being
 * written there and the caret with it. One that opens what it draws by itself
 * — a button with its menu — is drawn anew, that closed. `pages`, much of a
 * page is in it: it closes nothing, and failing still as it is drawn anew,
 * the fault is the page's (components/ErrorBoundary.tsx) — but for a page
 * peeked at beside another, which closes. A question only an answer closes
 * (`required`) is never let go of either.
 *
 * No source calls this: the build puts it at each such part's definition,
 * so that none is missed and a new one is apart from its first day
 * (scripts/boxes-apart.mjs, which has the parts that are not and why).
 */
export function apart<Props extends object>(Box: ComponentType<Props>, pages = false): ComponentType<Props> {
  return function BoxApart(props: Props) {
    const given = props as Record<string, unknown>;
    const peeked = Boolean(given.peek) || (typeof given.mode === "string" && given.mode !== "full");
    const stays = pages ? !peeked : given.required === true && typeof given.onAnswer === "function";
    const way = stays ? undefined : WAYS.find(([name]) => typeof given[name] === "function");
    const onClose = way && (() => (given[way[0]] as Way)(way[1]));
    return <Apart onClose={onClose} own={!way || way[0] === "onOpenChange"} pages={stays}><Box {...props} /></Apart>;
  };
}

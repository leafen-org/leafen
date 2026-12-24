// What stands over a message of how it is: seen by the reader alone, pinned —
// by whom —, theirs to do, or kept for later. One at a time: a pin is
// everyone's, so it stays whatever the reader keeps of the message for
// themselves, and what is to do says more than that it is kept.
import type { ReactNode } from "react";

import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";

import * as I from "./icons";
import { broadcast } from "./liveBus";
import type { MessageActions, ShownMessage } from "./Message";
import { TodoDue } from "./TodoDue";
import type { Words } from "./words";

/** The marker, and how the message is lit for it; none, null. */
export function markerOf(o: {
  t: Words; language: string; message: ShownMessage; actions: MessageActions; names: Record<string, string>;
  // Among the pinned messages alone nothing is marked.
  pins: boolean;
}): { marker: ReactNode; lit: "m-highlight" | "m-saved" | "" } | null {
  const { t, message, actions } = o;
  if (message.ephemeral) return { marker: <div className="m-marker"><I.Eye size={13} /> {t("onlyYouSee")}</div>, lit: "" };
  if (message.pinnedBy && o.pins) {
    const name = <strong>{o.names[message.pinnedBy] ?? message.pinnedBy}</strong>;
    return {
      marker: <div className="m-marker m-marker-pin"><I.Pin size={13} filled /><span>{message.pinnedBy === actions.me ? t("pinnedByYou") : sentencePlaces({ name }, (at) => t("pinnedBy", at))}</span></div>,
      lit: "m-highlight",
    };
  }
  // Nor what the reader keeps of it: the card is what everyone pinned.
  if (!o.pins) return null;
  const todo = actions.todoAt?.(message.ts);
  if (todo) {
    return {
      marker: (
        <div className="m-marker m-marker-saved">
          <I.CheckCircle size={13} filled />
          <span>{todo.due ? <TodoDue t={t} language={o.language} due={todo.due} /> : t("todoNoDue")}{" "}
            · <button type="button" className="m-marker-link" onClick={actions.onOpenTodos}>{t("viewTodos")}</button></span>
        </div>
      ),
      lit: "m-saved",
    };
  }
  if (!message.saved) return null;
  return {
    marker: (
      <div className="m-marker m-marker-saved">
        <I.Bookmark size={13} filled />
        <span>{t("savedForLater")} · <button type="button" className="m-marker-link" onClick={() => broadcast({ type: "open_saved" })}>{t("viewSaved")}</button></span>
      </div>
    ),
    lit: "m-saved",
  };
}

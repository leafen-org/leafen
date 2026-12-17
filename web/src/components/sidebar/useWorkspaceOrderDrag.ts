import { useEffect, useMemo, useState } from "react";
import { api } from "@/api";
import { loadSession } from "@/lib/authSessionStore";
import { personValue, storePersonValue } from "@/lib/browserStorage";
import { keepOtherAccountWorkspaceOrder } from "@/lib/serverAccounts";
import { inWorkspaceOrder } from "@/lib/workspaceOrder";

const ORDER_KEY = "leafen:workspace-order";
const START_AFTER = 4;

function storedOrder(userId: string): string[] {
  try { return JSON.parse(personValue(ORDER_KEY, { userId }) ?? "[]") as string[]; } catch { return []; }
}

/**
 * The switcher's workspaces in the order each account dragged them to, which
 * follows the account to every device: kept with the account
 * (account_workspace_order.go) and on this device, which shows the active
 * account's at once while the account's is read. A row pressed and pulled
 * floats under the pointer while the others of its group step aside; pulled,
 * it doesn't open. A group's order is its own account's: a row moves only
 * among its group's rows (`data-workspace-order-of`), and the order is kept
 * for that account alone — the active one's here, another account's on this
 * server with that account's own sign-in (serverAccounts.ts), which shows it
 * in its group at once. A group whose account has no sign-in here to keep it
 * with, another server's, has no rows to pull.
 */
export function useWorkspaceOrderDrag<T extends { id: string }>(userId: string, items: readonly T[]) {
  const [order, setOrder] = useState(() => storedOrder(userId));
  useEffect(() => {
    const session = loadSession();
    if (!session || session.user.id !== userId) return undefined;
    const reading = new AbortController();
    void api.readWorkspaceOrder(session, reading.signal).then(({ workspaceIds }) => {
      if (reading.signal.aborted || !workspaceIds.length) return;
      setOrder(workspaceIds);
      storePersonValue(ORDER_KEY, JSON.stringify(workspaceIds), { userId });
    }).catch(() => undefined);
    return () => reading.abort();
  }, [userId]);
  const ordered = useMemo(() => inWorkspaceOrder(items, order), [items, order]);
  useEffect(() => {
    const down = (start: PointerEvent) => {
      const pressed = start.target instanceof Element ? start.target.closest<HTMLElement>("[data-workspace-order-row]") : null;
      if (!pressed || start.button !== 0 || !start.isPrimary) return;
      const owner = pressed.dataset.workspaceOrderOf ?? "";
      if (!owner) return;
      const rows = [...(pressed.parentElement?.querySelectorAll<HTMLElement>(":scope > [data-workspace-order-row]") ?? [])]
        .filter((row) => row.dataset.workspaceOrderOf === owner);
      const from = rows.indexOf(pressed), step = pressed.offsetHeight;
      let to = from, dragging = false;
      const clear = () => rows.forEach((row) => {
        row.style.transform = ""; row.style.transition = ""; row.style.zIndex = "";
        row.removeAttribute("data-dragging");
      });
      const move = (event: PointerEvent) => {
        const moved = event.clientY - start.clientY;
        if (!dragging) {
          if (Math.abs(moved) < START_AFTER) return;
          // It is no press any more: the row won't open as it is let go.
          pressed.dispatchEvent(new PointerEvent("pointercancel", { bubbles: true, pointerId: start.pointerId }));
          dragging = true;
          pressed.setAttribute("data-dragging", "true");
          pressed.style.zIndex = "2";
        }
        to = Math.max(0, Math.min(rows.length - 1, from + Math.round(moved / step)));
        pressed.style.transform = `translateY(${moved}px)`;
        rows.forEach((row, index) => {
          if (row === pressed) return;
          row.style.transition = "transform 120ms ease";
          row.style.transform = index > from && index <= to ? `translateY(${-step}px)` : index < from && index >= to ? `translateY(${step}px)` : "";
        });
      };
      const up = (event: PointerEvent) => {
        // The cancel sent above to end the press isn't this drag's end.
        if (event.type === "pointercancel" && !dragging && !event.isTrusted) return;
        window.removeEventListener("pointermove", move);
        window.removeEventListener("pointerup", up, true);
        window.removeEventListener("pointercancel", up);
        clear();
        if (!dragging) return;
        event.stopPropagation();
        // The click that ends the pull isn't a choice of the row.
        const swallow = (click: Event) => { click.preventDefault(); click.stopPropagation(); };
        window.addEventListener("click", swallow, { capture: true, once: true });
        window.setTimeout(() => window.removeEventListener("click", swallow, { capture: true }), 200);
        if (to === from) return;
        const ids = rows.map((row) => row.dataset.workspaceOrderRow ?? "");
        ids.splice(to, 0, ...ids.splice(from, 1));
        storePersonValue(ORDER_KEY, JSON.stringify(ids), { userId: owner });
        if (owner !== userId) {
          keepOtherAccountWorkspaceOrder(owner, ids);
          return;
        }
        setOrder(ids);
        const session = loadSession();
        if (session?.user.id === owner) void api.saveWorkspaceOrder(session, ids).catch(() => undefined);
      };
      window.addEventListener("pointermove", move);
      window.addEventListener("pointerup", up, true);
      window.addEventListener("pointercancel", up);
    };
    document.addEventListener("pointerdown", down, true);
    return () => document.removeEventListener("pointerdown", down, true);
  }, [userId]);
  return ordered;
}

import type { GraphOperation } from "@/contentGraph";
import { i18next } from "@/i18n";
import { errorField } from "@/lib/errorField";
import { appToastStack } from "@/lib/productToast";

// A change of a page that takes a page inside it — its line deleted, cut or
// turned — is refused whole for one the person may not edit
// (internal/app/child_page_change_refusal.go), and said in one line: that
// they may not edit it. The notice that it went to the trash, said at the
// press before the server answered, goes as that comes: nothing went.

/** Why blocks stay that hold a page the person can't edit: its own line alone, or one among them. */
export function pageKeptWords(alone: boolean): string {
  return i18next.t(alone ? "rowMenu:dimmed.editPage" : "rowMenu:dimmed.editSomePage");
}

/** pageKeptWords for a change of `pageId` the server refused for a page inside it; "" for any other refusal. */
export function pageInsideRefusalWords(error: unknown, pageId: string, operations: readonly GraphOperation[] = []): string {
  const inside = errorField(error, "targetId");
  if (errorField(error, "code") !== "LEAFEN_PERMISSION_DENIED" || typeof inside !== "string" || !inside || !pageId || inside === pageId) return "";
  return pageKeptWords(operations.length === 1);
}

// The pages the notice shown now says went to the trash.
let told: ReadonlySet<string> = new Set();

/** The pages a notice says went to the trash (announcePagesTrashed). */
export function pagesToldTrashed(pageIds: readonly string[]) {
  told = new Set(pageIds);
}

/** Takes that notice back when the change that would have sent one of them there was refused. */
export function takeBackPagesTold(operations: readonly GraphOperation[] = []) {
  if (!operations.some((operation) => operation.kind === "deleteBlock" && told.has(operation.deletion.blockId))) return;
  told = new Set();
  appToastStack()?.dismissMessage(i18next.t("rowMenu:toast.movedToTrash"));
}

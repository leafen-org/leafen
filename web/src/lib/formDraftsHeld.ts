import { errorField } from "./errorField";
import type { RefusedFormDraft } from "./formDraftsRefused";
import type { NativeGraphMutationOutbox } from "./nativePageMutationBrowser";
import type { TypedDraft } from "./typedDrafts";

// A form that can't be sent is held for its builder (formDraftsRefused.ts),
// heard of here, before a database's screens are loaded: one a tab gone left
// on this device, and one the server refuses once it went. The builders on
// the screen are known here too, for what says a form was refused.

/** A builder on the screen: taking a form held for it unless it holds changes of its own, and whether it does. */
export type FormBuilderOn = { take(held: RefusedFormDraft): boolean; holds(): boolean };

/** The builders on the screen, by view. */
export const formBuildersOn = new Map<string, Set<FormBuilderOn>>();

/** Whether a builder on the screen holds changes of a view's form the server doesn't have. */
export function formBuilderHolds(viewId: string): boolean {
  return [...formBuildersOn.get(viewId) ?? []].some((builder) => builder.holds());
}

/** Holds a form a tab gone left unsent, for the account. */
export async function holdFormDraftLeft(userId: string, draft: TypedDraft) {
  (await import("./formDraftsRefused")).holdFormDraftLeft(userId, draft);
}

/** Holds each form the server refuses after it waited for it; returns what stops it. */
export function holdRefusedForms(outbox: Pick<NativeGraphMutationOutbox, "subscribeGraphLane">): () => void {
  return outbox.subscribeGraphLane((event) => {
    if (event.kind !== "rejected" || event.settings || !errorField(event.written, "formSave")) return;
    const { error, pageId, written } = event;
    void import("./formDraftsRefused").then(({ holdRefusedForm }) => holdRefusedForm(pageId, errorField(written, "formSave"), error)).catch(() => undefined);
  });
}

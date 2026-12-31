import type { GraphView } from "@/contentGraph";
import type { FormConfigureRequest, FormSubmitterAccess } from "@/formWire.generated";
import type { FormAudience, FormViewConfig } from "./types";

/** What a form's builder changes and saves whole: the form, who may answer it and what they see after. */
export type FormDraft = { form: FormViewConfig; audience: FormAudience; submitterAccess: FormSubmitterAccess };

/**
 * A form as its builder saves it, whole, as the form route takes it, but for
 * its page and the change's ID, which are the kept change's own
 * (lib/formSaveKept.ts). `overSent`, said to no server: it was made as one
 * before it had no answer yet, so what the form holds by then may be that
 * one's words, the start of these (lib/formWordsOver.ts).
 */
export type NativeFormSave = Omit<FormConfigureRequest, "action" | "mutationId" | "pageId"> & { overSent?: true };

const recordOf = (value: unknown) => (value && typeof value === "object" && !Array.isArray(value) ? value as Record<string, unknown> : null);

/** A form's saving as the outbox keeps it, read back; throws for one that is none. */
export function formSaveOf(value: unknown): NativeFormSave {
  const kept = recordOf(value);
  if (!kept || !recordOf(kept.form) || [kept.viewId, kept.dataSourceId, kept.audience].some((part) => typeof part !== "string" || !part)) {
    throw new RangeError("Form save is not one form's.");
  }
  return kept as unknown as NativeFormSave;
}

/** A view taking the form another drawing of it shows, all else of it as it stands. */
export function viewTakingForm(view: GraphView, { config: { leafenForm, leafenFormAudience, leafenFormSubmitterAccess } }: Pick<GraphView, "config">): GraphView {
  const { leafenForm: _form, leafenFormAudience: _audience, leafenFormSubmitterAccess: _access, ...rest } = view.config;
  return { ...view, config: { ...rest, ...(leafenForm === undefined ? {} : { leafenForm }), ...(leafenFormAudience === undefined ? {} : { leafenFormAudience }),
    ...(leafenFormSubmitterAccess === undefined ? {} : { leafenFormSubmitterAccess }) } };
}

/** A form's view showing what the form is saved as: its questions, who may answer and what they see after, all else of it as it is. */
export function viewWithForm(view: GraphView, { form, audience, submitterAccess }: Pick<NativeFormSave, "form" | "audience" | "submitterAccess">): GraphView {
  return { ...view, config: { ...view.config, leafenForm: form, leafenFormAudience: audience,
    ...(submitterAccess ? { leafenFormSubmitterAccess: submitterAccess } : {}) } };
}

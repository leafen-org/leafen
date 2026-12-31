import { errorField } from "./errorField";
import { formBuildersOn, type FormBuilderOn } from "./formDraftsHeld";
import { formSaveOf, type FormDraft, type NativeFormSave } from "./formSaveEntry";
import { newId } from "./ids";
import { productErrorMessage, productLockRefusalReason } from "./productErrorPresentation";
import { formRecord, typedDraftsKept } from "./typedDraftSender";
import { openTypedDrafts, type TypedDraft } from "./typedDrafts";

// What the server refused of a form as its builder went, or once it was sent
// after waiting for the server, or what the builder couldn't send (a question
// its audience can't answer): no change waits for the server then, so the
// form changed stays here, for the account it was changed in, and its builder
// goes on from it, as it opens or at once on the screen. It is kept on this
// device too, to wait for its builder when Leafen opens again after the tab
// is reloaded or closed (typedDraftSender.ts recoverTypedDrafts). Sent again
// as it opened, the server refused it once more, and it was gone with that.

/** A form as changed, the form its changes were made on, when known (formSaveBase.ts), and why the server refused it, if it did. */
export type RefusedFormDraft = { draft: FormDraft; read: FormDraft | undefined; why: string };

type FormPlace = Pick<NativeFormSave, "viewId" | "dataSourceId"> & { pageId: string };

const noAccount = {};
// Each with the turn it was kept on this device at.
const refused = new WeakMap<object, Map<string, { held: RefusedFormDraft; turn: number }>>();
const ofAccount = (account: object = typedDraftsKept() ?? noAccount) => refused.get(account) ?? refused.set(account, new Map()).get(account)!;

/** A view's builder came on the screen, given what is held for it from then on; returns its leaving. */
export function formBuilderDrawn(viewId: string, builder: FormBuilderOn): () => void {
  const builders = formBuildersOn.get(viewId) ?? formBuildersOn.set(viewId, new Set()).get(viewId)!;
  builders.add(builder);
  return () => {
    builders.delete(builder);
    if (!builders.size) formBuildersOn.delete(viewId);
  };
}

/** A form's changes as its builder sends them, made on `base`: words another wrote since are put together with these (formWordsOver.ts). */
export const formSaveFrom = ({ dataSourceId, viewId }: Omit<FormPlace, "pageId">, { form, audience, submitterAccess }: FormDraft, base: FormDraft | undefined,
  overSent = false): NativeFormSave => (
  { dataSourceId, viewId, form, audience, submitterAccess, ...(base ? { base: { ...base, joinsWords: true } } : {}), ...(overSent ? { overSent: true } : {}) });

// To the builder on the screen, when one is: it holds them now, or changes of its own.
function givenToBuilder(viewId: string, held: RefusedFormDraft) {
  const builders = formBuildersOn.get(viewId);
  if (builders) [...builders].some((builder) => builder.take(held));
  return Boolean(builders);
}

/** Keeps a form's refused changes for its builder to open with, or gives them to the one on the screen. */
export function keepRefusedFormDraft(place: FormPlace, held: RefusedFormDraft) {
  if (givenToBuilder(place.viewId, held)) return;
  const turn = typedDraftsKept()?.keep({ recordKey: formRecord(place.viewId), kind: "form", hostPageId: place.pageId, mutationId: newId(),
    formSave: formSaveFrom(place, held.draft, held.read), refused: held.why });
  ofAccount().set(place.viewId, { held, turn: turn ?? 0 });
}

/** A form's refused changes, which its builder opens with. */
export function refusedFormDraft(viewId: string): RefusedFormDraft | undefined {
  return ofAccount().get(viewId)?.held;
}

/** Lets them go: the builder on the screen holds them. */
export function dropRefusedFormDraft(viewId: string) {
  ofAccount().delete(viewId);
}

/** The server took a later saving of the form, with what was changed before it: what is held of it goes, on this device too. */
export function formSaveTaken(viewId: string) {
  const before = ofAccount().get(viewId);
  if (!before) return;
  dropRefusedFormDraft(viewId);
  void typedDraftsKept()?.settle(formRecord(viewId), before.turn).catch(() => undefined);
}

function refusedDraftOf({ form, audience, submitterAccess = "none", base }: NativeFormSave, why: string): RefusedFormDraft {
  return { draft: { form, audience, submitterAccess }, why,
    read: base && { form: base.form, audience: base.audience ?? audience, submitterAccess: base.submitterAccess ?? submitterAccess } };
}

/** A form a tab gone left as one that can't be sent, which this tab keeps on this device now (recoverTypedDrafts); read as Leafen opens, before this tab's account is told (`userId`). */
export function holdFormDraftLeft(userId: string, { formSave, refused: why = "" }: TypedDraft) {
  if (!formSave) return;
  const held = refusedDraftOf(formSaveOf(formSave), why);
  if (!givenToBuilder(formSave.viewId, held)) ofAccount(openTypedDrafts(userId)).set(formSave.viewId, { held, turn: Infinity });
}

// Refused because the person may not change the page, or it is gone: nothing the builder could change lets it in.
const REFUSED_FOR_THE_PAGE: readonly unknown[] = [401, 403, 404, 410];

/** A form the server refused after it waited for it, unless it is its page that takes no change: a lock's refusal says it, to copy (refusedEditsNotice.ts). */
export function holdRefusedForm(pageId: string, formSave: unknown, error: unknown) {
  if (REFUSED_FOR_THE_PAGE.includes(errorField(error, "status")) || productLockRefusalReason(error)) return;
  const save = formSaveOf(formSave);
  keepRefusedFormDraft({ ...save, pageId }, refusedDraftOf(save, productErrorMessage(error, "publicForm.configurationWrite")));
}

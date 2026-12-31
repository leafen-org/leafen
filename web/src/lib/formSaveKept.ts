import { api } from "@/api";
import { formErrorCodes, type FormConfigureRequest, type FormConfigureResponse } from "@/formWire.generated";
import type { Session } from "@/types";
import { contentGraphOutboxOf } from "./contentGraphSend";
import { formSaveTaken } from "./formDraftsRefused";
import { formWordsOver } from "./formWordsOver";
import { newId } from "./ids";
import type { NativeFormSave } from "./formSaveEntry";
import { keptChangeRoutes } from "./keptChangeRoutes";
import { whenKeptChangeWent } from "./keptChangeWent";
import { pageLeaving } from "./pageLeaving";
import { errorField } from "@/lib/errorField";

// A form as its builder saves it goes to the server this one way, as a row's
// values written by its page's route do (rowValuesKept.ts): kept in the outbox
// as a change of the page holding the form's view, behind the changes kept
// before it — the making of the properties its questions ask — and sent by the
// form route in turn. Whether a send that failed waits for the server or was
// refused is the outbox's one rule (graphWriteWaitsForServer). Sent straight
// from the window, what was changed while the server was out of reach was on
// the screen alone, and went with it.

/**
 * Saves a form, kept in the outbox as it is called: settles with the server's
 * answer, null when the server took it but the form changed since. `onKept`
 * hears that it is kept for a server out of reach, or behind changes the
 * server hadn't taken yet, and that its answer waits for the server
 * (whenKeptChangeWent). Refused, it throws, and it is gone. Without an outbox
 * it goes at once.
 */
export async function sendFormSave(session: Session, input: Omit<FormConfigureRequest, "action">, onKept?: () => void): Promise<FormConfigureResponse | null> {
  const { mutationId, pageId, ...formSave } = input, outbox = contentGraphOutboxOf(session);
  if (!outbox) return sendKeptFormSave(session, { mutationId, pageId, formSave });
  const delivery = await outbox.admitAndSendGraph({ mutationId, operations: [], pageId, formSave });
  if (delivery.state === "committed") return delivery.result as FormConfigureResponse | null;
  if (delivery.state === "kept") onKept?.();
  const answer = await whenKeptChangeWent(outbox, pageId, mutationId).catch((refused: unknown) => {
    throw errorField(refused, "cause") ?? refused;
  }) as FormConfigureResponse | null | undefined;
  formSaveTaken(formSave.viewId);
  return answer ?? null;
}

/** The form as it stands: asked for by saving it as it is, which writes nothing on its page (form_save_unchanged.go). */
async function formHeld(session: Session, pageId: string, { overSent: _overSent, ...save }: NativeFormSave, signal?: AbortSignal) {
  const { audience, submitterAccess, form } = save;
  return (await api.configureForm(session, { ...save, pageId, mutationId: newId(), base: { audience, submitterAccess, form } }, signal)).form;
}

// How many times a form met changed between the server's read of it and its write is sent again.
const FORM_CHANGED_TRIES = 3;

/**
 * Sends a form's kept saving by the form route (the outbox's route for it),
 * under the kept change's ID. The server writes it over the view as it reads
 * it, and refuses one that kept changing between its read and its write: it
 * goes again, and one whose words another wrote in since goes again with both
 * ones' (formWordsOver.ts). One it took already it answers as taken, whatever the form
 * became since (form_save_known.go); taken by a server of an earlier release,
 * known by the view it made, it comes as another change under the same ID: the
 * server has it, with nothing to answer.
 */
export async function sendKeptFormSave(session: Session, { mutationId, pageId, formSave }: { mutationId: string; pageId: string; formSave: NativeFormSave },
  signal?: AbortSignal): Promise<FormConfigureResponse | null> {
  let going = formSave;
  for (let tries = 1; ; tries += 1) {
    try {
      const { overSent: _overSent, ...save } = going;
      const taken = await api.configureForm(session, { ...save, mutationId, pageId }, signal);
      formSaveTaken(formSave.viewId);
      return taken;
    } catch (error) {
      const code = errorField(error, "code");
      if (code === formErrorCodes.mutationIdReused) return null;
      const reworded = code === formErrorCodes.wordsChanged;
      if (!reworded && code !== formErrorCodes.conflict || errorField(error, "status") !== 409 || tries >= FORM_CHANGED_TRIES || signal?.aborted || pageLeaving()) throw error;
      if (reworded) going = formWordsOver(going, await formHeld(session, pageId, going, signal));
    }
  }
}

// At hand for the outbox as the page goes (keptChangeRoutes.ts).
keptChangeRoutes.formSave = sendKeptFormSave;

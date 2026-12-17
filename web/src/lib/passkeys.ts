import { api } from "@/api";
import type { PasskeyLoginFinishInput, PasskeyRegistrationFinishInput } from "@/authWire.generated";
import { answerPasskeyPrompt, createPasskey } from "../../../shared-web/src/passkeyPrompt";
import { pkcePair } from "./appSignIn";

// The browser's own prompt is every app's, in the layer they share
// (shared-web/src/passkeyPrompt.ts); here is what the server and it say to
// each other as a passkey is added and as it logs in.
export {
  answerPasskeyPrompt, browserPasskeysAvailable, PasskeyDeviceUnsupported, PasskeyPromptCancelled, PasskeyPromptRefused,
  type PasskeyPromptEnd,
} from "../../../shared-web/src/passkeyPrompt";

export async function preparePasskeyRegistration(ticket: string, options: Record<string, unknown>, signal: AbortSignal): Promise<PasskeyRegistrationFinishInput> {
  return { ticket, credential: await createPasskey(options, signal) };
}

export async function preparePasskeyLogin(signal: AbortSignal, appReturn = "", appChallenge = ""): Promise<PasskeyLoginFinishInput> {
  const { verifier, challenge } = await pkcePair();
  const begun = await api.beginPasskeyLogin({ challenge, appReturn, appChallenge }, signal);
  const credential = await answerPasskeyPrompt(begun.options, signal);
  return { ticket: begun.ticket, credential, verifier };
}

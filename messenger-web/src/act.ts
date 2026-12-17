// A change asked of the server: its answer is always read. One refused — the
// line down, too many asked, a channel left — is put back where it showed
// already and said to the reader; nothing a person did seems done when it
// isn't. (The check scripts/check-answers.mjs keeps callMethod's answers from
// being dropped anywhere else.)
import { callMethod, type Answered, type Contracted, type SlackAnswer } from "./api";
import { broadcast } from "./liveBus";

/** Asks for a change; whether it went. Refused, it is put back and said. */
export async function act(method: string, args: Record<string, string> | FormData = {}, putBack?: () => void): Promise<boolean> {
  return (await acted(method, args, putBack)).ok;
}

/** The same, answering what the server said. */
export async function acted<Method extends keyof Contracted>(method: Method, args?: Record<string, string> | FormData, putBack?: () => void): Promise<Answered<Contracted[Method]>>;
export async function acted(method: string, args?: Record<string, string> | FormData, putBack?: () => void): Promise<SlackAnswer>;
export async function acted(method: string, args: Record<string, string> | FormData = {}, putBack?: () => void): Promise<SlackAnswer> {
  const answer = await callMethod(method, args);
  if (!answer.ok) {
    putBack?.();
    broadcast({ type: "refused", why: answer.error, detail: typeof answer.detail === "string" ? answer.detail : "" });
  }
  return answer;
}

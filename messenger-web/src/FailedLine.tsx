// What the box says when a message wasn't sent or scheduled — its words are
// back in the box to send again — and why, in the reader's words.
import { logFailure } from "@leafen/shared-web/failureLog";

import * as I from "./icons";
import { isWord, type Words } from "./words";

/** A read that failed where its messages would be: why, and trying again. */
export function ReadFailed({ t, why, words, onRetry }: { t: Words; why: string; words: string; onRetry: () => void }) {
  return (
    <div className="m-read-failed" role="alert">
      <span>
        <strong>{words}</strong> {whyWords(t, why)}
      </span>
      <button type="button" className="m-outline m-small" onClick={onRetry}>
        {t("tryAgain")}
      </button>
    </div>
  );
}

/** Why a call failed, said to the reader: a reason with words of its own
 * (why_…) in them. `detail` is the answer's own detail, where it names the
 * reason within (refusalWords). */
export function whyWords(t: Words, why: string, detail = ""): string {
  const words = refusalWords(t, why, detail);
  if (words) return words;
  // Any other is a program's words, in English: the log keeps its code, and
  // the reader is told only that it couldn't be done, in their language.
  logFailure("messenger", { code: why });
  return t("why_other");
}

/**
 * A refusal's words where it has words of its own, else "". A refusal that
 * carries another within its detail — "<step>: <reason> <what>", as a
 * workflow that can't be published names what keeps it — is said by that
 * reason first, so the reader learns what is left to do, not that something
 * went wrong.
 */
export function refusalWords(t: Words, why: string, detail = ""): string {
  // Too many requests, said by the server's answer or by its HTTP status.
  const code = why === "http_429" ? "ratelimited" : why;
  const within = /^[^:\s]*: ([a-z_]+)/.exec(detail)?.[1];
  for (const one of within ? [within, code] : [code]) {
    const word = `why_${one}`;
    if (isWord(word)) return t(word);
  }
  return "";
}

export function FailedLine({ t, why, onClose, edit, todo }: { t: Words; why: string; onClose: () => void; edit?: boolean; todo?: boolean }) {
  return (
    <div className="m-failed-line" role="alert">
      <I.Close size={14} />
      <span>
        <strong>{edit ? t("editFailed") : todo ? t("todoAddFailed") : t("sendFailed")}</strong> {whyWords(t, why)}
      </span>
      <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}>
        <I.Close size={14} />
      </button>
    </div>
  );
}

// An agent's code channel's state, marked: a small ring for one nothing goes on
// in, a turning one while its agent works, an exclamation where it waits on
// someone, a check once it is done, else its pull request's own mark — with
// its words over it, and beside a name as a small label.
import { markOf, type CodeMark, type CodeState } from "./codeStates";
import * as I from "./icons";
import type { Word, Words } from "./words";
import "./codeStates.css";

const MARKS: Record<CodeMark, { icon: typeof I.Idle; word: Word }> = {
  idle: { icon: I.Idle, word: "codeIdle" },
  working: { icon: I.Working, word: "codeWorking" },
  waiting: { icon: I.Attention, word: "codeWaiting" },
  done: { icon: I.CheckCircle, word: "codeDone" },
  open: { icon: I.PullRequest, word: "pr_open" },
  draft: { icon: I.DraftPullRequest, word: "pr_draft" },
  merged: { icon: I.Merged, word: "pr_merged" },
  shut: { icon: I.ClosedPullRequest, word: "pr_closed" },
  blocked: { icon: I.Attention, word: "pr_blocked" },
};

const isPullRequest = (mark: CodeMark) => MARKS[mark].word.startsWith("pr_");

/** The mark alone, its words read out and shown over it. */
export function CodeStateMark({ t, state, size = 16 }: { t: Words; state: CodeState; size?: number }) {
  const mark = markOf(state);
  const { icon: Icon, word } = MARKS[mark];
  return <span className={`m-code-mark m-code-${mark}`} title={t(word)}><Icon size={size} label={t(word)} /></span>;
}

/** The mark of a code channel's box: that it is archived, its pull request's, else that it is one. */
export function CodeBoxMark({ state, size = 20 }: { state?: CodeState; size?: number }) {
  const mark = state && markOf(state);
  const Icon = state?.archived ? I.Archive : mark && isPullRequest(mark) ? MARKS[mark].icon : I.Code;
  return <Icon size={size} />;
}

/** Its words as a label beside its name: nothing for one idle, or working — which the card's foot says. A list of
 * sessions says no pull request's (sessions). */
export function CodeStateLabel({ t, state, sessions }: { t: Words; state: CodeState; sessions?: boolean }) {
  const mark = markOf(state);
  if (state.archived) return <span className="m-code-label m-code-label-archived">{t("typeArchived")}</span>;
  if (mark === "idle" || mark === "working" || (sessions && isPullRequest(mark))) return null;
  return <span className={`m-code-label m-code-label-${mark}`}>{t(MARKS[mark].word)}</span>;
}

import { useCallback, useRef, useState } from "react";
import { whenPressEnds } from "@/lib/whenPressEnds";
import type { DbProperty, FormPublicProperty, FormViewConfig } from "@/lib/types";
import { invalidAnswers, unansweredRequiredQuestions, type FormAnswerProblem } from "./FormSurface";

type FormProperty = DbProperty | FormPublicProperty;

/**
 * What a form says is wrong under its questions, and when: nothing before
 * its first "보내기"; then, under each question, what that press found — a
 * required one unanswered, an answer not of its kind — and it stays there
 * while the question is answered, until the question is left (focus gone
 * out of it, or an answer picked). A question left at least once is checked
 * again with every change, its error coming back if it is emptied. Each
 * "보내기" looks again.
 * A question left by a press is left once that press is through
 * (whenPressEnds.ts): its error's line stands till then, so what is under it
 * takes the click.
 */
export function useShownFormProblems() {
  const [found, setFound] = useState<{ missing: readonly string[]; invalid: Readonly<Record<string, FormAnswerProblem>> } | null>(null);
  const [left, setLeft] = useState<ReadonlySet<string>>(() => new Set());
  const submitted = useCallback((missing: readonly string[], invalid: Readonly<Record<string, FormAnswerProblem>>) => setFound({ missing, invalid }), []);
  // Which filling of the form this is: one left as it was sent is no part of the next.
  const filling = useRef(0);
  const leave = useCallback((propertyId: string) => {
    const at = filling.current;
    whenPressEnds(() => {
      if (filling.current === at) setLeft((current) => current.has(propertyId) ? current : new Set(current).add(propertyId));
    });
  }, []);
  const reset = useCallback(() => { filling.current += 1; setFound(null); setLeft(new Set()); }, []);
  const shown = (form: FormViewConfig, properties: readonly FormProperty[], values: Record<string, unknown>) => {
    if (!found) return { missing: [] as string[], invalid: undefined };
    const missingNow = unansweredRequiredQuestions(form, properties, values);
    const invalidNow = invalidAnswers(form, properties, values);
    const missing = [...found.missing.filter((id) => !left.has(id)), ...missingNow.filter((id) => left.has(id))];
    const invalid: Record<string, FormAnswerProblem> = {};
    for (const [id, problem] of Object.entries(found.invalid)) if (!left.has(id)) invalid[id] = problem;
    for (const [id, problem] of Object.entries(invalidNow)) if (left.has(id)) invalid[id] = problem;
    return { missing, invalid };
  };
  return { submitted, leave, reset, shown };
}

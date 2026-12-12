import { useCallback, useState } from "react";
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
 */
export function useShownFormProblems() {
  const [found, setFound] = useState<{ missing: readonly string[]; invalid: Readonly<Record<string, FormAnswerProblem>> } | null>(null);
  const [left, setLeft] = useState<ReadonlySet<string>>(() => new Set());
  const submitted = useCallback((missing: readonly string[], invalid: Readonly<Record<string, FormAnswerProblem>>) => setFound({ missing, invalid }), []);
  const leave = useCallback((propertyId: string) => setLeft((current) => current.has(propertyId) ? current : new Set(current).add(propertyId)), []);
  const reset = useCallback(() => { setFound(null); setLeft(new Set()); }, []);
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

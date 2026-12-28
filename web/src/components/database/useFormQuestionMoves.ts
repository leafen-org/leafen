import { useEffect, useRef } from "react";
import { notePageHistoryStep, type NotedStep } from "@/components/editor/pageUndo";
import { formQuestionPlace, formQuestionTree, formTreeMoved, type FormQuestionMove, type FormQuestionNode } from "@/lib/formViewModel";
import { newId } from "@/lib/ids";
import type { FormViewConfig } from "@/lib/types";

/**
 * Moves a form's question, by its card or its options' menu, as one step of
 * its page's ⌘Z: taken back, the question goes back after the one it stood
 * after, whatever else of the form was changed since. The builder makes and
 * takes back the moves while it is drawn, and as it goes its steps leave the
 * history, which goes on to what was changed before them.
 */
export function useFormQuestionMoves(pageId: string, form: FormViewConfig, change: (update: (tree: FormQuestionNode[]) => FormQuestionNode[]) => void) {
  const latest = useRef({ pageId, form, change });
  useEffect(() => { latest.current = { pageId, form, change }; });
  const noted = useRef(new Set<NotedStep>());
  useEffect(() => () => {
    for (const step of noted.current) step.drop();
    noted.current.clear();
  }, []);
  return (id: string, to: FormQuestionMove) => {
    const { pageId, form } = latest.current, tree = formQuestionTree(form);
    const from = formQuestionPlace(tree, id), at = formQuestionPlace(formTreeMoved(tree, id, to), id);
    if (!from || !at || JSON.stringify(from) === JSON.stringify(at)) return;
    const move = (place: FormQuestionMove) => latest.current.change((current) => formTreeMoved(current, id, place));
    move(at);
    const step = notePageHistoryStep(pageId, `form-question-move:${newId()}`, async (forward) => { move(forward ? at : from); return true; });
    if (step) noted.current.add(step);
  };
}

import { Fragment, useId, type ReactNode } from "react";
import type { FormQuestionNode } from "@/lib/formViewModel";
import { useDragReorder } from "@/lib/useDragReorder";
import styles from "./FormQuestionLevel.module.css";

/**
 * The questions of one level in the builder — the form's own, or a condition
 * group's — each with the groups under it. A question's card dragged by
 * anywhere but its name, its words and its answer's field (PICKS_LETTERS)
 * moves it, its groups with it, among the questions of its level: it stays
 * faint where it was, a see-through copy goes with the pointer, and a line in
 * the middle of the 24px between two questions shows where it would land. Held
 * at the window's edge till the form has scrolled to its head or its foot, it
 * lands first or last, however far the pointer is from them by then.
 */
export function FormQuestionLevel({ nodes, whole = false, moves, onPlace, before, card, groups }: {
  nodes: readonly FormQuestionNode[];
  /** The form's own questions, which nothing but its head and its foot is around. */
  whole?: boolean;
  /** Whether this question's card may be dragged; the rest only make room. */
  moves(node: FormQuestionNode): boolean;
  onPlace(id: string, beside: string, side: "before" | "after"): void;
  /** What stands in the gap before a question. */
  before?(index: number): ReactNode;
  card(node: FormQuestionNode, index: number): ReactNode;
  groups(node: FormQuestionNode): ReactNode;
}) {
  const reorder = useDragReorder(`form-questions:${useId()}`, onPlace, { band: true, reach: whole ? Infinity : undefined,
    next: (source) => nodes[nodes.findIndex(({ question }) => question.id === source) + 1]?.question.id });
  return nodes.map((node, index) => {
    const { id } = node.question;
    return (
      <Fragment key={id}>
        {before?.(index)}
        <div className={styles.question} {...reorder.row(id, undefined, nodes.length > 1 && moves(node))}>
          <div className={styles.card} {...reorder.grip(id)}>{card(node, index)}</div>
          {groups(node)}
        </div>
      </Fragment>
    );
  });
}

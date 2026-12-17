import styles from "./FormQuestionCard.module.css";

// What every card of a form's questions in the builder has (FormQuestionCard,
// FormQuestionWithoutProperty).

/** A row's own mark in "질문 옵션", one line drawn. */
export function MarkOf({ d }: { d: string }) {
  return <svg viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="1.25" strokeLinecap="round" aria-hidden="true"><path d={d} /></svg>;
}

export const REQUIRED_MARK = "M10 3.5v13M4.4 6.75l11.2 6.5M15.6 6.75 4.4 13.25";

/**
 * Whether a press on a question's card opens its options. A press while they
 * are open only closes them, the layer taking it; one in the options
 * themselves is not on the card.
 */
export function pressOpensOptions(target: EventTarget | null, card: HTMLElement | null) {
  if (!(target instanceof Element) || !card?.contains(target)) return false;
  // Up to the card only: the builder sits in the page's editable body.
  const typedIn = `input, textarea, button, select, a, [contenteditable="true"], .${styles.questionTitleField}`;
  for (let node: Element | null = target; node && node !== card; node = node.parentElement) {
    if (node.matches(typedIn)) return false;
  }
  return true;
}

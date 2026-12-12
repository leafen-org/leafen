import styles from "./AutomationStepMark.module.css";

/**
 * An earlier step's mark: its place in a round of the words' color, the
 * number in the ground's: 16px with a 12px number in a list's 20px mark box,
 * 12px with a 9px number and 4px before the words on a chip. A formula's name
 * for the page that step adds wears it as its mark (PropertyTypeIcon's step
 * marks).
 */
export function AutomationStepMark({ step, chip = false }: { step: number; chip?: boolean }) {
  return <span className={styles.mark} data-chip={chip || undefined} aria-hidden="true">{step}</span>;
}

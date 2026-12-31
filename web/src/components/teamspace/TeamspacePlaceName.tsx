import { LockIcon } from "@/icons/leafen";
import { ownWords } from "@/lib/textDirection";
import styles from "./TeamspacePlaceName.module.css";

/** A private teamspace's lock, after its name: its small 16 lock, in the sidebar and wherever a teamspace is chosen. */
export function TeamspaceLock() {
  return <LockIcon size="small" aria-hidden="true" className={styles.lock} data-teamspace-private="true" />;
}

/**
 * A teamspace's name where something goes to it — a move's lists, a phone's
 * too, "추가 대상", where an import goes — with a private one's lock 4 after
 * it, kept whole as the name gives way: what goes there is out of everyone's
 * sight but those invited, which nothing else says before it goes.
 */
export function TeamspacePlaceName({ name, isPrivate = false }: { name: string; isPrivate?: boolean }) {
  if (!isPrivate) return <span {...ownWords()}>{name}</span>;
  return <span className={styles.line}><span className={styles.name} {...ownWords()}>{name}</span><TeamspaceLock /></span>;
}

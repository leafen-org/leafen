import { Fragment, type ReactNode } from "react";
import { appReadsFromRight, ownWords } from "@/lib/textDirection";
import styles from "./LinePieces.module.css";

const DOT = " · ";

/**
 * What a line that is cut when it is too long says, piece by piece: a person's email, then what else there is to say of them;
 * a name, then its email. Read from the left it is one run of text, cut at its end. Read from the right such a run is cut at
 * the left, which is where an email and an English name start ("…tan8g@example.test"). There each piece stands in a box of its
 * own, laid from the right, read its own way and cut at its own end, and the pieces after it give way first, as they do from
 * the left. The boxes say they are laid from the right: a bdi that doesn't reads its own words for it, and here all of those are
 * in boxes of their own. A line that is an email alone takes ownWords("ltr").
 */
export function LinePieces({ pieces }: { pieces: readonly ReactNode[] }) {
  const said = pieces.filter((piece) => piece !== "" && piece !== null && piece !== undefined && piece !== false);
  if (!appReadsFromRight()) return said.map((piece, at) => <Fragment key={at}>{at ? DOT : null}{piece}</Fragment>);
  const from = (at: number): ReactNode => <>
    <bdi className={styles.piece} {...ownWords()}>{said[at]}</bdi>
    {at + 1 < said.length ? <bdi className={styles.rest} dir="rtl"><bdi className={styles.dot}>{DOT}</bdi>{from(at + 1)}</bdi> : null}
  </>;
  return said.length ? <bdi className={styles.line} dir="rtl">{from(0)}</bdi> : null;
}

/** A choice's name in a list, and on the control that says the one chosen (`shown`): by its pieces where it has them. */
export const choiceLabel = (choice: { label: string; pieces?: readonly string[] } | undefined, shown = choice?.label ?? ""): ReactNode => (
  choice?.pieces && shown === choice.label ? <LinePieces pieces={choice.pieces} /> : shown);

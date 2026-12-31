import type { LeftOut } from "@/bringInWire.generated";
import { quoted } from "@/lib/sentenceGap";
import { ownWords } from "@/lib/textDirection";
import { useAskedWords } from "@/lib/useAskedWords";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { askedPieces } from "../../../../shared-web/src/askedWords";
import styles from "./BringIn.module.css";

/** What didn't come in, or stays where it was undone: each by its name, or how many, and why. `children` are lines before them. */
export function LeftOutList({ items, children }: { items: readonly LeftOut[]; children?: ReactNode }) {
  const { t } = useTranslation("bringIn");
  const words = useAskedWords();
  const why = (item: LeftOut) => askedPieces(item.why, words)?.map((piece, at) => typeof piece === "string" ? piece : <bdi key={at}>{piece.name}</bdi>);
  return (
    <ul className={styles.leftOut}>
      {children}
      {items.map((item, at) => (
        <li key={at}><span>{item.name ? <strong {...ownWords()}>{quoted(item.name)}</strong> : item.count ? <strong>{t("brought.leftCount", { count: item.count })}</strong> : null} {why(item)}</span></li>
      ))}
    </ul>
  );
}

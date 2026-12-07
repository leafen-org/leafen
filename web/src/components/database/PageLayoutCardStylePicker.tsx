import { useId, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { PageLayoutCardStyle } from "@/lib/databasePageLayout";
import { FILE_CARD_STYLES, fileCardStyle, NUMBER_CARD_STYLES, numberCardStyle } from "./pageLayoutCardStyle";
import styles from "./PageLayoutCardStylePicker.module.css";

/**
 * A property card's "스타일", as Notion's card settings (seen 2026-12-06 at
 * 1440 and on the A90's Chrome at 411): its 12px name over the choices side
 * by side 8 apart, each a 50px high box with a drawing in it over its 12px
 * name, the chosen one ringed in blue with its name bold; it stays open as
 * one is chosen. A files card's are "가로", "세로" and "정사각형", the tile's
 * shape drawn; a number's "크게" and "작게", digits drawn at either size.
 */
export function PageLayoutCardStylePicker({ kind, value, phone = false, onChange }: {
  kind: "files" | "number";
  value: PageLayoutCardStyle | undefined;
  phone?: boolean;
  onChange(style: PageLayoutCardStyle): void;
}) {
  const { t } = useTranslation(["pageLayout"]);
  const head = useId();
  const choices: { style: PageLayoutCardStyle; name: string; drawing: ReactNode }[] = kind === "files"
    ? FILE_CARD_STYLES.map((style) => ({ style, name: t(FILE_STYLE_NAMES[style]), drawing: <span className={styles.shape} data-shape={style} /> }))
    : NUMBER_CARD_STYLES.map((style) => ({ style, name: t(style === "large" ? "numberStyleLarge" : "numberStyleSmall"),
      drawing: <span className={styles.digits} data-size={style}>123</span> }));
  const chosen = kind === "files" ? fileCardStyle(value) : numberCardStyle(value);
  return (
    <div className={styles.picker} data-phone={phone || undefined} data-layout-card-style={kind}>
      <div className={styles.head} id={head}>{t("fileStyle")}</div>
      <div className={styles.choices} role="radiogroup" aria-labelledby={head}>
        {choices.map(({ style, name, drawing }) => (
          <button key={style} type="button" role="radio" aria-checked={style === chosen} className={styles.choice}
            onClick={() => onChange(style)} data-layout-card-style-choice={style}>
            <span className={styles.box} aria-hidden="true">{drawing}</span>
            <span className={styles.name}>{name}</span>
          </button>
        ))}
      </div>
    </div>
  );
}

const FILE_STYLE_NAMES = { landscape: "fileStyleLandscape", portrait: "fileStylePortrait", square: "fileStyleSquare" } as const;

// The grid a table's size is picked in, as the original's: the squares up to
// the one pointed at lit, its size written under them.
import { useState } from "react";
import { t } from "../i18n";

const most = { rows: 8, columns: 10 };

export function SizeGrid({ onPick }: { onPick: (rows: number, columns: number) => void }) {
  const [[rows, columns], setSize] = useState([1, 1]);
  return (
    <div className="size-grid">
      <div className="size-squares" style={{ gridTemplateColumns: `repeat(${most.columns}, 18px)` }}>
        {Array.from({ length: most.rows * most.columns }, (_, n) => {
          const [row, column] = [Math.floor(n / most.columns) + 1, (n % most.columns) + 1];
          return (
            <button key={n} type="button" className={row <= rows && column <= columns ? "lit" : undefined} aria-label={t("menu.tableSize", { rows: row, columns: column })}
              onPointerEnter={() => setSize([row, column])} onFocus={() => setSize([row, column])} onClick={() => onPick(row, column)} />
          );
        })}
      </div>
      <p>{t("menu.tableSize", { rows, columns })}</p>
    </div>
  );
}

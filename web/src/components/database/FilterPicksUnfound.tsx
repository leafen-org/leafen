import { Plus } from "@/icons/leafen";
import type { Page } from "@/lib/types";
import { databaseViewLabels } from "./databaseViewLabels";
import { RelationCreateWords } from "./RelationCreateWords";
import styles from "./DatabaseQuickFilterBar.module.css";
import listStyles from "./filterChoiceList.module.css";
import ownStyles from "./FilterPicksUnfound.module.css";

/**
 * What a computer's people or pages field shows where its list was when its
 * words find none (FilterPicks): "결과 없음", or, where a page can be made in
 * the related database (`database`), the one row making it under those
 * words — "+ ⛁ T에 새 〈words〉 페이지 생성" in the relation picker's words —,
 * pressed with the pointer alone, the keys staying in the field.
 */
export function FilterPicksUnfound({ words, database, onMake }: { words: string; database?: Page; onMake(): void }) {
  return (
    <div className={`${styles.editorOptionList} ${listStyles.list}`} data-filter-picks-unfound="">
      {database
        ? <button type="button" tabIndex={-1} className={ownStyles.make} data-filter-create-page="" onClick={onMake}>
          <Plus size="regular" className={ownStyles.plus} aria-hidden="true" />
          <RelationCreateWords title={words} database={database} />
        </button>
        : <div className={ownStyles.none} role="status">{databaseViewLabels().noSearchResults}</div>}
    </div>
  );
}

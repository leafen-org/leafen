import { useContext } from "react";
import { DatabaseDataSourcesContext, sourceGoesBeside } from "./databaseDataSourcesContext";
import styles from "./SourceBesideNote.module.css";

/**
 * Where a source the database doesn't take goes, said by what chooses it
 * before it is chosen: another database's ("linked") on its own beside the
 * database, a new one of its own ("own") as a new database there. Nothing
 * where the database takes it.
 */
export function SourceBesideNote({ kind, inset }: { kind: "linked" | "own"; /** Under a menu row, its words under the row's. */ inset?: boolean }) {
  const goes = sourceGoesBeside(useContext(DatabaseDataSourcesContext), kind);
  return goes ? <p className={styles.note} data-inset={inset || undefined} data-source-beside={kind} data-room={goes.room ? undefined : "false"}>{goes.words}</p> : null;
}

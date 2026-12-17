import { useCallback, useState } from "react";
import { useTranslation } from "react-i18next";
import { ReadFailed } from "@/components/ReadFailed";
import styles from "./PeopleSearchFailed.module.css";

/** A search for people as its picker's list tells it: whether what is asked for now couldn't be searched, and how to search again. */
export type PeopleSearch = {
  failed: boolean;
  /** Another value each time it is searched again: the search runs by it. */
  turn: number;
  /** The search answered, or failed. */
  settled(failed: boolean): void;
  retry(): void;
};

/** Follows the searches of a picker whose `key` is what they look for, as typed. */
export function usePeopleSearch(key: string): PeopleSearch {
  const [failedFor, setFailedFor] = useState<string | null>(null);
  const [turn, setTurn] = useState(0);
  return {
    failed: failedFor === key, turn,
    settled: useCallback((failed: boolean) => setFailedFor(failed ? key : null), [key]),
    retry: useCallback(() => { setFailedFor(null); setTurn((current) => current + 1); }, []),
  };
}

/**
 * In a people picker's list: that the people couldn't be searched, with a way
 * to search again, over or under those it has in hand — never "결과 없음" for a
 * search that failed, which read as no such person being here (2026-12-13:
 * a colleague looked for while the server was away wasn't found to add). Its
 * press leaves the search its caret.
 */
export function PeopleSearchFailed({ search }: { search: Pick<PeopleSearch, "failed" | "retry"> }) {
  const { t } = useTranslation("pageHeader");
  return search.failed ? (
    <div className={styles.line} data-people-search-failed onMouseDown={(event) => event.preventDefault()}>
      <ReadFailed message={t("verify.peopleLoadFailed")} onRetry={search.retry} />
    </div>
  ) : null;
}

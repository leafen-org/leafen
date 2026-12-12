"use client";

import { useTranslation } from "react-i18next";
import { CheckIcon } from "@/icons/leafen";
import { usePageNames } from "@/lib/pageNames";
import type { Page } from "@/lib/types";
import type { AutomationTargets } from "./automationTargetDatabases";
import type { AutomationAddedPage } from "./automationStepResults";
import menuStyles from "./automationTargetMenu.module.css";
import styles from "./AutomationAddedPageChoices.module.css";
import { AutomationStepMark } from "./AutomationStepMark";

/** A chip's words for the page an earlier step adds: "❶ 페이지 추가됨". */
export function AutomationAddedPageWords({ step }: { step: number }) {
  const { t } = useTranslation("databaseView");
  return <span className={styles.words}><AutomationStepMark step={step} chip />{t("messageNames.addedPage")}</span>;
}

/**
 * The pages earlier add steps make, listed under "이 자동화에서 검색" in a
 * step's open or edit list:
 * "❶ 페이지 추가됨", "〈its database〉에" under it, those whose words a search
 * holds (a word they don't hold leaves none).
 */
export function AutomationAddedPageOptions({ pages, query, chosen, databaseTitle, check = false, lit, onLight, onPick }: {
  pages: readonly AutomationAddedPage[];
  query: string;
  /** The add step chosen, if one is. */
  chosen?: string;
  databaseTitle(databaseId: string): string;
  /** Whether a chosen one shows a check, as the database list's "이 페이지" does. */
  check?: boolean;
  /** The add step whose row is lit, in a list that lights one (AutomationTargetDatabasePicker). */
  lit?: string;
  onLight?(page: AutomationAddedPage): void;
  onPick(page: AutomationAddedPage): void;
}) {
  const { t } = useTranslation("databaseView");
  const words = t("messageNames.addedPage");
  const needle = query.trim().toLowerCase();
  if (needle && !words.toLowerCase().includes(needle)) return null;
  return <>{pages.map((page) => <button key={page.actionId} type="button" role="option" aria-selected={chosen === page.actionId}
    className={menuStyles.targetOption} data-automation-added-page={page.step} data-lit={lit === page.actionId || undefined}
    onPointerEnter={onLight ? () => onLight(page) : undefined} onClick={() => onPick(page)}>
    <span className={menuStyles.targetMark}><AutomationStepMark step={page.step} /></span>
    <span>
      <span className={menuStyles.targetTitle}>{words}</span>
      <span className={menuStyles.targetPath}>{t("addedPageInto", { database: databaseTitle(page.databaseId) })}</span>
    </span>
    {check && chosen === page.actionId ? <CheckIcon size="small" aria-hidden="true" /> : null}
  </button>)}</>;
}

/** Whether a list's "이 자동화에서 검색" holds an added page for these words. */
export function addedPagesShown(pages: readonly AutomationAddedPage[], query: string, words: string) {
  const needle = query.trim().toLowerCase();
  return pages.length > 0 && (!needle || words.toLowerCase().includes(needle));
}

/** A database's name, as the lists name it: one of the page's, or one read for an action that aims at it. */
export function useAutomationDatabaseTitle(databases: readonly Page[], targets: AutomationTargets) {
  const pageNames = usePageNames();
  return (id: string) => pageNames.title({ title: databases.find((database) => database.id === id)?.title ?? targets[id]?.title ?? "", kind: "database" });
}

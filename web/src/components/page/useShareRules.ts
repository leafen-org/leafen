import { useEffect, useMemo, useState } from "react";
import { inlineDatabaseAddressPage } from "@/lib/inlineDatabaseAddress";
import { inlineDatabaseOpenedAlone } from "@/lib/inlineDatabaseFullPage";
import { organizationModule } from "@/lib/organizationModule";
import { databaseShareSubject, publicMutationService } from "@/lib/publicMutationService";
import type { PublicMutationPageRuleInput, PublicMutationState } from "@/publicMutationWire.generated";
import type { Session } from "@/types";
import type { PageRulesAccess } from "./TopBarSharePageRules";
import type { SharePage } from "./topBarShareModel";

/** The database of the page the address opens on its own, when it is one of this page's. */
export function shareDatabaseOf(page: SharePage) {
  const block = page.kind === "database" ? null : inlineDatabaseOpenedAlone();
  return block && (inlineDatabaseAddressPage(block) ?? page.id) === page.id ? block : "";
}

/**
 * What a share window shares: its page, or the database of it opened on its own, which has its own sharing as
 * Notion's (database_share_window.go) — its people, its page's as one row, how its page is open.
 */
export function shareSubjectOf(page: SharePage) {
  const database = shareDatabaseOf(page);
  return database ? databaseShareSubject(page.id, database) : page.id;
}

/**
 * Whose rules a share window reads in "고급". A database's page reads its own. A page holding an inline database
 * reads none of the database's, and that database opened on its own ("전체 페이지로 열기") reads the database's
 * alone — its page-level and property rules, "새 규칙 추가" with them, and their count beside "고급" — as Notion's
 * (seen 2026-12-02 in a Business workspace by its owner, in two tabs at two times: the page's "고급" held only who
 * may give agents access, no count beside it, a rule on its database given or not; the database's held both rule
 * sections and counted the rule given there). The server keeps a database's rules by the page holding it and
 * reads them narrowed to the database (database_page_rules_scope.go); its count is read as the window opens.
 */
export function useShareRules(session: Session, page: SharePage, state: PublicMutationState | null,
  stateRef: { current: PublicMutationState | null }, setState: (next: PublicMutationState) => void) {
  const [databaseId] = useState(() => shareDatabaseOf(page));
  const [count, setCount] = useState<number | null>(null);
  useEffect(() => {
    if (!databaseId) return;
    const controller = new AbortController();
    const properties = organizationModule()?.propertyRuleCount;
    void Promise.all([
      publicMutationService.pageRules(session, page.id, controller.signal, databaseId).then((read) => read.rules.length),
      properties ? properties(session, page.id, databaseId, controller.signal) : 0,
    ]).then(([rules, propertyRules]) => setCount((current) => current ?? rules + propertyRules), () => undefined);
    return () => controller.abort();
  }, [databaseId, page.id, session]);
  const pageRules = useMemo<PageRulesAccess>(() => ({
    load: (signal) => publicMutationService.pageRules(session, page.id, signal, databaseId),
    change: (input: PublicMutationPageRuleInput) => publicMutationService.changePageRule(session, page.id, input, databaseId),
    // The window's state is read from its ref and set through its own setter, the same each render.
    countChanged: (delta) => {
      const current = stateRef.current;
      if (databaseId) setCount((known) => Math.max(0, (known ?? 0) + delta));
      else if (current) setState({ ...current, pageRuleCount: Math.max(0, (current.pageRuleCount ?? 0) + delta) });
    },
  }), [databaseId, page.id, session]);
  const shown = useMemo(() => databaseId && state ? { ...state, pageRuleCount: count ?? 0 } : state, [count, databaseId, state]);
  return { pageRules, database: page.kind === "database" || Boolean(databaseId), databaseId, state: shown };
}

import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { LeafenApiError } from "@/apiTransport";
import { SwitchInput } from "@/components/Switch";
import { ArrowBendUpLeftIcon, FileText, ListIcon, LockIcon, TitlePropertyIcon, Trash } from "@/icons/leafen";
import { titleWithClosedMentions } from "@/lib/closedMentions";
import { askPageHistoryRevert, type PageHistoryRevertInput } from "@/lib/pageHistoryService";
import { untitledPageDisplayTitle } from "@/lib/pageTitle";
import { listed } from "@/lib/sentenceGap";
import { userErrorText } from "@/lib/settingsErrors";
import { ownWords } from "@/lib/textDirection";
import { pageHistoryErrorCodes, type PageHistoryRevertResponse } from "@/pageHistoryWire.generated";
import type { Session } from "@/types";
import { pageHistoryRevertStays } from "./PageHistoryRevertButtons";
import type { PageHistoryRevertTarget } from "./pageHistoryRevertTarget";
import { PageHistoryRevertLines, PageHistoryRevertWindow } from "./PageHistoryRevertWindow";
import panelStyles from "./PageHistoryRestorePanel.module.css";
import styles from "./PageHistoryRevertPanel.module.css";

/** What a revert's window asks about: a connection's changes to a page from a version on. */
export type PageHistoryRevertAsk = {
  pageId: string;
  /** The connection's earliest change of the entry, from which its changes are undone. */
  versionId: string;
  connection: string;
  /** The entry's last moment, past which its changes alone don't go. */
  through: number;
  /** The entry's time, as its history names it. */
  time?: string;
  /** The one change chosen in it, if any is. */
  target?: PageHistoryRevertTarget | null;
  /** An app's changes in one of its runs, undone whole: nothing to choose. */
  run?: boolean;
};

type Scope = "change" | "all";
type Asked = Pick<PageHistoryRevertInput, "connection" | "through" | "items">;
const MOST_ASKED = 3;
const MARKED = '[data-history-changed="true"], [data-history-row-change]';

function countLines(t: (key: string, options?: Record<string, unknown>) => string, { counts, kept }: PageHistoryRevertResponse) {
  const line = (key: string, icon: typeof FileText, count: number, hint = "") => (
    count > 0 ? [{ key, icon, text: t(`updatesPanel:versions.revertItems.${key}`, { count }), hint,
      more: key === "rowsRemoved" ? t("updatesPanel:versions.revertItems.rowsRemovedHint") : "" }] : []);
  const named = counts.rowNames.map((name) => titleWithClosedMentions(name).trim() || untitledPageDisplayTitle("page"));
  const more = counts.rowsRemoved - named.length;
  const names = more > 0 ? t("updatesPanel:versions.revertItems.namesMore", { names: listed(named), count: more }) : listed(named);
  const stays = pageHistoryRevertStays(kept);
  return {
    undone: [
      ...line("rowsRemoved", Trash, counts.rowsRemoved, names),
      ...line("blocksRemoved", Trash, counts.blocksRemoved),
      ...line("values", ListIcon, counts.values),
      ...line("fields", TitlePropertyIcon, counts.fields),
      ...line("blocksChanged", FileText, counts.blocksChanged),
      ...line("rowsReturned", ArrowBendUpLeftIcon, counts.rowsReturned),
      ...line("blocksReturned", ArrowBendUpLeftIcon, counts.blocksReturned),
    ],
    stays: [
      ...line("changedLater", ListIcon, stays.later),
      ...line("notAllowed", LockIcon, stays.notAllowed),
      ...line("structure", FileText, stays.own),
    ],
  };
}

/** Whether two counts of one revert say the same, whatever order they name what stays in. */
function sameRevert(left: PageHistoryRevertResponse, right: PageHistoryRevertResponse) {
  const said = ({ reverted, kept, counts }: PageHistoryRevertResponse) => JSON.stringify([reverted, counts,
    kept.map(({ blockId, field, reason }) => `${blockId}\u0000${field ?? ""}\u0000${reason}`).sort()]);
  return said(left) === said(right);
}

/**
 * What "〈connection〉 변경 되돌리기" opens over the version history, as "복원
 * 시작" opens its own (PageHistoryRestorePanel): how much is undone — this
 * change alone, chosen at first, or everything the connection changed from
 * here on —, what goes back and what goes to the trash, by its names, and
 * what stays, counted by the server before anything changes. A changed row's
 * values are each left out by a switch. `compact` is the column alone, on a
 * touch screen and over an app's runs.
 */
export function PageHistoryRevertPanel({ session, ask, compact = false, onClose, onReverted, children }: {
  session: Session;
  ask: PageHistoryRevertAsk;
  compact?: boolean;
  onClose: () => void;
  onReverted: (result: PageHistoryRevertResponse) => void;
  children?: ReactNode;
}) {
  const { t } = useTranslation(["updatesPanel", "common"]);
  const scopesName = useId();
  const scopeRef = useRef<HTMLInputElement>(null);
  const previewRef = useRef<HTMLDivElement>(null);
  const [scope, setScope] = useState<Scope>("change");
  const [leftOut, setLeftOut] = useState<ReadonlySet<string>>(new Set());
  const [answers, setAnswers] = useState<Record<string, PageHistoryRevertResponse>>({});
  const [error, setError] = useState<string | null>(null);
  const [reverting, setReverting] = useState(false);
  const asked = useRef(new Set<string>());
  const answerOf = (input: Asked | null) => (input ? answers[JSON.stringify(input)] : undefined);
  const inEntry = (items?: string[]): Asked => ({ connection: true, through: ask.through, items });
  // A change someone else made has nothing here to undo: the version's own changes stand for it.
  const aimed = ask.target ? answerOf(inEntry(ask.target.items)) : undefined;
  const target = aimed && !aimed.reverted && !aimed.kept.length ? null : ask.target;
  const cells = target?.cells ?? [];
  const wholeChange = inEntry(target?.items);
  const chosenCells = cells.filter(({ item }) => !leftOut.has(item)).map(({ item }) => item);
  // Every value left out is nothing to undo, and never all of them, as no items at all is.
  const change: Asked | null = leftOut.size === 0 ? wholeChange : chosenCells.length ? { ...wholeChange, items: chosenCells } : null;
  const scopes: Record<Scope, Asked | null> = { change, all: ask.run ? null : { connection: true } };
  const input = scopes[scope];
  const answer = answerOf(input);
  const lines = answer ? countLines(t, answer) : null;
  const failed = (caught: unknown) => setError(userErrorText(caught, t("updatesPanel:versions.changeFailed"), true));

  const inputs = JSON.stringify([wholeChange, change, scopes.all].filter(Boolean));
  useEffect(() => {
    for (const one of JSON.parse(inputs) as Asked[]) {
      const key = JSON.stringify(one);
      if (asked.current.has(key)) continue;
      asked.current.add(key);
      askPageHistoryRevert(session, ask.pageId, ask.versionId, { ...one, baseRevision: 0, dryRun: true }).then(
        (counted) => setAnswers((held) => ({ ...held, [key]: counted })),
        (caught) => { asked.current.delete(key); failed(caught); },
      );
    }
    // The window asks about one version of one page while it stands.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [inputs]);

  // The preview beside it is on the change chosen, as the history's is.
  const at = scope === "change" ? target?.at : undefined;
  useEffect(() => {
    const preview = previewRef.current;
    if (!preview || !at) return;
    const shown = [...preview.querySelectorAll<HTMLElement>(at)];
    const change = shown.find((held) => held.matches(MARKED)) ?? shown[0]?.closest<HTMLElement>(MARKED) ?? shown[0];
    change?.toggleAttribute("data-history-current-change", true);
    change?.scrollIntoView({ block: "nearest" });
    return () => change?.removeAttribute("data-history-current-change");
  }, [at]);

  async function revert() {
    if (!input || !answer || reverting) return;
    setReverting(true);
    setError(null);
    try {
      let counted = answer;
      for (let tries = 0; ; tries += 1) {
        try {
          onReverted(await askPageHistoryRevert(session, ask.pageId, ask.versionId, { ...input, baseRevision: counted.receipt.snapshotFrontier }));
          return;
        } catch (caught) {
          if (tries >= MOST_ASKED || !(caught instanceof LeafenApiError) || caught.code !== pageHistoryErrorCodes.revisionChanged) throw caught;
        }
        // Someone changed the page, or the server stored typing first: it is
        // counted again, and goes ahead where it says what was agreed to.
        const again = await askPageHistoryRevert(session, ask.pageId, ask.versionId, { ...input, baseRevision: 0, dryRun: true });
        if (!sameRevert(counted, again)) {
          asked.current = new Set([JSON.stringify(input)]);
          setAnswers({ [JSON.stringify(input)]: again });
          setError(t("updatesPanel:versions.revertCountedAgain"));
          return;
        }
        counted = again;
      }
    } catch (caught) {
      failed(caught);
    } finally {
      setReverting(false);
    }
  }

  const changeName = () => {
    if (!target) return "";
    if (target.kind === "title" || target.kind === "removed") return t(`updatesPanel:versions.revertTarget.${target.kind}`);
    const name = target.name || (target.kind === "row" ? untitledPageDisplayTitle("page") : t("updatesPanel:versions.emptyBlock"));
    return t(`updatesPanel:versions.revertTarget.${target.kind}`, { name });
  };
  const option = (key: Scope, label: string, hint: string) => (
    <label className={styles.scope} data-page-history-revert-scope={key}>
      <input ref={key === "change" ? scopeRef : undefined} type="radio" name={scopesName} checked={scope === key} disabled={reverting} onChange={() => { setScope(key); setError(null); }} />
      <span className={panelStyles.historyRestoreOptionText}>
        <span className={panelStyles.historyRestoreOptionQuestion}>{label}</span>
        {hint ? <span className={`${panelStyles.historyRestoreOptionHint} ${styles.named}`} {...ownWords()}>{hint}</span> : null}
      </span>
    </label>
  );
  return (
    <PageHistoryRevertWindow connection={ask.connection} time={ask.time} compact={compact} busy={reverting} ready={Boolean(answer?.reverted)} error={error}
      initialFocus={ask.run ? undefined : scopeRef} onClose={onClose} onConfirm={() => void revert()}
      preview={compact ? null : <div ref={previewRef} className={`${panelStyles.historyRestorePreview} nscroll`}>{children}</div>}>
      {ask.run ? null : (
        <div role="radiogroup" aria-label={t("updatesPanel:versions.revertScope")} className={styles.scopes}>
          {option("change", t(target ? "updatesPanel:versions.revertChangeAlone" : "updatesPanel:versions.revertVersionAlone"), changeName())}
          {option("all", t("updatesPanel:versions.revertAllSince"), t("updatesPanel:versions.revertAllSinceHint", { connection: ask.connection }))}
        </div>
      )}
      {scope === "change" && cells.length > 1 && answerOf(wholeChange)?.reverted ? <>
        <h3 className={panelStyles.historyRestoreHeading}>{t("updatesPanel:versions.revertValues")}</h3>
        {cells.map(({ item, name }) => (
          <label key={item} className={`${panelStyles.historyRestoreOption} ${panelStyles.historyRestoreSwitch}`}>
            <span className={panelStyles.historyRestoreOptionText}><span className={panelStyles.historyRestoreOptionQuestion} {...ownWords()}>{name || t("common:labels.untitled")}</span></span>
            <SwitchInput checked={!leftOut.has(item)} disabled={reverting} data-page-history-revert-value={item} onChange={(event) => {
              const next = new Set(leftOut);
              if (event.currentTarget.checked) next.delete(item); else next.add(item);
              setLeftOut(next);
              setError(null);
            }} />
          </label>
        ))}
      </> : null}
      <div aria-live="polite" aria-busy={Boolean(input) && !answer && !error}>
        <h3 className={`${panelStyles.historyRestoreHeading} ${ask.run ? panelStyles.historyRestoreHeadingFirst : ""}`}>{t("updatesPanel:versions.revertItems.heading")}</h3>
        {lines?.undone.length ? <PageHistoryRevertLines lines={lines.undone} kind="undone" />
          : <p className={styles.none}>{lines || !input ? t("updatesPanel:versions.revertNothing") : error ? "" : t("updatesPanel:versions.revertCounting")}</p>}
        {lines?.stays.length ? <>
          <h3 className={panelStyles.historyRestoreHeading}>{t("updatesPanel:versions.keptItems")}</h3>
          <PageHistoryRevertLines lines={lines.stays} kind="kept" />
        </> : null}
      </div>
    </PageHistoryRevertWindow>
  );
}

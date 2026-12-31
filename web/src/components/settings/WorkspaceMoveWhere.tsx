import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { displayDateTime } from "@/lib/displayDate";
import { countText } from "@/lib/i18n";
import { pageHref } from "@/lib/navigation";
import { openMovedWorkspace } from "@/lib/movedWorkspace";
import { untitledPageDisplayTitle } from "@/lib/pageTitle";
import type { WorkspaceMoveChanged, WorkspaceMoveOut } from "@/workspaceMoveApi";
import { styles } from "./workspaceSettingsOverviewStyles";

/**
 * A move whose end this server doesn't know (workspace_move_unheard.go): the
 * new server doesn't answer and may have the workspace already, or was found
 * to have it after its owner went on here. It says what is known and where to
 * look; the owner says where the workspace is. Nothing is deleted either way.
 */
export type MoveWhere = "unheard" | "said-there" | "said-not-there" | "apart";

export function moveWhere(move: WorkspaceMoveOut): MoveWhere | undefined {
  if (move.state === "sending") return move.step === "unheard" ? "unheard" : undefined;
  if (move.state === "moved") return move.step === "said" ? "said-there" : undefined;
  if (move.state !== "failed") return undefined;
  return move.step === "unheard" ? "said-not-there" : move.step === "apart" ? "apart" : undefined;
}

export function WorkspaceMoveWhere({ move, busy, onSay, children }: {
  move: WorkspaceMoveOut;
  busy: boolean;
  onSay: (there: boolean) => void;
  children?: ReactNode;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const where = moveWhere(move);
  if (!where) return null;
  const address = move.movedTo ?? "";
  const say = (there: boolean, words: string) => (
    <button type="button" className={styles.secondaryButton} disabled={busy} data-workspace-move-say={there ? "there" : "here"} onClick={() => onSay(there)}>
      {words}
    </button>
  );
  const open = (
    <button type="button" className={styles.primaryButton} onClick={() => openMovedWorkspace(address)} data-workspace-move-open>{t("move.openNew")}</button>
  );
  if (where === "said-there") return <>
    <p>{t("move.saidThere", { address })}</p>
    <div className={styles.sectionActions}>{open}{say(false, t("move.notThere"))}</div>
  </>;
  if (where === "said-not-there") return <>
    <span>{t("move.saidNotThere", { address })}</span>
    <div className={styles.sectionActions}>{say(true, t("move.isThere"))}</div>
    {children}
  </>;
  return (
    <div className={styles.notice} data-tone="neutral" data-workspace-move-out={where} role="status">
      {where === "unheard" ? <>
        <p>{t("move.unheard", { address, time: timeText(move.unheardSince) })}</p>
        <p>{t("move.unheardCheck")}</p>
      </> : <>
        <p>{t("move.apart", { address, time: timeText(move.apart?.since) })}</p>
        <ChangedPages kind="here" changed={move.apart?.here} />
        <ChangedPages kind="there" changed={move.apart?.there} />
      </>}
      <div className={styles.sectionActions}>
        {open}
        {say(true, t(where === "unheard" ? "move.isThere" : "move.goOnThere"))}
        {say(false, t(where === "unheard" ? "move.notThere" : "move.goOnHere"))}
      </div>
    </div>
  );
}

/** The pages one place changed while both took changes; those here open here. */
export function ChangedPages({ kind, changed }: { kind: "here" | "there"; changed?: WorkspaceMoveChanged }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  if (!changed) return null;
  const heading = kind === "here" ? "move.changedHere" : "move.changedThere";
  if (changed.count === 0) return <p data-workspace-move-changed={kind}>{t(`${heading}None`)}</p>;
  const more = changed.count - changed.pages.length;
  return (
    <div data-workspace-move-changed={kind}>
      <p>{t(heading, { count: changed.count })}</p>
      <ul>
        {changed.pages.map((page) => {
          const title = page.title || untitledPageDisplayTitle("page");
          return <li key={page.id}>{kind === "here" ? <a href={pageHref(page.id)}>{title}</a> : title}</li>;
        })}
        {more > 0 ? <li>{t("move.changedMore", { count: more, pages: countText(more) })}</li> : null}
      </ul>
    </div>
  );
}

function timeText(value?: string) {
  const date = new Date(value ?? "");
  return Number.isNaN(date.getTime()) ? "" : displayDateTime(date);
}

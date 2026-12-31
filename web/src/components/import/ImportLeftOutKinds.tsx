import { Fragment, useMemo } from "react";
import { useTranslation } from "react-i18next";
import type { NoticeSaid } from "@/commentWire.generated";
import { countText } from "@/lib/i18n";
import { pageHref } from "@/lib/navigation";
import { listed, noted } from "@/lib/sentenceGap";
import { ownWords } from "@/lib/textDirection";
import { noticeSaidLine } from "@/components/updates/noticeSaid";
import {
  workspaceImportLeftOutWhats, type WorkspaceImportJob, type WorkspaceImportLeftOutKind, type WorkspaceImportLeftOutPlace, type WorkspaceImportLeftOutWhat,
} from "@/workspaceImportWire.generated";
import styles from "./ImportLeftOutKinds.module.css";

/** How an import ended, in the words its notice says it in (import_ending.go); nothing where it has nothing to say. */
export function ImportEnded({ className, ended, tool = "" }: { className?: string; ended?: NoticeSaid["line"]; tool?: string }) {
  const said = ended ? noticeSaidLine({ line: ended, source: tool }) : "";
  return said ? <small className={className} data-import-ended>{said}</small> : null;
}

// The files that became no page, and what is to be chosen again, few enough to read at once, are named without a press.
const SHOWN_AT_ONCE = 5;
const OPENED = new Set<string>([
  workspaceImportLeftOutWhats.otherFiles, workspaceImportLeftOutWhats.automationsToChoose, workspaceImportLeftOutWhats.buttonsToChoose,
]);

/** Whether something came in whole and waits for its importer to choose something of it again (import_left_to_choose.go). */
export const waitsForChoice = ({ what }: { what: string }) =>
  what === workspaceImportLeftOutWhats.automationsToChoose || what === workspaceImportLeftOutWhats.buttonsToChoose;

const known = new Set<string>(Object.values(workspaceImportLeftOutWhats));

/**
 * What of an import's files couldn't come in as it was: a line for each kind,
 * folded, under it each one's page, which opens, and its own name — as a
 * move's report has them (workspace_import_batch_left_out.go says the same on
 * the import's log page).
 */
export function ImportLeftOutKinds({ left, without }: {
  left?: WorkspaceImportJob["leftOut"];
  /** A kind the window says in a line of its own. */
  without?: WorkspaceImportLeftOutWhat;
}) {
  const kinds = (left?.kinds ?? []).filter((kind) => known.has(kind.what) && kind.what !== without);
  if (!kinds.length) return null;
  return (
    <div className={styles.kinds} data-import-left-out-kinds>
      {kinds.map((kind) => <LeftOutKind key={kind.what} kind={kind} places={left!.places} />)}
    </div>
  );
}

function LeftOutKind({ kind, places }: { kind: WorkspaceImportLeftOutKind; places: readonly WorkspaceImportLeftOutPlace[] }) {
  const { t } = useTranslation(["importDialog", "common"]);
  const named = useMemo(() => places.filter((place) => place.what === kind.what && (place.pageId || place.name)), [kind.what, places]);
  const head = t(`importDialog:leftOutKinds.${kind.what as WorkspaceImportLeftOutWhat}`, { count: kind.count });
  if (!named.length) return <p className={styles.line} data-import-left-out-kind={kind.what}>{head}</p>;
  // A page's things without a name of their own are one line of the list.
  const rest = named.every((place) => place.name) ? kind.count - named.length : 0;
  return (
    <details data-import-left-out-kind={kind.what} open={OPENED.has(kind.what) && kind.count <= SHOWN_AT_ONCE}>
      <summary className={styles.head}>{head}</summary>
      <ul className={styles.places}>
        {named.map((place, index) => <li key={index}><LeftOutPlace place={place} /></li>)}
        {rest > 0 ? <li>{t("importDialog:blockIssues.notWhole.morePages", { count: rest })}</li> : null}
      </ul>
    </details>
  );
}

/** One of them: its page, which opens, its own name, and of one that waits, its database and what of it to choose again. */
function LeftOutPlace({ place }: { place: WorkspaceImportLeftOutPlace }) {
  const { t } = useTranslation(["importDialog", "common"]);
  const page = place.pageTitle?.trim() || t("common:labels.untitled");
  const again = [
    ...(place.trigger ? [t("importDialog:chooseAgain.trigger")] : []),
    ...(place.steps?.length ? [t("importDialog:chooseAgain.actions", { count: place.steps.length, numbers: listed(place.steps.map((step) => countText(step))) })] : []),
  ];
  const names = [...(place.database && place.database !== page ? [place.database] : []), ...(place.name ? [place.name] : [])];
  return (
    <>
      {place.pageId ? <a className={styles.page} href={pageHref(place.pageId)} {...ownWords()}>{page}</a> : null}
      {names.map((name, index) => <Fragment key={index}>{index || place.pageId ? " — " : null}<span {...ownWords()}>{name}</span></Fragment>)}
      {again.length ? <span data-import-choose-again>{place.pageId || names.length ? noted("", listed(again)) : listed(again)}</span> : null}
    </>
  );
}

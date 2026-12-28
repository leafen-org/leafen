import { useMemo } from "react";
import { useTranslation } from "react-i18next";
import type { NoticeSaid } from "@/commentWire.generated";
import { pageHref } from "@/lib/navigation";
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
    <details data-import-left-out-kind={kind.what}>
      <summary className={styles.head}>{head}</summary>
      <ul className={styles.places}>
        {named.map((place, index) => (
          <li key={index}>
            {place.pageId ? <a className={styles.page} href={pageHref(place.pageId)} {...ownWords()}>{place.pageTitle?.trim() || t("common:labels.untitled")}</a> : null}
            {place.pageId && place.name ? " — " : null}
            {place.name ? <span {...ownWords()}>{place.name}</span> : null}
          </li>
        ))}
        {rest > 0 ? <li>{t("importDialog:blockIssues.notWhole.morePages", { count: rest })}</li> : null}
      </ul>
    </details>
  );
}

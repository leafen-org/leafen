import { Fragment } from "react";
import { useTranslation } from "react-i18next";
import { pageHref } from "@/lib/navigation";
import type { WorkspaceImportJob, WorkspaceImportLost } from "@/workspaceImportWire.generated";
import { FilePagesLeftOut } from "../FilePagesLeftOut";
import { sentencePlaces } from "../../../../shared-web/src/sentencePlaces";
import { ownWords } from "@/lib/textDirection";
import { ImportEnded, ImportLeftOutKinds, waitsForChoice } from "./ImportLeftOutKinds";
import styles from "./ImportLeftOutKinds.module.css";

/** How many pages the line of places names. */
const NAMED_PAGES = 5;

/** What of an import didn't come in as it was, the rest having come in: how
 * many, and each kind with its pages and names (ImportLeftOutKinds); of a
 * Leafen file, how many files it named and didn't hold, and how many places
 * couldn't be put back, each with the pages they're on, which open, and what
 * a page or database came in without; then its automations and buttons that
 * came in whole and wait for something of them to be chosen again, which are
 * neither empty nor simpler than they were. */
export function ImportNotWholeLines({ className, job }: { className?: string; job: WorkspaceImportJob }) {
  const { t } = useTranslation(["importDialog", "common"]);
  const kinds = job.leftOut?.kinds ?? [], waiting = kinds.filter(waitsForChoice);
  if (kinds.length > waiting.length) return <>
    <ImportEnded className={className ?? styles.ended} ended={job.ended} />
    <ImportLeftOutKinds left={job.leftOut} />
  </>;
  const simpler = (job.leftOut?.places ?? []).filter((place) => !waitsForChoice(place));
  const simplerCount = (job.leftOut?.count ?? 0) - waiting.reduce((sum, kind) => sum + kind.count, 0);
  const pages = [...new Map(simpler.flatMap((place) => place.pageId
    ? [[place.pageId, place.pageTitle?.trim() || t("common:labels.untitled")] as const] : []))];
  // A database's by its name, its page's or a row's own by themselves.
  const lost = (pageId: string) => simpler.flatMap((place) => place.pageId === pageId && place.lost?.length
    ? [`${place.name ? `${place.name}: ` : ""}${place.lost.map((name: WorkspaceImportLost) => t(`importDialog:archive.lost.${name}`)).join(", ")}`] : []).join(" · ");
  return <>
    {job.missingFiles ? <small className={className} data-import-missing-files>{t("importDialog:archive.missingFiles", { count: job.missingFiles })}</small> : null}
    {job.missingFilePages?.length ? <small className={className}><FilePagesLeftOut pages={job.missingFilePages} /></small> : null}
    {simplerCount ? <small className={className} data-import-left-out={simplerCount}>
      {sentencePlaces({
        pages: <>
          {pages.slice(0, NAMED_PAGES).map(([id, title], index) => <Fragment key={id}>{index ? ", " : null}<a href={pageHref(id)} {...ownWords()}>{title}</a>{lost(id) ? ` (${lost(id)})` : null}</Fragment>)}
          {pages.length > NAMED_PAGES ? ", …" : null}
        </>,
      }, (at) => t("importDialog:archive.leftOut", { count: simplerCount, ...at }))}
    </small> : null}
    <ImportLeftOutKinds left={job.leftOut} />
  </>;
}

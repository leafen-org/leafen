import { Fragment } from "react";
import { useTranslation } from "react-i18next";
import { pageHref } from "@/lib/navigation";
import type { WorkspaceImportJob } from "@/workspaceImportWire.generated";
import { FilePagesLeftOut } from "../FilePagesLeftOut";
import { sentencePlaces } from "../../../../shared-web/src/sentencePlaces";
import { ownWords } from "@/lib/textDirection";
import { ImportEnded, ImportLeftOutKinds } from "./ImportLeftOutKinds";
import styles from "./ImportLeftOutKinds.module.css";

/** How many pages the line of places names. */
const NAMED_PAGES = 5;

/** What of an import didn't come in as it was, the rest having come in: how
 * many, and each kind with its pages and names (ImportLeftOutKinds); of a
 * Leafen file, how many files it named and didn't hold, and how many places
 * couldn't be put back, each with the pages they're on, which open. */
export function ImportNotWholeLines({ className, job }: { className?: string; job: WorkspaceImportJob }) {
  const { t } = useTranslation(["importDialog", "common"]);
  if (job.leftOut?.kinds?.length) return <>
    <ImportEnded className={className ?? styles.ended} ended={job.ended} />
    <ImportLeftOutKinds left={job.leftOut} />
  </>;
  const pages = [...new Map((job.leftOut?.places ?? []).flatMap((place) => place.pageId
    ? [[place.pageId, place.pageTitle?.trim() || t("common:labels.untitled")] as const] : []))];
  return <>
    {job.missingFiles ? <small className={className} data-import-missing-files>{t("importDialog:archive.missingFiles", { count: job.missingFiles })}</small> : null}
    {job.missingFilePages?.length ? <small className={className}><FilePagesLeftOut pages={job.missingFilePages} /></small> : null}
    {job.leftOut?.count ? <small className={className} data-import-left-out={job.leftOut.count}>
      {sentencePlaces({
        pages: <>
          {pages.slice(0, NAMED_PAGES).map(([id, title], index) => <Fragment key={id}>{index ? ", " : null}<a href={pageHref(id)} {...ownWords()}>{title}</a></Fragment>)}
          {pages.length > NAMED_PAGES ? ", …" : null}
        </>,
      }, (at) => t("importDialog:archive.leftOut", { count: job.leftOut?.count ?? 0, ...at }))}
    </small> : null}
  </>;
}

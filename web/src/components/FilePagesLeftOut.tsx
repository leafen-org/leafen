import { useTranslation } from "react-i18next";
import { Fragment } from "react";
import { pageHref } from "@/lib/navigation";
import { sentencePlaces } from "../../../shared-web/src/sentencePlaces";
import { ownWords } from "@/lib/textDirection";

/** The words naming the pages an export or an import left a file out of, each opening: for a line under how many files. */
export function FilePagesLeftOut({ pages }: { pages: readonly { id: string; title: string }[] }) {
  const { t } = useTranslation(["sidebar", "common"]);
  return (
    <span data-file-pages-left-out>
      {sentencePlaces({
        pages: pages.map((page, index) => (
          <Fragment key={page.id}>
            {index ? ", " : null}
            <a href={pageHref(page.id)} {...ownWords()}>{page.title || t("common:labels.untitled")}</a>
          </Fragment>
        )),
      }, (at) => t("sidebar:workspaceFilePagesLeftOut", at))}
    </span>
  );
}

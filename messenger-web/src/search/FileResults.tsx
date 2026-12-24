// The files a search finds: each a card — its picture or its kind's mark, its
// name with the searched words lit, who shared it and when — that opens as its
// kind opens (fileOpening.ts) on a press, the results staying, a canvas or a
// list as itself; with the pointer on it, what a press does and the file's
// tools.
import { useMemo } from "react";

import { kindOf, kindWords, markOf } from "../fileKinds";
import { openFile } from "../fileOpening";
import type { FileObject } from "../filesWire.generated";
import { useFileTools } from "../FileTools";
import { GivenFace } from "../GivenFace";
import { broadcast } from "../liveBus";
import { filesOf, pressWords, type ShownFile } from "../MessageFiles";
import type { Words } from "../words";
import { lit } from "./SearchCard";

export type FileMatch = FileObject;

/** A canvas or a list among the files, which opens as itself. */
const givenOf = (match: FileMatch) => (match.filetype === "quip" ? ("canvas" as const) : match.filetype === "list" ? ("list" as const) : undefined);

export function FileResults(props: {
  t: Words; language: string; me: string; names: Record<string, string>; words: string[]; matches: FileMatch[];
  // The canvas or the list open beside the results, and opening one there.
  open: string; beside: (id: string, run: () => void) => void;
}) {
  const { t, names } = props;
  const { tools, windows } = useFileTools(t, props.me);
  const files = useMemo(
    () => props.matches.flatMap((match) => (filesOf([match]) ?? []).map((file) => ({ file, at: match.created, given: givenOf(match) }))),
    [props.matches],
  );
  const when = new Intl.DateTimeFormat(props.language, { month: "long", day: "numeric" });
  const open = (file: ShownFile, at?: number, given?: "canvas" | "list") =>
    given ? props.beside(file.id, () => broadcast({ type: `open_${given}`, file: file.id })) : openFile(file, names[file.user] ?? "", at ? new Date(at * 1000) : undefined);
  return (
    <>
      <div role="list">
        {files.map(({ file, at, given }) => (
          <div key={file.id} role="listitem" className="m-search-card m-search-filed" aria-current={props.open === file.id || undefined} onClick={(event) => {
            if (!(event.target as HTMLElement).closest("a, button, .m-menu, .m-menu-catch")) open(file, at, given);
          }}>
            {file.mimetype.startsWith("image/") && file.url ? <img src={file.url} alt="" loading="lazy" />
              : given ? <GivenFace kind={given} /> : <span className="m-file-mark" data-kind={kindOf(file)}>{markOf(file.name)}</span>}
            <span className="m-attached-words">
              <button type="button" className="m-search-name" onClick={() => open(file, at, given)}>{lit(file.title || file.name, props.words)}</button>
              <small className="m-when-rest">{at && names[file.user] ? t("searchSharedBy", { name: names[file.user]!, day: when.format(new Date(at * 1000)) }) : kindWords(t, file.name, file.mimetype)}</small>
              <small className="m-when-hover">{given ? t("fileSeeDetails") : pressWords(t, file)}</small>
            </span>
            {!given && file.url && tools(file, { sender: names[file.user] ?? "", at: at ? new Date(at * 1000) : undefined })}
          </div>
        ))}
      </div>
      {windows}
    </>
  );
}

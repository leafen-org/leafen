// A document's card in its details: the card its message has — its mark, its
// name and its kind — over the head of its first page, opening it large when
// pressed.
import { EmojiWords } from "./EmojiFace";
import { kindOf, kindWords, markOf } from "./fileKinds";
import { openFile } from "./fileOpening";
import { FirstPage } from "./FirstPage";
import { pressWords, type ShownFile } from "./MessageFiles";
import type { Words } from "./words";

export function DetailsFileCard({ t, language, file, sender, at }: { t: Words; language: string; file: ShownFile; sender: string; at?: Date }) {
  return (
    <div className="m-files-cards m-details-files">
      <button type="button" className="m-file-card m-file-opens m-file-paged" onClick={() => openFile(file, sender, at)}>
        <span className="m-file-mark" data-kind={kindOf(file)}>{markOf(file.name)}</span>
        <span className="m-attached-words">
          <strong><EmojiWords text={file.title || file.name} /></strong>
          <small className="m-file-kind">{kindWords(t, file.name, file.mimetype, file.filetype)}</small>
          <small className="m-file-press">{pressWords(t, file)}</small>
        </span>
        <FirstPage language={language} file={file} />
      </button>
    </div>
  );
}

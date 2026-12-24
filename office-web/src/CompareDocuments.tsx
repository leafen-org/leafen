// The Compare documents window: the document to compare with, chosen through
// the Open a file window, whose name the changes carry, and whether its
// comments come along; then the comparison made, to open beside.
import { useState } from "react";
import { FileIcon, FolderIcon } from "@leafen/shared-web/icons";
import { prepareComparison } from "./compare";
import { t } from "./i18n";
import { editorAddress } from "./kinds";
import { openOwnPlace } from "@leafen/shared-web/ownPlaces";
import { OpenFile } from "./OpenFile";
import { saidOf, Said } from "./refusals";

const guide = "https://github.com/leafen-org/leafen/blob/main/docs/guide/office.md#compare-documents";

export function CompareDocuments({ fileId, name, person, author, language, settle, onClose }: {
  fileId: string;
  name: string;
  /** Who is asking: the comparison is theirs to make. */
  person: string;
  /** The person's name, which the changes carry unless another is given. */
  author: string;
  language: string;
  settle: () => Promise<boolean>;
  onClose: () => void;
}) {
  const [other, setOther] = useState<{ id: string; name: string } | null>(null);
  const [picking, setPicking] = useState(false);
  const [by, setBy] = useState(author);
  const [comments, setComments] = useState(false);
  const [made, setMade] = useState<Awaited<ReturnType<typeof prepareComparison>> | null>(null);
  const [making, setMaking] = useState(false);
  const [failed, setFailed] = useState("");
  const compare = async () => {
    if (!other) return;
    setMaking(true);
    setFailed("");
    try {
      if (!(await settle())) throw new Said(t("save.unsavedFirst"));
      setMade(await prepareComparison({ fileId, name, other, person, author: by.trim() || author, comments }));
    } catch (error) {
      setFailed(saidOf(error));
    } finally {
      setMaking(false);
    }
  };
  if (picking) {
    return <OpenFile kind="document" language={language} onClose={() => setPicking(false)} onOpen={(file) => (setOther({ id: file.id, name: file.name }), setPicking(false))} />;
  }
  const escape = (event: React.KeyboardEvent) => event.key === "Escape" && (event.stopPropagation(), onClose());
  if (made) {
    return (
      <div className="scrim">
        <div className="dialog compare-window" role="dialog" aria-modal="true" aria-labelledby="compared-title" onKeyDown={escape}>
          <h2 id="compared-title">{t("compare.ready")}</h2>
          {made.uncommented && <p>{t("compare.uncommented")}</p>}
          {made.unheaded && <p>{t("compare.unheaded")}</p>}
          <div className="dialog-buttons">
            <button type="button" className="pill" onClick={onClose}>{t("home.cancel")}</button>
            <button type="button" className="pill primary" autoFocus onClick={() => (openOwnPlace(editorAddress("document", made.id)), onClose())}>{t("compare.open")}</button>
          </div>
        </div>
      </div>
    );
  }
  return (
    <div className="scrim">
      <form className="dialog compare-window" role="dialog" aria-modal="true" aria-labelledby="compare-title" onKeyDown={escape}
        onSubmit={(event) => (event.preventDefault(), void compare())}>
        <h2 id="compare-title">{t("tools.compare")}</h2>
        <p className="compare-label">{t("compare.choose")}</p>
        <button type="button" className="compare-pick" autoFocus onClick={() => setPicking(true)}>
          {other ? <FileIcon size={18} /> : <FolderIcon size={18} />}
          <span>{other ? other.name : t("home.myDrive")}</span>
        </button>
        <label className="field outlined">
          <span>{t("compare.author")}</span>
          <input value={by} maxLength={200} onChange={(event) => setBy(event.target.value)} />
        </label>
        <label className="field check-line">
          <input type="checkbox" checked={comments} onChange={(event) => setComments(event.target.checked)} />
          <span>{t("compare.comments")}</span>
        </label>
        {failed && <p className="compare-failed" role="alert">{failed}</p>}
        <div className="dialog-buttons">
          <a className="compare-more" href={guide} target="_blank" rel="noreferrer">{t("compare.more")}</a>
          <button type="button" className="pill" onClick={onClose}>{t("home.cancel")}</button>
          <button type="submit" className="pill primary" disabled={!other || making}>{t("compare.press")}</button>
        </div>
      </form>
    </div>
  );
}

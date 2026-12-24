// The details of an item, under the pane's tabs: its picture and its
// description, who has access and what limits the person, its labels and its
// facts. Of a shortcut they are those of the item it points to, as far as the
// person may open it, and the shortcut's own come after them.
import { useEffect, useRef, useState } from "react";
import { holdsTab, losesTab } from "@leafen/shared-web/tabRest";
import { api, FOLDER, SHORTCUT, type DriveFile } from "../api";
import { t } from "../i18n";
import { Icon } from "../icons";
import { LabelSection } from "../labels/LabelSection";
import { useDrive } from "../state";
import { appManages, appPlaceOf } from "./appPlaces";
import { DescriptionEditor } from "./DescriptionEditor";
import { plainLines, wordsOf, type DescriptionLine } from "./descriptionLines";
import { DescriptionShown } from "./DescriptionShown";
import { ItemLimits, Part, SharingParts } from "./DetailParts";
import { eachShown } from "./doing";
import { ItemFacts } from "./ItemFacts";
import { ShortcutPart, useTarget } from "./ShortcutPart";
import { brokenOf, likeFolder } from "./shortcuts";
import { Thumbnail } from "./Thumbnail";

type Draft = { file: DriveFile; lines: DescriptionLine[] };
/** The description being written and whose it is: putting the pane away leaves it for when it is opened on the same item again. */
let draft: Draft | null = null;
// It is in this page alone: its tab in the Leafen app's window doesn't rest over it.
holdsTab(() => draft !== null);
// Closed, it goes: asked about once it isn't what the item had.
let asItWas = "";
losesTab(() => draft !== null && JSON.stringify(draft.lines) !== asItWas);

const linesOf = (file: DriveFile) => file.leafenDescription ?? plainLines(file.description ?? "");
/** Whether a description is one of those an item's details show: its own, or that of what it points to. */
const shownWith = (written: Draft, file: DriveFile) => written.file.id === file.id || written.file.id === file.shortcutDetails?.targetId;

/** An item's description and the button to write it, for whoever may. */
function Described({ file, onDescribe }: { file: DriveFile; onDescribe: () => void }) {
  return (
    <>
      {file.description && (
        <>
          <h3 className="description-head">{t("details.description")}</h3>
          <DescriptionShown words={file.description} lines={file.leafenDescription} />
        </>
      )}
      {file.capabilities?.canEdit !== false && (
        <button className="outline-button" data-tip={file.description ? t("details.changeDescriptionTip") : undefined} onClick={onDescribe}>
          {t(file.description ? "details.changeDescription" : "details.addDescription")}
        </button>
      )}
    </>
  );
}

/** `titled`: under a title of the preview's own, where the file is shown beside it already. */
export function DetailsBody({ file, titled, onHide, onSaid }: { file: DriveFile; titled: boolean; onHide: () => void; onSaid: (words: string) => void }) {
  const { refresh, fail, detailsPart } = useDrive();
  const shortcut = file.mimeType === SHORTCUT ? file : null;
  const target = useTarget(shortcut);
  const item = shortcut ? target : file, broken = brokenOf(file), app = item ? appPlaceOf(item) : undefined;
  const [describing, setDescribing] = useState<Draft | null>(() => (draft && shownWith(draft, file) ? draft : null));
  const describe = (written: Draft | null) => {
    draft = written;
    asItWas = JSON.stringify(written?.lines);
    setDescribing(written);
  };
  // Another item's details begin with its own description.
  const now = useRef(file);
  now.current = file;
  useEffect(() => {
    if (draft && !shownWith(draft, now.current)) draft = null;
    if (!draft) setDescribing(null);
  }, [file.id]);
  // Shown as it is written, before the server has it; refused, the editor has it again, so what was written isn't lost.
  const save = async (written: Draft) => {
    const { file: of, lines } = written;
    describe(null);
    if (JSON.stringify(lines) === JSON.stringify(linesOf(of))) return;
    const words = { description: wordsOf(lines), leafenDescription: lines };
    const { failed } = await eachShown([of], ({ id }) => ({ id, ...words }), ({ id }) => api.update(id, { leafenDescription: lines }), { answered: (answer) => answer, refused: refresh });
    if (!failed.length) return onSaid(t("details.descriptionSaved"));
    fail(failed[0].error);
    if (!shownWith(written, now.current)) return;
    draft = written;
    setDescribing(written);
  };
  const described = (of: DriveFile) => <Described file={of} onDescribe={() => describe({ file: of, lines: linesOf(of) })} />;
  return (
    // While a description is written the rest steps aside for it.
    <div className={`details-body parted${describing ? " describing" : ""}`}>
      <div className="details-about">
        {!titled && !describing && (
          <div className="details-art">
            {broken === "DELETED" ? <Icon name="trash" size={96} /> : <Thumbnail file={item ?? file} size={likeFolder(file) ? 107 : 96} />}
          </div>
        )}
        {describing ? (
          <DescriptionEditor
            key={describing.file.id}
            start={describing.lines}
            onKeep={(lines) => (draft = { file: describing.file, lines })}
            onHide={onHide}
            onCancel={() => describe(null)}
            onSave={(lines) => void save({ file: describing.file, lines })}
          />
        ) : item && !broken && described(item)}
      </div>
      {app ? <p className="app-said">{appManages(app)}</p> : item ? <SharingParts file={item} /> : target === null && <ItemLimits file={file} />}
      {item && !broken && (
        <>
          {!app && item.mimeType !== FOLDER && <LabelSection file={item} />}
          <Part icon="info" title={item.mimeType === FOLDER ? t("details.folderDetails") : t("details.fileDetails")} start ask={detailsPart}>
            <ItemFacts file={item} />
            {item.leafenSearchedText && <p className="muted">{t(item.leafenSearchedText === "partial" ? "details.searchedPartial" : "details.searchedUnread")}</p>}
          </Part>
        </>
      )}
      {shortcut && target !== undefined && <ShortcutPart shortcut={shortcut} target={target}>{described(shortcut)}</ShortcutPart>}
    </div>
  );
}

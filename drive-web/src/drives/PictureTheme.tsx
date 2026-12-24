// A shared drive's theme cut from a picture of the drive's: a wide panel with
// the drive's mark and a search at its head, the places as tabs, a note that a
// picture be at least 1280 by 144 — red once one too small is picked —, the
// pictures as tiles or rows by when they were last at hand, and a bar at the
// foot that takes the one picked. "Computer" holds the computers a drive keeps
// files of, none here.
import { useState } from "react";
import { serviceIconSrcSet, serviceIconUrl } from "@leafen/shared-web/serviceIcons";
import { api, quoted, type DriveFile, type SharedDrive } from "../api";
import { useDialogKeyboard } from "../dialogs/dialogKeyboard";
import { dateGroup } from "../files/dateGroups";
import { ListEnd, usePages } from "../files/pages";
import { Thumbnail } from "../files/Thumbnail";
import { t, type MessageKey } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { ApiError } from "../refusals";
import { useEscape } from "../share/parts";
import { useDrive } from "../state";
import { DriveFace } from "./DriveFace";
import { useTheme } from "./Themes";
import "./drives.css";

type From = "recent" | "mine" | "drives" | "shared" | "starred" | "computer";
const froms: From[] = ["recent", "mine", "drives", "shared", "starred", "computer"];
const named: Record<From, MessageKey> = {
  recent: "drives.pickRecent", mine: "nav.myDrive", drives: "nav.sharedDrives", shared: "nav.sharedWithMe", starred: "nav.starred", computer: "drives.fromComputer",
};

/** Whether a picture is smaller than a drive's theme may be, where its size is known. */
const tooSmall = ({ imageMediaMetadata: size }: DriveFile) => Boolean(size && ((size.width ?? Infinity) < 1280 || (size.height ?? Infinity) < 144));

export function PictureTheme({ drive }: { drive: SharedDrive }) {
  const { closeDialog } = useDrive();
  const { busy, set } = useTheme(drive);
  const [from, setFrom] = useState<From>("recent");
  // The shared drive whose pictures are shown, once one is opened under their tab.
  const [within, setWithin] = useState<SharedDrive | null>(null);
  const [picked, setPicked] = useState<DriveFile | null>(null);
  const [refused, setRefused] = useState(false);
  const [layout, setLayout] = useState<"grid" | "list">("grid");
  const [words, setWords] = useState("");
  useEscape(closeDialog);
  const keyboard = useDialogKeyboard();
  const small = picked !== null && (refused || tooSmall(picked));
  const open = (tab: From, place: SharedDrive | null = null) => (setFrom(tab), setWithin(place), setPicked(null), setRefused(false));
  const pick = (file: DriveFile) => (setPicked(file), setRefused(false));
  const use = (file: DriveFile) => {
    if (tooSmall(file)) return pick(file);
    void set({ backgroundImageFile: { id: file.id } }, (error) => {
      const no = error instanceof ApiError && error.reason === "invalid";
      setRefused(no);
      return no;
    });
  };
  return (
    <div className="scrim" onMouseDown={(event) => event.target === event.currentTarget && closeDialog()}>
      <div className="theme-panel picture-panel" {...keyboard} aria-labelledby={undefined} aria-label={t("drives.pictureTitle")}>
        <header className="picture-head">
          <span className="picture-brand">
            <img src={serviceIconUrl("drive", 24)} srcSet={serviceIconSrcSet("drive", 24)} alt="" width={24} height={24} />
            {t("app.name")}
          </span>
          <label className="picture-search">
            <Icon name="search" size={20} />
            <input value={words} placeholder={t("drives.pictureSearch")} aria-label={t("drives.pictureSearch")} onChange={(event) => setWords(event.target.value)} />
          </label>
          <button className="icon-button" aria-label={t("dialog.close")} onClick={closeDialog}>
            <Icon name="close" size={24} />
          </button>
        </header>
        <div className="picture-tabs" role="tablist">
          {froms.map((each) => (
            <button key={each} role="tab" aria-selected={from === each} onClick={() => open(each)}>
              {t(named[each])}
            </button>
          ))}
        </div>
        <div className="picture-main">
          <p className={`picture-note${small ? " wrong" : ""}`} role={small ? "alert" : undefined}>
            <Icon name={small ? "warning" : "info"} size={20} />
            {t(small ? "drives.pictureSmall" : "drives.pictureHint")}
          </p>
          <div className="picture-views segmented" role="radiogroup" aria-label={t("view.layout")}>
            {(["list", "grid"] as const).map((each) => (
              <button key={each} role="radio" aria-checked={layout === each} aria-label={t(each === "list" ? "drives.pickList" : "drives.pickGrid")} data-tip={t(each === "list" ? "drives.pickList" : "drives.pickGrid")} onClick={() => setLayout(each)}>
                <Icon name={each} size={18} />
              </button>
            ))}
          </div>
          {from === "computer" ? (
            <div className="picture-empty">
              <span className="empty-art" aria-hidden />
              <h3>{t("drives.computerEmpty")}</h3>
              <p>{t("drives.computerEmptyBody")}</p>
            </div>
          ) : from === "drives" && !within ? (
            <DrivesToPick onPick={(place) => open("drives", place)} />
          ) : (
            <PicturesToPick from={from} within={within} words={words.trim()} layout={layout} picked={picked} onPick={pick} onUse={use} onBack={() => open("drives")} />
          )}
        </div>
        {picked && (
          <footer className="theme-picked">
            <button className="icon-button" aria-label={t("drives.unpick")} onClick={() => setPicked(null)}>
              <Icon name="close" size={24} />
            </button>
            <span className="grow">{t("drives.pickedCount", { count: 1 })}</span>
            <button className="share-pill filled" disabled={small || busy} onClick={() => use(picked)}>
              {t("drives.pick")}
            </button>
          </footer>
        )}
      </div>
    </div>
  );
}

/** The shared drives whose pictures one may be picked from. */
function DrivesToPick({ onPick }: { onPick: (drive: SharedDrive) => void }) {
  const { fail } = useDrive();
  const { items, more } = usePages((token) => api.drives("", token).then((answer) => ({ items: answer.drives, next: answer.nextPageToken })), "drives", 0, fail);
  return (
    <div className="picture-list">
      {items === null && <p className="muted">{t("app.loading")}</p>}
      {items?.map((drive) => (
        <button key={drive.id} className="picture-row" onClick={() => onPick(drive)}>
          <DriveFace drive={drive} size={24} round /> <span className="file-name">{drive.name}</span>
        </button>
      ))}
      {items && <ListEnd more={more} />}
    </div>
  );
}

const images = "mimeType contains 'image/' and trashed = false";
const whose: Partial<Record<From, string>> = { mine: " and 'me' in owners", shared: " and sharedWithMe = true", starred: " and starred = true" };

/** The pictures of one of the window's places, the last at hand first, cut by day. */
function PicturesToPick({ from, within, words, layout, picked, onPick, onUse, onBack }: {
  from: From; /** The shared drive they are in. */ within: SharedDrive | null; words: string; layout: "grid" | "list"; picked: DriveFile | null;
  onPick: (file: DriveFile) => void; onUse: (file: DriveFile) => void; onBack: () => void;
}) {
  const { fail } = useDrive();
  const order = from === "shared" ? "sharedWithMeTime desc" : "recency desc";
  // What the person took out of their views is found by its name, not among the recent.
  const byName = words ? ` and name contains ${quoted(words)}` : from === "recent" ? " and removedByMe = false" : "";
  const { items, more } = usePages(
    (token) => api.list(images + (whose[from] ?? "") + byName, order, token, within?.id).then((answer) => ({ items: answer.files, next: answer.nextPageToken })),
    from + (within?.id ?? "") + "\n" + words, 0, fail,
  );
  const when = (file: DriveFile) => (from === "shared" ? file.sharedWithMeTime : file.viewedByMeTime ?? file.modifiedTime);
  const groups: { name: string; files: DriveFile[] }[] = [];
  for (const file of items ?? []) {
    const name = dateGroup(when(file));
    if (groups[groups.length - 1]?.name === name) groups[groups.length - 1].files.push(file);
    else groups.push({ name, files: [file] });
  }
  return (
    <div className={`picture-found ${layout}`} role="listbox" aria-label={within?.name ?? t(named[from])}>
      {within && (
        <button className="picture-row" onClick={onBack}>
          <Icon name="back" size={20} /> <span className="file-name">{within.name}</span>
        </button>
      )}
      {layout === "list" && items?.length !== 0 && <div className="picture-list-head">{t("column.name")}</div>}
      {items === null && <p className="muted">{t("app.loading")}</p>}
      {items?.length === 0 && <p className="muted">{t("drives.noPictures")}</p>}
      {groups.map((group) => (
        <section key={group.name} className="picture-group">
          <h4>{group.name}</h4>
          <div className="picture-items">
            {group.files.map((file) => (
              <button
                key={file.id} role="option" aria-selected={picked?.id === file.id} className="picture-item"
                onClick={() => onPick(file)} onDoubleClick={() => onUse(file)}
              >
                {layout === "grid" && (
                  <span className="picture-thumb">
                    <Thumbnail file={file} size={64} />
                  </span>
                )}
                <span className="picture-name">
                  {layout === "grid" && <KindIcon kind="image" size={20} />}
                  <span className="file-name">{file.name}</span>
                </span>
              </button>
            ))}
          </div>
        </section>
      ))}
      {items && <ListEnd more={more} />}
    </div>
  );
}

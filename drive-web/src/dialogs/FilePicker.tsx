// The dialog that picks files of the person's drive for something else to take a
// copy of: an installed app, whose screen asks for some in a frame of this one
// (views/Framed.tsx). Its tabs are the files used last and all locations,
// walked from the same places as a folder's picker (pickerPlaces.tsx), with a
// search by name; one that may not be copied is dimmed and says so.
import { useEffect, useRef, useState, type KeyboardEvent } from "react";
import { aheadKey, backKey } from "@leafen/shared-web/readingSides";
import { api, FOLDER, quoted, SHORTCUT, type DriveFile } from "../api";
import { formatDate, shownKind } from "../format";
import { t } from "../i18n";
import { ListEnd, usePages } from "../files/pages";
import { Icon, KindIcon } from "../icons";
import { useDrive } from "../state";
import { useSettled } from "../shell/settled";
import { Dialog } from "./Dialog";
import { openOn } from "./dialogKeyboard";
import { placeName, places, WalkColumns, WalkEmpty, WalkHead, type Place, type Sort } from "./pickerPlaces";

/** The places files are walked to from; no computer keeps any here. */
const walked = places.filter(({ place }) => place !== "computers");

const walkable = (item: DriveFile) => item.mimeType === FOLDER;
/** Whether a file may be copied by the person: a shortcut's own is asked as it is taken. */
const taken = (item: DriveFile) => item.mimeType === SHORTCUT
  ? item.shortcutDetails?.targetMimeType !== FOLDER : item.capabilities?.canDownload !== false && item.capabilities?.canCopy !== false;

export function FilePicker({ most, onPick }: { most: number; onPick: (files: DriveFile[]) => void }) {
  const { about, closeDialog, fail } = useDrive();
  const [tab, setTab] = useState<"recent" | "all">("recent");
  const [place, setPlace] = useState<Place | null>(null);
  const [trail, setTrail] = useState<DriveFile[]>([]);
  const [sort, setSort] = useState<Sort>({ by: "name", desc: false });
  const [text, setText] = useState("");
  const [picked, setPicked] = useState<DriveFile[]>([]);
  const list = useRef<HTMLDivElement>(null);
  const words = useSettled(text.trim());
  const here = trail[trail.length - 1] ?? (place === "my-drive" ? ({ id: about.rootFolderId, name: t("nav.myDrive"), mimeType: FOLDER } as DriveFile) : undefined);
  const walking = !words && tab === "all" && place !== null;
  const atPlaces = !words && tab === "all" && place === null;
  const atDrives = walking && place === "drives" && !trail.length;
  const files = `mimeType != ${quoted(FOLDER)} and trashed = false`;
  const [q, order] = words ? [`name contains ${quoted(words)} and ${files}`, ""]
    // What the person took out of their views is found by its name, not among the recent, where a file opened by its shortcut is itself.
    : tab === "recent" ? [`${files} and mimeType != ${quoted(SHORTCUT)} and removedByMe = false`, "usedByMeTime desc,modifiedTime desc"]
    : here ? [`${quoted(here.id)} in parents and trashed = false`, `folder,${sort.by}${sort.desc ? " desc" : ""}`]
    : walking && place === "shared" ? ["sharedWithMe = true and trashed = false", `folder,${sort.by}${sort.desc ? " desc" : ""}`] : ["", ""];
  const { items, more } = usePages(
    (token) => atDrives ? api.driveTops(token)
      : q ? api.list(q, order, token, words ? undefined : here?.driveId).then((answer) => ({ items: answer.files, next: answer.nextPageToken })) : Promise.resolve({ items: [], next: undefined }),
    `${atDrives}\n${q}\n${order}`, 0, fail,
  );
  // The keyboard starts on the tab shown.
  useEffect(() => {
    const shown = list.current?.closest(".dialog")?.querySelector<HTMLElement>("[role=tab][aria-selected=true]");
    if (shown) openOn(shown);
  }, []);
  // A step in or out leaves the keyboard on the first of what is there, as its rows were what it was on.
  const stepped = useRef(false);
  useEffect(() => {
    if (!stepped.current || (!atPlaces && items === null)) return;
    stepped.current = false;
    (list.current?.querySelector<HTMLElement>("[role=option]") ?? list.current?.closest(".dialog")?.querySelector<HTMLElement>(".picker-walk button"))?.focus();
  }, [place, trail, items, atPlaces]);
  const step = (to: Place | null, folders: DriveFile[]) => ((stepped.current = true), setPlace(to), setTrail(folders));
  const isPicked = (item: DriveFile) => picked.some(({ id }) => id === item.id);
  const press = (item: DriveFile) => {
    // One found, or among the recent, isn't walked into: those hold files alone.
    if (walkable(item)) return step(place, [...trail, item]);
    if (!taken(item)) return;
    if (isPicked(item)) setPicked(picked.filter(({ id }) => id !== item.id));
    // Of one alone, another takes its place.
    else if (most === 1) setPicked([item]);
    else if (picked.length < most) setPicked([...picked, item]);
  };
  const choose = (chosen = picked) => {
    if (!chosen.length) return;
    onPick(chosen);
    closeDialog();
  };
  const back = () => (trail.length ? step(place, trail.slice(0, -1)) : step(null, []));
  const move = (event: KeyboardEvent<HTMLElement>, by: number) => {
    const rows = [...(list.current?.querySelectorAll<HTMLElement>("[role=option]") ?? [])];
    rows[rows.indexOf(event.currentTarget) + by]?.focus();
  };
  const row = (keys: { press: () => void; twice?: () => void; ahead?: () => void }) => ({
    role: "option" as const,
    onClick: keys.press,
    onDoubleClick: keys.twice,
    onKeyDown: (event: KeyboardEvent<HTMLElement>) => {
      if (event.key === "ArrowDown" || event.key === "ArrowUp") move(event, event.key === "ArrowDown" ? 1 : -1);
      else if (event.key === " " || event.key === "Enter" && !(event.metaKey || event.ctrlKey)) keys.press();
      else if (event.key === "Enter") choose();
      else if (event.key === aheadKey() && keys.ahead) keys.ahead();
      else if (event.key === backKey() && walking) back();
      else return;
      event.preventDefault();
    },
  });
  const steps = [...(place && !(place === "drives" && trail.length) ? [placeName(place)] : []), ...trail.map((folder) => folder.name)];
  return (
    <Dialog
      wide="picker"
      title={t("pickFiles.title")}
      onClose={closeDialog}
      actions={
        <>
          <span className="grow muted">{most > 1 && t("pickFiles.most", { count: most })}</span>
          <button className="text-button" onClick={closeDialog}>{t("dialog.cancel")}</button>
          <button className="text-button primary" disabled={!picked.length} onClick={() => choose()}>
            {most > 1 && picked.length > 0 ? t("pickFiles.chooseCount", { count: picked.length }) : t("pickFiles.choose")}
          </button>
        </>
      }
    >
      <div className="picker-search">
        <label className="picker-search-box">
          <Icon name="search" size={20} />
          <input value={text} placeholder={t("pickFiles.search")} aria-label={t("pickFiles.search")} onChange={(event) => setText(event.target.value)} />
        </label>
      </div>
      {!words && (walking ? (
        <WalkHead back={back} toPlaces={!trail.length} steps={steps} onStep={(index) => step(place, trail.slice(0, place && place !== "drives" ? index : index + 1))} find={null} />
      ) : (
        <div className="tabs" role="tablist">
          {(["recent", "all"] as const).map((name) => (
            <button key={name} role="tab" aria-selected={tab === name} className={`tab${tab === name ? " selected" : ""}`} onClick={() => (setTab(name), setPlace(null), setTrail([]))}>
              {t(name === "recent" ? "nav.recent" : "dialog.allLocations")}
            </button>
          ))}
        </div>
      ))}
      {walking && !atDrives && <WalkColumns sort={sort} onSort={setSort} />}
      <div className={`picker-list picker-files${walking ? " walking" : ""}`} role="listbox" aria-label={t("pickFiles.title")} aria-multiselectable={most > 1} ref={list}>
        {atPlaces && walked.map(({ place: each, label, icon }, index) => (
          <div key={each} tabIndex={index ? -1 : 0} aria-selected={false} className="picker-row" {...row({ press: () => step(each, []), ahead: () => step(each, []) })}>
            <Icon name={icon} size={20} />
            <span className="grow">{label()}</span>
            <Icon name="right" size={18} />
          </div>
        ))}
        {!atPlaces && items === null && <div className="muted pad">{t("app.loading")}</div>}
        {!atPlaces && items?.length === 0 && <WalkEmpty words={t("pickFiles.none")} />}
        {!atPlaces && items?.map((item, index) => {
          const off = !walkable(item) && !taken(item);
          return (
            <div
              key={item.id} tabIndex={index ? -1 : 0} aria-selected={isPicked(item)} aria-disabled={off || undefined} data-tip={off ? t("pickFiles.cannot") : undefined}
              className={`picker-row${isPicked(item) ? " selected" : ""}${off ? " off" : ""}`}
              {...row({ press: () => press(item), twice: () => most === 1 && !walkable(item) && !off && choose([item]), ahead: walkable(item) ? () => press(item) : undefined })}
            >
              {item.id === item.driveId ? <Icon name="sharedDrive" size={20} /> : <KindIcon kind={shownKind(item)} shared={item.shared} size={walkable(item) ? 20 : 16} color={item.folderColorRgb} />}
              <span className="grow" dir="auto">{item.name}</span>
              {!atDrives && <span className="picker-date">{formatDate(item.modifiedTime)}</span>}
              <span className="picker-mark">{walkable(item) ? <Icon name="right" size={18} /> : isPicked(item) && <Icon name="check" size={18} />}</span>
            </div>
          );
        })}
        {!atPlaces && items && <ListEnd more={more} />}
      </div>
    </Dialog>
  );
}

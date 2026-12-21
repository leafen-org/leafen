// One's profile photo, as Slack's: "프로필 사진 추가" — a picture dropped on
// it or chosen ("파일 업로드"), its square picked (PhotoCrop.tsx) and seen
// as one's messages will show it ("미리보기"); nothing changes until "저장"
// (users.setPhoto with the square in the picture's own pixels). And "사진
// 제거"'s question, which puts back the drawn initials (users.deletePhoto).
// Both are opened by usePhotoWindows, for whichever screen asks — for the
// photo people of other organizations are shown too (outside).
import { useEffect, useRef, useState, type DragEvent } from "react";

import { act } from "./act";
import { callMethod } from "./api";
import { Confirm, Over } from "./Confirm";
import * as I from "./icons";
import { cutInPixels, fitted, middleCut, PhotoCrop, type Cut } from "./PhotoCrop";
import { PHOTO_MOST_MB } from "./photoMost";
import { clockShape } from "./myPrefs";
import { Avatar } from "./ui";
import type { Words } from "./words";

const KINDS = "image/png,image/jpeg,image/gif,image/webp";
// The square box the picture is cut in, as Slack's; narrower where the window is.
const BOX = 460;
const PREVIEW = 72;

type Chosen = { file: File; src: string; width: number; height: number };

/** The picture a file holds, read for cutting; null where it isn't one. */
function readPicture(file: File): Promise<Chosen | null> {
  if (!KINDS.split(",").includes(file.type)) return Promise.resolve(null);
  const src = URL.createObjectURL(file);
  return new Promise((done) => {
    const picture = new Image();
    picture.onload = () => done({ file, src, width: picture.naturalWidth, height: picture.naturalHeight });
    picture.onerror = () => (URL.revokeObjectURL(src), done(null));
    picture.src = src;
  });
}

export function PhotoWindow(o: { t: Words; language: string; me: string; name: string; outside?: boolean; onClose: () => void; onSaved: () => void }) {
  const { t } = o;
  const [chosen, setChosen] = useState<Chosen | null>(null);
  const [cut, setCut] = useState<Cut | null>(null);
  const [why, setWhy] = useState("");
  const [busy, setBusy] = useState(false);
  const [over, setOver] = useState(false);
  const picker = useRef<HTMLInputElement>(null);
  const body = useRef<HTMLDivElement>(null);
  const [box, setBox] = useState(BOX);
  useEffect(() => {
    const width = body.current?.offsetWidth;
    if (width) setBox(Math.min(BOX, width - 2 * 28));
  }, []);
  useEffect(() => () => void (chosen && URL.revokeObjectURL(chosen.src)), [chosen]);
  const take = async (file: File | undefined) => {
    if (!file) return;
    setWhy("");
    const read = await readPicture(file);
    if (!read) return setWhy(t("photoNotImage"));
    const shown = fitted(read.width, read.height, box);
    setChosen(read);
    setCut(middleCut(shown.width, shown.height));
  };
  const drop = (event: DragEvent) => {
    event.preventDefault();
    setOver(false);
    void take(event.dataTransfer.files[0]);
  };
  const save = async () => {
    if (!chosen || !cut) return o.onClose();
    setBusy(true);
    const form = new FormData();
    form.append("image", chosen.file);
    if (o.outside) form.append("outside", "true");
    for (const [name, value] of Object.entries(cutInPixels(cut, chosen.width, chosen.height, box))) form.append(name, value);
    const answer = await callMethod("users.setPhoto", form);
    setBusy(false);
    if (!answer.ok) return setWhy(answer.error === "too_large" ? t("photoTooLarge", { size: PHOTO_MOST_MB }) : t("photoNotImage"));
    o.onSaved();
    o.onClose();
  };
  const shown = chosen && fitted(chosen.width, chosen.height, box);
  const scale = shown && cut ? PREVIEW / cut.side : 1;
  return (
    <Over onClose={o.onClose}>
      <div className="m-modal m-photo-window" role="dialog" aria-label={t("addProfilePhoto")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("addProfilePhoto")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={o.onClose}><I.Close size={18} /></button>
        </div>
        <div
          ref={body}
          className="m-photo-body"
          onDragOver={(event) => (event.preventDefault(), setOver(true))}
          onDragLeave={(event) => !event.currentTarget.contains(event.relatedTarget as Node) && setOver(false)}
          onDrop={drop}
        >
          {chosen && cut ? (
            <PhotoCrop src={chosen.src} width={chosen.width} height={chosen.height} box={box} cut={cut} label={t("addProfilePhoto")} onCut={setCut} />
          ) : (
            <div className={`m-photo-drop${over ? " m-over" : ""}`} style={{ height: box }}>
              <span className="m-photo-drop-mark" aria-hidden="true"><I.Person size={56} /><I.Upload size={28} /></span>
              <h3>{t("photoDragHere")}</h3>
              <button type="button" className="m-outline" onClick={() => picker.current?.click()}>{t("photoUploadFile")}</button>
              <input
                ref={picker}
                type="file"
                accept={KINDS}
                hidden
                onChange={(event) => {
                  const file = event.target.files?.[0];
                  event.target.value = "";
                  void take(file);
                }}
              />
            </div>
          )}
          {why && <p className="m-field-error" role="alert">{why}</p>}
          <p className="m-photo-preview-label">{t("photoPreview")}</p>
          <div className="m-photo-preview">
            {chosen && shown && cut ? (
              <span
                className="m-photo-preview-face"
                style={{
                  backgroundImage: `url("${chosen.src}")`,
                  backgroundSize: `${shown.width * scale}px ${shown.height * scale}px`,
                  backgroundPosition: `${-cut.x * scale}px ${-cut.y * scale}px`,
                }}
              />
            ) : (
              <Avatar name={o.name} size={PREVIEW} id={o.me} />
            )}
            <span className="m-photo-preview-who">
              <strong>{o.name}</strong>
              <small>{new Intl.DateTimeFormat(o.language, clockShape()).format(new Date())}</small>
            </span>
          </div>
        </div>
        <div className="m-modal-buttons m-photo-buttons">
          <button type="button" className="m-outline" onClick={o.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={busy} onClick={() => void save()}>{t("save")}</button>
        </div>
      </div>
    </Over>
  );
}

/** "사진 제거": asked first; answered, the drawn initials come back. */
export function RemovePhoto({ t, outside, onClose, onRemoved }: { t: Words; outside?: boolean; onClose: () => void; onRemoved: () => void }) {
  return (
    <Confirm
      t={t}
      title={t("removePhotoTitle")}
      help={t("removePhotoHelp")}
      yes={t("removePhotoYes")}
      danger
      onClose={onClose}
      onYes={() => {
        onClose();
        void act("users.deletePhoto", outside ? { outside: "true" } : {}).then((went) => went && onRemoved());
      }}
    />
  );
}

/** The photo windows, opened from any screen: adding one, removing it. */
export function usePhotoWindows(o: { t: Words; language: string; me: string; name: string; reload: () => void }) {
  const [open, setOpen] = useState<{ what: "add" | "remove"; outside?: boolean } | null>(null);
  const close = () => setOpen(null);
  const layer =
    open?.what === "add" ? (
      <PhotoWindow t={o.t} language={o.language} me={o.me} name={o.name} outside={open.outside} onClose={close} onSaved={o.reload} />
    ) : open?.what === "remove" ? (
      <RemovePhoto t={o.t} outside={open.outside} onClose={close} onRemoved={o.reload} />
    ) : null;
  return { add: (outside = false) => setOpen({ what: "add", outside }), remove: (outside = false) => setOpen({ what: "remove", outside }), layer };
}

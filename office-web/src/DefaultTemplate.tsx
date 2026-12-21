// The organization's default template beside a presentation, as the
// original's templates panel: its slides and pictures to put in, and its
// colours, fonts and layouts for the whole presentation. Opens by itself
// beside a presentation just made, and from Insert later. The slides are
// drawn by the light view, as any file read is.
import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { CloseIcon } from "@leafen/shared-web/icons";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { answer } from "./api";
import { base64Of } from "./base64";
import { entriesOf, partOf } from "./zip";
import "./default-template.css";
import { engineBase, readInLight, type EngineControl } from "./engine";
import { t, type MessageKey } from "./i18n";
import type { MyDefaultTemplate, MyDefaultTemplates } from "./defaultTemplatesWire.generated";
import { refusalOf } from "./refusals";

/** How long after it was made a presentation is a new one. */
const newFor = 2 * 60_000;

/** The panel where the person's unit or group has a default template: how it opens, null where there is none, and itself while it is open. */
export function useDefaultTemplate({ control, presentation, createdTime, language }: {
  control: EngineControl | null; presentation: boolean; createdTime?: string; language: string;
}): { open: (() => void) | null; panel: ReactNode } {
  const [mine, setMine] = useState<MyDefaultTemplate | null>(null);
  const [shown, setShown] = useState(false);
  const beside = presentation && control !== null;
  useEffect(() => {
    if (!beside) return;
    let live = true;
    void (async () => {
      const { presentation: found } = await answer<MyDefaultTemplates>(await fetchSignedIn("/drive/v3/defaultTemplates/mine"));
      if (live && found) setMine(found);
      if (!found || Date.now() - Date.parse(createdTime ?? "") > newFor) return;
      const { slides } = (await control.execute("document.inspect")) as { slides: unknown[] };
      if (live && slides.length <= 1) setShown(true);
    })().catch(() => undefined);
    return () => {
      live = false;
    };
  }, [beside, control, createdTime]);
  const open = useCallback(() => setShown(true), []);
  return {
    open: mine && open,
    panel: shown && mine && control && <DefaultTemplate key={mine.version} mine={mine} control={control} language={language} onClose={() => setShown(false)} />,
  };
}

type Tab = "slides" | "pictures";

const pictureTypes: Record<string, string> = { png: "image/png", jpg: "image/jpeg", jpeg: "image/jpeg", gif: "image/gif", webp: "image/webp", bmp: "image/bmp", svg: "image/svg+xml" };

/** The pictures a presentation has in it, as addresses of this page. */
async function picturesOf(bytes: Uint8Array): Promise<string[]> {
  const pictures = (entriesOf(bytes) ?? []).flatMap((entry) => {
    const type = pictureTypes[/^ppt\/media\/.*\.([a-z]+)$/iu.exec(entry.name)?.[1]?.toLowerCase() ?? ""];
    return type ? [{ entry, type }] : [];
  });
  return Promise.all(pictures.map(async ({ entry, type }) => URL.createObjectURL(new Blob([(await partOf(bytes, entry)) as BlobPart], { type }))));
}

function DefaultTemplate({ mine, control, language, onClose }: { mine: MyDefaultTemplate; control: EngineControl; language: string; onClose: () => void }) {
  const [tab, setTab] = useState<Tab>("slides");
  const [pictures, setPictures] = useState<string[]>([]);
  const [told, setTold] = useState<MessageKey | null>("app.loading");
  const slides = useRef<HTMLDivElement>(null);
  // The template as the engine takes a file.
  const file = useRef<{ name: string; data: string } | null>(null);
  useEffect(() => {
    let live = true;
    const made: string[] = [];
    void (async () => {
      const [base, response] = await Promise.all([engineBase(), fetchSignedIn(`/drive/v3/files/${encodeURIComponent(mine.fileId)}?alt=media&supportsAllDrives=true`)]);
      if (!response.ok) throw await refusalOf(response);
      if (!base) throw new Error("the editors aren't there");
      const bytes = new Uint8Array(await response.arrayBuffer());
      const root = document.createElement("div");
      root.className = "light";
      slides.current?.replaceChildren(root);
      const [data] = await Promise.all([base64Of(new Blob([bytes])), readInLight(base, "pptx", bytes, mine.name, language, root, document.createElement("nav"))]);
      if (!live) return;
      file.current = { name: mine.name, data };
      for (const slide of root.querySelectorAll<HTMLElement>("[data-slide-index]")) {
        slide.tabIndex = 0;
        slide.setAttribute("role", "button");
        slide.setAttribute("aria-label", t("templates.slide", { number: Number(slide.dataset.slideIndex) + 1 }));
      }
      setTold(null);
      const found = await picturesOf(bytes);
      made.push(...found);
      if (live) setPictures(found);
      else made.forEach((address) => URL.revokeObjectURL(address));
    })().catch(() => live && setTold("templates.unreadable"));
    return () => {
      live = false;
      made.forEach((address) => URL.revokeObjectURL(address));
    };
  }, [mine, language]);
  const run = async (command: string, params: object) => {
    try {
      await control.execute(command, params);
      setTold(null);
    } catch {
      setTold("menu.notHere");
    }
  };
  const putIn = (which?: number[]) => file.current && void run("slide.reuse", { ...file.current, keepFormatting: true, ...(which ? { slides: which } : {}) });
  const pick = (target: EventTarget) => {
    const slide = (target as HTMLElement).closest<HTMLElement>("[data-slide-index]");
    if (slide) putIn([Number(slide.dataset.slideIndex)]);
  };
  const putPicture = async (address: string) => {
    const picture = await (await fetch(address)).blob();
    await run("insert.picture", { data: await base64Of(picture), name: `picture.${picture.type.split("/")[1]?.replace(/\+.*$/u, "") || "png"}` });
  };
  return (
    <aside className="comments default-template" aria-label={t("insert.templates")}>
      <div className="comments-head">
        <h2>{t("insert.templates")}</h2>
        <span className="head-gap" />
        <button className="round small" aria-label={t("comments.close")} title={t("comments.close")} onClick={onClose}><CloseIcon /></button>
      </div>
      <p className="default-template-of">{mine.organizationName && <span>{mine.organizationName}</span>}<strong>{mine.name.replace(/\.pptx$/iu, "")}</strong></p>
      <div className="default-template-acts">
        <button className="pill" disabled={!file.current} onClick={() => putIn()}>{t("templates.allSlides")}</button>
        <button className="pill" disabled={!file.current} onClick={() => file.current && void run("design.browseTheme", file.current)}>{t("templates.useTheme")}</button>
      </div>
      <div className="default-template-tabs" role="tablist">
        {(["slides", "pictures"] as const).map((each) => (
          <button key={each} role="tab" aria-selected={tab === each} onClick={() => setTab(each)}>{t(`templates.${each}`)}</button>
        ))}
      </div>
      {told && <p className="default-template-told" role="status">{t(told)}</p>}
      <div ref={slides} className="default-template-slides" hidden={tab !== "slides"} onClick={(event) => pick(event.target)} onKeyDown={(event) => {
        if (event.key !== "Enter" && event.key !== " ") return;
        event.preventDefault();
        pick(event.target);
      }} />
      {tab === "pictures" && (
        <div className="default-template-pictures">
          {!told && !pictures.length && <p className="default-template-told">{t("templates.noPictures")}</p>}
          {pictures.map((address, at) => (
            <button key={address} aria-label={t("templates.picture", { number: at + 1 })} onClick={() => void putPicture(address)}><img src={address} alt="" /></button>
          ))}
        </div>
      )}
    </aside>
  );
}

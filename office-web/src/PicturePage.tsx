// Draws what the drive shows of a file no one has open, as its editor would
// have: its small picture (pictures.ts), or its pages for who may see it and
// not take it (pages.ts). The drive's page opens this in a frame out of
// sight, at /office/<kind>/d/<file>/picture or …/pages, and takes the frame
// away when this tells it, { leafenOffice: "pictured" or "paged", fileId,
// given }, given false where none could be drawn. The file is only read: no
// lock is taken, nothing is saved.
import { useEffect, useRef } from "react";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { engineBase, engineCanDraw, openInEngine } from "./engine";
import { hangulBase } from "./hangul";
import { kindInfo, type HomeKind } from "./kinds";
import { setWorkbookLocale } from "./menus/sheetLocale";
import { givePages, pagesOfHangul, pagesWanted } from "./pages";
import { givePicture, pictureOfPage } from "./pictures";
import { hangulFile, localeKept } from "./read";

/** A file larger than this keeps its kind's mark until it is opened. */
const bytesMost = 64 << 20;

export type Drawn = "picture" | "pages";

export function PicturePage({ kind, fileId, language, what }: { kind: HomeKind; fileId: string; language: string; what: Drawn }) {
  const canvas = useRef<HTMLCanvasElement>(null);
  const begun = useRef(false);
  useEffect(() => {
    if (begun.current) return;
    begun.current = true;
    const draw = async (): Promise<boolean> => {
      // The version is asked first: pages of a newer one aren't taken for it.
      const revision = what === "pages" ? await pagesWanted(fileId) : "";
      if (revision === null) return false;
      const response = await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileId)}?alt=media&supportsAllDrives=true`);
      if (!response.ok) return false;
      // One too large to be read here has no pages, which the drive is told, so that it doesn't ask again.
      if (Number(response.headers.get("Content-Length") ?? 0) > bytesMost) return what === "pages" ? givePages(fileId, revision, null).then(() => false) : false;
      const bytes = new Uint8Array(await response.arrayBuffer());
      const { engine } = kindInfo[kind];
      const base = engine ? await engineBase() : await hangulBase();
      if (!base) return false;
      /** One that won't open, as one with a password doesn't, has no pages; that is told too, so that it isn't asked again. */
      const orNone = async <Opened,>(open: () => Promise<Opened>): Promise<Opened | null> => {
        if (what === "picture") return open();
        return open().catch(() => givePages(fileId, revision, null).then(() => null));
      };
      if (!engine) {
        const file = await orNone(() => hangulFile(base, bytes));
        if (!file) return false;
        return what === "pages" ? givePages(fileId, revision, await pagesOfHangul(file)) : givePicture(fileId, await pictureOfPage(file.renderPageSvg(0)));
      }
      const sheet = canvas.current;
      if (!sheet || !(await engineCanDraw(base))) return false;
      const nothing = () => undefined;
      // A workbook is worked out in its own locale, whoever's page draws it.
      if (engine === "xlsx") setWorkbookLocale(await localeKept(fileId));
      const opened = await orNone(() => openInEngine(base, engine, sheet, `picture.${engine}`, bytes, { locale: language, theme: "light", author: "" },
        { save: nothing, dirty: nothing, typing: nothing, another: nothing, opened: nothing }));
      if (!opened) return false;
      if (what === "pages") return givePages(fileId, revision, await opened.pages(bytes));
      const picture = await opened.picture(bytes);
      return picture ? givePicture(fileId, picture) : false;
    };
    void draw().catch(() => false)
      .then((given) => window.parent.postMessage({ leafenOffice: what === "pages" ? "paged" : "pictured", fileId, given }, window.location.origin));
  }, [kind, fileId, language, what]);
  return <div className="picture-page"><canvas ref={canvas} /></div>;
}

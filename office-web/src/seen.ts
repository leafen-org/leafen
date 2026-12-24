// A file its viewer may see and not take — no download, copy or print: the
// server draws its pages (the drive's internal/drive/v3/seen.go) and they are
// shown here as the drive's preview shows them, each a picture with no words
// to pick, a workbook's sheets as tabs, and a word where the drawing stops
// short of the file.
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { joinSentences } from "@leafen/shared-web/sentenceGap";
import { t } from "./i18n";
import { Refusal, refusalOf } from "./refusals";

type Sheet = { name: string; firstPage: number; pages: number; active?: boolean; cut?: { rows: number; columns: number } };
type Drawn = { pages: { width: number; height: number }[]; sheets?: Sheet[]; cut?: { pages?: number; sheets?: number } };

const at = (fileId: string, path: string) => `/drive/v3/files/${encodeURIComponent(fileId)}/preview/${path}`;

/** How often pages not made yet are asked for again: soon at first, as a drive open of someone who may edit the file makes them within moments, then less often. */
const againFirst = 2_000;
const againEvery = 10_000;

/**
 * Shows the file's pages once there are any: they are made as someone who may
 * edit the file has the drive or the file open, so till then `pending` is told
 * (true) and they are asked for again while the page is in view and `live`.
 */
export async function readSeenOnceMade(fileId: string, root: HTMLElement, tabs: HTMLElement | null, live: () => boolean, pending: (waits: boolean) => void): Promise<void> {
  for (let waits = false, asked = 0; live(); asked++) {
    try {
      await readSeen(fileId, root, tabs);
      if (waits && live()) pending(false);
      return;
    } catch (error) {
      if (!(error instanceof Refusal) || error.reason !== "previewPending") throw error;
      if (!waits) pending((waits = true));
    }
    do await new Promise((done) => window.setTimeout(done, Math.min(againEvery, againFirst * (asked + 1))));
    while (live() && document.visibilityState !== "visible");
  }
}

/** Shows the file's pages as the server draws them in `root`, a workbook's sheets as tabs in `tabs`. */
async function readSeen(fileId: string, root: HTMLElement, tabs: HTMLElement | null): Promise<void> {
  const response = await fetchSignedIn(at(fileId, "pages"));
  if (!response.ok) throw await refusalOf(response);
  const { pages, sheets, cut } = (await response.json()) as Drawn;
  let lazy: IntersectionObserver | null = null;
  /** Draws a page once; one that couldn't be says so, and is drawn again as it is pressed or comes into view again. */
  const draw = async (page: HTMLElement) => {
    if (page.dataset.drawn) return;
    page.dataset.drawn = "now";
    const told = page.querySelector(".seen-again");
    try {
      await drawn(page);
      told?.remove();
    } catch {
      delete page.dataset.drawn;
      if (told) return;
      const again = Object.assign(document.createElement("button"), { type: "button", className: "seen-again", textContent: t("seen.again") });
      again.addEventListener("click", () => void draw(page));
      page.append(again);
    }
  };
  const drawn = async (page: HTMLElement) => {
    const canvas = page.querySelector("canvas")!;
    const width = Math.max(1, Math.min(2400, Math.round(canvas.clientWidth * window.devicePixelRatio)));
    const got = await fetchSignedIn(at(fileId, `pages/${page.dataset.page}?width=${width}`));
    if (!got.ok) throw await refusalOf(got);
    const picture = await createImageBitmap(await got.blob());
    canvas.width = picture.width;
    canvas.height = picture.height;
    canvas.getContext("2d")?.drawImage(picture, 0, 0);
    picture.close();
  };
  const show = (from: number, count: number, said: string) => {
    lazy?.disconnect();
    lazy = new IntersectionObserver((seen) => {
      for (const one of seen) {
        if (one.isIntersecting) void draw(one.target as HTMLElement);
      }
    }, { rootMargin: "800px" });
    root.replaceChildren();
    root.classList.add("seen");
    root.classList.toggle("seen-sheets", Boolean(sheets?.length));
    if (said) root.append(Object.assign(document.createElement("p"), { className: "seen-cut", textContent: said }));
    for (let number = from; number < from + count; number++) {
      const size = pages[number - 1];
      if (!size) break;
      const page = document.createElement("div");
      page.className = "seen-page";
      page.dataset.page = String(number);
      page.style.aspectRatio = `${size.width} / ${size.height}`;
      page.append(document.createElement("canvas"));
      root.append(page);
      lazy.observe(page);
    }
  };
  root.addEventListener("contextmenu", (event) => event.preventDefault());
  if (sheets?.length && tabs) {
    const choose = (sheet: Sheet) => {
      for (const button of tabs.querySelectorAll("button")) button.setAttribute("aria-selected", String(button.dataset.sheet === sheet.name));
      show(sheet.firstPage, sheet.pages, joinSentences([
        cut?.sheets ? t("seen.sheetsHeld", { count: cut.sheets, shown: sheets.length }) : "",
        sheet.cut ? t("seen.sheetHolds", { rows: t("seen.rows", { count: sheet.cut.rows }), columns: t("seen.columns", { count: sheet.cut.columns }) }) : "",
      ]));
    };
    tabs.replaceChildren(...sheets.map((sheet) => {
      const button = Object.assign(document.createElement("button"), { type: "button", textContent: sheet.name });
      button.setAttribute("role", "tab");
      button.dataset.sheet = sheet.name;
      button.addEventListener("click", () => choose(sheet));
      return button;
    }));
    tabs.setAttribute("role", "tablist");
    tabs.classList.add("seen-tabs");
    tabs.hidden = false;
    choose(sheets.find((sheet) => sheet.active) ?? sheets[0]);
    return;
  }
  show(1, pages.length, cut?.pages ? t("seen.pagesHeld", { count: cut.pages, shown: pages.length }) : "");
}

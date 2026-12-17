// A presentation kept as the original's Download keeps it where the engine
// has no such format of its own in a browser: its words as plain text, and
// the slide shown as a JPEG picture, drawn from the engine's own picture of it;
// the slides chosen alone as a presentation of their own (Make a copy ›
// Selected slides); and a new layout of its theme builder, named as the
// original names one.
import { t } from "../i18n";
import type { Do, Doing } from "./types";

type Shape = { text?: string | null };

/** Plain text (.txt): each slide's words, its boxes in their order, the slides a blank line apart. */
export const slidesText: Do = async ({ run, give }) => {
  const { slides = 0 } = ((await run("file.info")) ?? {}) as { slides?: number };
  const pieces: string[] = [];
  for (let index = 0; index < slides; index += 1) {
    const { shapes = [] } = ((await run("slide.inspect", { index })) ?? {}) as { shapes?: Shape[] };
    pieces.push(shapes.map(({ text }) => text?.trim() ?? "").filter(Boolean).join("\n"));
  }
  give?.(new TextEncoder().encode(`${pieces.join("\n\n")}\n`), "txt");
};

/** JPEG image (.jpg, current slide): the slide shown, as the engine draws it, on white. */
export const slideJpeg: Do = async ({ run, give }) => {
  const { png } = ((await run("file.render", { scale: 2 })) ?? {}) as { png?: string };
  if (!png) return;
  const image = new Image();
  image.src = `data:image/png;base64,${png}`;
  await image.decode();
  const canvas = document.createElement("canvas");
  [canvas.width, canvas.height] = [image.naturalWidth, image.naturalHeight];
  const drawn = canvas.getContext("2d");
  if (!drawn) return;
  drawn.fillStyle = "white";
  drawn.fillRect(0, 0, canvas.width, canvas.height);
  drawn.drawImage(image, 0, 0);
  const jpeg = await new Promise<Blob | null>((done) => canvas.toBlob(done, "image/jpeg", 0.92));
  if (jpeg) give?.(new Uint8Array(await jpeg.arrayBuffer()), "jpg");
};

/** Make a copy › Selected slides: the window, then the file as the engine has it and the slides chosen in the list — or the one shown. */
export const copySelected: Do = ({ run, page }) => page.copySlides?.(async () => {
  const { selection, slides = [] } = ((await run("document.inspect")) ?? {}) as { selection?: { slide?: number; slides?: number[] }; slides?: { id: number; index: number }[] };
  const chosen = slides.filter(({ id }) => selection?.slides?.includes(id)).map(({ index }) => index);
  const { data } = ((await run("file.saveBytes", { format: "pptx" })) ?? {}) as { data?: string };
  if (!data) throw new Error(t("copy.slidesFailed"));
  return { bytes: Uint8Array.from(atob(data), (letter) => letter.charCodeAt(0)), keep: chosen.length ? chosen : [selection?.slide ?? 0] };
});

/** File › Print preview: the pages as the engine prints them, in the layout chosen, kept as a PDF or printed from there. */
export const printPreview: Do = ({ made, give, chips }) => chips?.preview?.(async (printed) => {
  const pdf = await made?.(".pdf", "app.print", printed);
  if (!pdf?.length) throw new Error(t("preview.failed"));
  return pdf;
}, (bytes) => give?.(bytes, "pdf"));

/** A new layout in the theme builder, named as the original names it: Custom layout 1, then 2, past the highest there is. */
export async function newLayout(doing: Doing): Promise<unknown> {
  const { layouts = [] } = ((await doing.run("document.inspect")) ?? {}) as { layouts?: { name?: string }[] };
  const [before, after] = t("builder.layoutName.default", { n: "\u0000" }).split("\u0000");
  const numbers = layouts.map(({ name = "" }) => (name.startsWith(before) && name.endsWith(after) ? Number(name.slice(before.length, name.length - after.length)) : 0));
  return doing.run("master.insertLayout", { name: t("builder.layoutName.default", { n: Math.max(0, ...numbers.filter(Number.isInteger)) + 1 }) });
}

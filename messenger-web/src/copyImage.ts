// Copying a picture itself, as a file's menu offers: put on the clipboard as
// a PNG, the one kind every browser's takes, whatever the file is.
import { copyParts } from "@leafen/shared-web/copyParts";

async function asPNG(address: string): Promise<Blob> {
  const answer = await fetch(address);
  if (!answer.ok) throw new Error(String(answer.status));
  const picture = await createImageBitmap(await answer.blob());
  const canvas = Object.assign(document.createElement("canvas"), { width: picture.width, height: picture.height });
  canvas.getContext("2d")?.drawImage(picture, 0, 0);
  return new Promise((done, failed) => canvas.toBlob((png) => (png ? done(png) : failed(new Error("no picture"))), "image/png"));
}

/** Copies the picture at an address; whether it went. Call it from the press itself. */
export const copyImage = (address: string): Promise<boolean> => copyParts({ "image/png": asPNG(address) });

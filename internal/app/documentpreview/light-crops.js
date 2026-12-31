// A picture a Word document or a deck crops where it draws it (DrawingML's srcRect) stands in the light view (light.js)
// as what the crop leaves of it. docx-preview scales a crop that isn't the same each side about the picture's middle,
// so the picture stands off its place and over the words beside it; pptx-renderer draws a shape filled with a cropped
// picture with all of it shrunk into the shape, the parts cut off showing. So before either reads the file, each use
// that crops a PNG, JPEG or GIF is given a picture of the part it shows, and no crop. What else a use crops — a fill of
// tiles, a picture drawn in its SVG form, another kind of picture, room added beside it — is drawn as it was. An older
// Word picture (VML) is given one the same way. And a photo behind a slide is given without its camera's mark: a browser
// turns a picture behind a page by it whatever its style says, where one in it is drawn as its pixels are (light.css).

const BLIP_FILL = /<(\w+):blipFill\b[^>]*>[\s\S]*?<\/\1:blipFill>/gu;
// An older Word picture (VML) says its crop on the picture itself, each side a fraction, in 65536ths where it ends in f.
const VML_PICTURE = /<v:imagedata\b[^>]*?\/?>/gu;
const VML_CROPS = /\s(?:cropleft|croptop|cropright|cropbottom)="[^"]*"/gu;
const VML_ID = /\br:id="([^"]+)"/u;
const BEHIND = /<p:bg\b[\s\S]*?<\/p:bg>/u;
const CROP = /<a:srcRect\b([^>]*?)\/>/u;
const EMBED = /\br:embed="([^"]+)"/u;
const RELATIONSHIP = /<Relationship\b([^>]*?)\/?>/gu;
const IMAGE = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/image";
const KINDS = { png: "image/png", jpeg: "image/jpeg", jpg: "image/jpeg", jpe: "image/jpeg", gif: "image/gif" };

/** The parts of a kind of file that draw pictures. */
const PARTS = {
  docx: /^word\/(?:document|header\d*|footer\d*|footnotes|endnotes)\.xml$/u,
  pptx: /^ppt\/(?:slides|slideLayouts|slideMasters|notesSlides)\/[^/]+\.xml$/u,
};

const attribute = (attributes, name) => new RegExp(`\\b${name}="([^"]*)"`, "u").exec(attributes)?.[1];

/** What a crop cuts off each side, in thousandths of a percent of the picture's size: left, top, right, bottom. */
function cutsOf(attributes) {
  const sides = ["l", "t", "r", "b"].map((side) => Number(attribute(attributes, side) ?? 0));
  return sides.every((side) => Number.isFinite(side) && side >= 0) && sides.some((side) => side > 0) && sides[0] + sides[2] < 100000 && sides[1] + sides[3] < 100000 ? sides : null;
}

/** What an older Word picture's crop cuts off each side, as cutsOf has it. */
function vmlCutsOf(tag) {
  const side = (name) => {
    const said = attribute(tag, name);
    if (!said) return 0;
    const value = said.endsWith("f") ? Number(said.slice(0, -1)) / 65536 : Number(said);
    return Math.round(value * 100000);
  };
  const sides = ["cropleft", "croptop", "cropright", "cropbottom"].map(side);
  return sides.every((each) => Number.isFinite(each) && each >= 0) && sides.some((each) => each > 0) && sides[0] + sides[2] < 100000 && sides[1] + sides[3] < 100000 ? sides : null;
}

/** A folder's path joined with a target written from it. */
function resolved(folder, target) {
  const parts = (target.startsWith("/") ? target.slice(1) : folder + target).split("/");
  const out = [];
  for (const part of parts) {
    if (part === "..") out.pop();
    else if (part !== "." && part !== "") out.push(part);
  }
  return out.join("/");
}

/**
 * A photo's bytes without its camera's mark of which way up it was held (a JPEG's Exif part), which the browser would turn
 * it by: a file's picture is drawn as its pixels are and turned as the file says (light.css).
 */
function asItsPixels(bytes) {
  for (let at = 2; bytes[0] === 0xff && bytes[1] === 0xd8 && bytes[at] === 0xff && bytes[at + 1] !== 0xda; at += 2 + bytes[at + 2] * 256 + bytes[at + 3]) {
    if (bytes[at + 1] !== 0xe1 || String.fromCharCode(...bytes.subarray(at + 4, at + 8)) !== "Exif") continue;
    const plain = bytes.slice();
    plain[at + 4] = 0;
    return plain;
  }
  return bytes;
}

/** The picture of what a crop leaves of one: its bytes and their kind, or null where it can't be read. */
async function shownPart(bytes, type, [left, top, right, bottom]) {
  const picture = await createImageBitmap(new Blob([asItsPixels(bytes)], { type })).catch(() => null);
  if (!picture) return null;
  const { width, height } = picture;
  const x = Math.round((width * left) / 100000);
  const y = Math.round((height * top) / 100000);
  const wide = width - x - Math.round((width * right) / 100000);
  const high = height - y - Math.round((height * bottom) / 100000);
  if (wide < 1 || high < 1) return null;
  const canvas = Object.assign(document.createElement("canvas"), { width: wide, height: high });
  canvas.getContext("2d").drawImage(picture, x, y, wide, high, 0, 0, wide, high);
  picture.close();
  // A JPEG stays one, kept as fine as it may have been; a PNG, and a GIF's first frame, are kept losslessly.
  const kind = type === "image/jpeg" ? type : "image/png";
  const blob = await new Promise((done) => canvas.toBlob(done, kind, 0.95));
  return blob ? { bytes: new Uint8Array(await blob.arrayBuffer()), kind } : null;
}

/**
 * The file's bytes with each cropped picture given as what it shows (kind "docx" or "pptx"), and a photo behind a slide as
 * its pixels are; the bytes given where it has neither. JSZip is to be loaded (light-ready.js).
 */
export async function picturesAsShown(data, kind) {
  const zip = await globalThis.JSZip.loadAsync(data);
  const names = new Set(Object.keys(zip.files));
  // The pictures made, by the picture and its crop: each once, however many uses or parts crop it so.
  const pictures = new Map();
  const pictureOf = (media, ext, cuts) => {
    const key = `${media}|${cuts.join(",")}`;
    if (!pictures.has(key)) {
      pictures.set(key, (async () => {
        const shown = await shownPart(await zip.file(media).async("uint8array"), KINDS[ext], cuts);
        if (!shown) return null;
        const own = shown.kind === "image/png" ? "png" : ext;
        let at = pictures.size;
        let path;
        do path = `${media.slice(0, media.lastIndexOf("/") + 1)}leafen-shown-${at++}.${own}`;
        while (names.has(path));
        names.add(path);
        zip.file(path, shown.bytes);
        return { path, own };
      })());
    }
    return pictures.get(key);
  };
  let changed = false;
  let pngMade = false;
  for (const name of [...names].filter((each) => PARTS[kind].test(each))) {
    const xml = await zip.file(name).async("string");
    const behind = EMBED.exec(BEHIND.exec(xml)?.[0] ?? "")?.[1];
    if (!behind && !xml.includes("srcRect")) continue;
    const folder = name.slice(0, name.lastIndexOf("/") + 1);
    const relsName = `${folder}_rels/${name.slice(folder.length)}.rels`;
    let rels = await zip.file(relsName)?.async("string");
    if (!rels) continue;
    const targets = new Map();
    for (const [, attributes] of rels.matchAll(RELATIONSHIP)) {
      const id = attribute(attributes, "Id");
      const target = attribute(attributes, "Target");
      if (id && target && attribute(attributes, "TargetMode") !== "External") targets.set(id, target);
    }
    const ground = targets.has(behind) && zip.file(resolved(folder, targets.get(behind)));
    if (ground) {
      const bytes = await ground.async("uint8array"), plain = asItsPixels(bytes);
      if (plain !== bytes) {
        zip.file(ground.name, plain);
        changed = true;
      }
    }
    // What each use that crops is drawn from instead, by the use as written; made first, as making a picture waits.
    const instead = new Map();
    const related = new Map();
    const said = [...xml.matchAll(BLIP_FILL)].map(([block]) => [block, false]).concat([...xml.matchAll(VML_PICTURE)].map(([tag]) => [tag, true]));
    for (const [block, vml] of said) {
      if (instead.has(block) || /<a:tile\b|svgBlip/u.test(block)) continue;
      const crop = !vml && CROP.exec(block);
      const cuts = vml ? vmlCutsOf(block) : crop && cutsOf(crop[1]);
      const id = (vml ? VML_ID : EMBED).exec(block)?.[1];
      const target = id && targets.get(id);
      if (!cuts || !target) continue;
      const media = resolved(folder, target);
      const ext = media.slice(media.lastIndexOf(".") + 1).toLowerCase();
      if (!KINDS[ext] || !zip.file(media)) continue;
      const made = await pictureOf(media, ext, cuts);
      if (!made) continue;
      if (!related.has(made.path)) {
        const newId = `rIdLeafenShown${related.size + 1}`;
        rels = rels.replace("</Relationships>", `<Relationship Id="${newId}" Type="${IMAGE}" Target="${target.replace(/[^/]+$/u, made.path.slice(made.path.lastIndexOf("/") + 1))}"/></Relationships>`);
        related.set(made.path, newId);
      }
      if (made.own === "png" && ext !== "png") pngMade = true;
      instead.set(block, related.get(made.path));
    }
    if (!instead.size) continue;
    zip.file(name, xml
      .replace(BLIP_FILL, (block) => (instead.has(block) ? block.replace(EMBED, `r:embed="${instead.get(block)}"`).replace(CROP, "") : block))
      .replace(VML_PICTURE, (tag) => (instead.has(tag) ? tag.replace(VML_ID, `r:id="${instead.get(tag)}"`).replace(VML_CROPS, "") : tag)));
    zip.file(relsName, rels);
    changed = true;
  }
  if (!changed) return data;
  // A GIF made a PNG needs its kind named where the file names its kinds.
  const contentTypes = zip.file("[Content_Types].xml");
  if (pngMade && contentTypes) {
    const said = await contentTypes.async("string");
    if (!/<Default\b[^>]*\bExtension="png"/iu.test(said)) zip.file("[Content_Types].xml", said.replace("<Default ", '<Default Extension="png" ContentType="image/png"/><Default '));
  }
  return zip.generateAsync({ type: "uint8array", compression: "STORE" });
}

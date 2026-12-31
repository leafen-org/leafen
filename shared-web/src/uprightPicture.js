// A photo the right way up by its pixels. A phone keeps one as its camera was held and marks beside it which way up it
// is (a JPEG's Exif orientation): a browser shows it turned by the mark, but the engines that put a picture into a file
// take the pixels alone, as do the programs that open the file, so it lay on its side in both. So one is turned here
// before an engine has it. A picture without a mark, or marked upright, is given back as it came, to the byte.
//
// A plain script that leaves its one name on globalThis, not a module, as keptClipboard.js is: the page, an editor's
// package and a frame whose own scripts are plain take the same one.
(() => {
  /** Where each mark has the picture's first corner go: a canvas's transform, by the width and height the pixels have. */
  const turns = {
    2: (wide) => [-1, 0, 0, 1, wide, 0],
    3: (wide, high) => [-1, 0, 0, -1, wide, high],
    4: (wide, high) => [1, 0, 0, -1, 0, high],
    5: () => [0, 1, 1, 0, 0, 0],
    6: (wide, high) => [0, 1, -1, 0, high, 0],
    7: (wide, high) => [0, -1, -1, 0, high, wide],
    8: (wide) => [0, -1, 1, 0, 0, wide],
  };
  /** The mark stands in one of a JPEG's first parts, each of which is at most this long. */
  const headBytes = 256 * 1024;
  /** How fine a turned photo is kept, and how many times one too large for the browser to draw is made smaller. */
  const fine = 0.92, smaller = 0.7, tries = 5;

  /** A JPEG's mark and where its part begins in the bytes; null where it has none. */
  function markIn(bytes) {
    const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
    if (bytes.length < 4 || view.getUint16(0) !== 0xffd8) return null;
    for (let at = 2; at + 4 <= bytes.length && bytes[at] === 0xff && bytes[at + 1] !== 0xda; at += 2 + view.getUint16(at + 2)) {
      if (bytes[at + 1] !== 0xe1 || at + 18 > bytes.length || view.getUint32(at + 4) !== 0x45786966) continue;
      const tiff = at + 10, little = view.getUint16(tiff) === 0x4949;
      const list = tiff + view.getUint32(tiff + 4, little);
      if (list + 2 > bytes.length) return null;
      for (let entry = list + 2, left = view.getUint16(list, little); left > 0 && entry + 12 <= bytes.length; left--, entry += 12) {
        if (view.getUint16(entry, little) === 0x0112) return { mark: view.getUint16(entry + 8, little), part: at + 4 };
      }
      return null;
    }
    return null;
  }

  const drawn = (canvas) => new Promise((done) => canvas.toBlob(done, "image/jpeg", fine));

  async function turned(file, { mark, part }) {
    // Its pixels as they are, in every browser: one that no longer finds the mark turns nothing itself.
    const picture = await createImageBitmap(new Blob([file.slice(0, part), new Uint8Array(1), file.slice(part + 1)], { type: "image/jpeg" }));
    const { width: wide, height: high } = picture, across = mark > 4;
    try {
      for (let scale = 1, left = tries; left > 0; left--, scale *= smaller) {
        const [width, height] = (across ? [high, wide] : [wide, high]).map((side) => Math.max(1, Math.round(side * scale)));
        const canvas = Object.assign(document.createElement("canvas"), { width, height }), on = canvas.getContext("2d");
        on?.scale(width / (across ? high : wide), height / (across ? wide : high));
        on?.transform(...turns[mark](wide, high));
        on?.drawImage(picture, 0, 0);
        // A canvas past what the browser draws, as a tablet's, stays empty, where a JPEG has no pixel that lets through.
        if (on?.getImageData(width >> 1, height >> 1, 1, 1).data[3] === 255) return await drawn(canvas);
      }
      return null;
    } finally {
      picture.close();
    }
  }

  /** The picture the right way up, a File where it was one; the very one given where there is nothing to turn, or it can't be. */
  async function picture(file) {
    try {
      const found = markIn(new Uint8Array(await file.slice(0, headBytes).arrayBuffer()));
      const made = found && turns[found.mark] ? await turned(file, found) : null;
      if (!made) return file;
      return file instanceof File ? new File([made], file.name, { type: made.type, lastModified: file.lastModified }) : made;
    } catch {
      return file;
    }
  }

  const told = new WeakSet();
  /** Hears, before who asked, a file chooser's `change`: has it told again with the photos chosen upright. */
  function chosen(event) {
    const { target } = event;
    if (told.has(event) || !(target instanceof HTMLInputElement) || target.type !== "file") return;
    const files = [...target.files ?? []];
    if (!files.some(({ type }) => type === "image/jpeg")) return;
    event.stopImmediatePropagation();
    void Promise.all(files.map(picture)).then((upright) => {
      if (upright.some((one, at) => one !== files[at])) {
        const put = new DataTransfer();
        for (const one of upright) put.items.add(one);
        target.files = put.files;
      }
      const again = new Event("change", { bubbles: true });
      told.add(again);
      target.dispatchEvent(again);
    });
  }

  globalThis.leafenUpright = { picture, chosen };
})();

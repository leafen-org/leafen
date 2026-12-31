import { readFileSync } from "node:fs";
import { resolve } from "node:path";

// What unpacks the pictures a scanner puts into a PDF — JPEG 2000 and JBIG2 —
// is WebAssembly, which the page's policy lets none run
// (internal/app/document_policy.go), so their places in a PDF shown in a page
// were blank. pdf.js brings each as a plain script too and reads it from a
// folder it is told, by a name of its own: the build carries the two at an
// address that changes with pdf.js, and the page is given the folder
// (__LEAFEN_PDF_PICTURE_SCRIPTS__, read by src/components/editor/PdfPages.tsx).
// A page reads one only for a PDF holding such a picture. They are the page's
// own files, not the server's, as its pdf.js is: an app's page runs no code of
// the server it works with.
const SCRIPTS = ["openjpeg_nowasm_fallback.js", "jbig2_nowasm_fallback.js"];

export function pdfPictureScripts(webRoot) {
  const pdfjs = resolve(webRoot, "node_modules/pdfjs-dist");
  const folder = `assets/pdfjs-${JSON.parse(readFileSync(resolve(pdfjs, "package.json"), "utf8")).version}`;
  return {
    name: "leafen-pdf-picture-scripts",
    config(_config, { command }) {
      // While developing, the package's own folder is served.
      return { define: { __LEAFEN_PDF_PICTURE_SCRIPTS__: JSON.stringify(command === "build" ? `/${folder}/` : "/node_modules/pdfjs-dist/wasm/") } };
    },
    generateBundle() {
      for (const name of SCRIPTS) {
        this.emitFile({ type: "asset", fileName: `${folder}/${name}`, source: readFileSync(resolve(pdfjs, "wasm", name)) });
      }
    },
  };
}

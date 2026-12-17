import { readdirSync, rmSync } from "node:fs";
import { basename, dirname, join } from "node:path";

// What a build carries, for an app that carries only some of the screens'
// parts: the phone apps each carry the shared frame and their own service
// alone, built from the same screens with two values. Unset, the build
// carries everything, as the server and the desktop app take it.
//
//   LEAFEN_LOCALE_BUNDLES  the language bundles (locales/<language>/<bundle>.json)
//                          the build keeps, comma-separated, or "all"; each
//                          other bundle is built empty, so its words fall
//                          back to their keys and its language chunk shrinks.
//   LEAFEN_DOCUMENT_FONTS  "off" leaves the documents' own faces (the serif and
//                          the monospace, fonts/leafen/serif*·mono*) out of the
//                          build: an app that shows no document draws none of
//                          them, and the screens' own faces stay.

/** The bundles a build keeps, or null for all of them. */
function keptBundles() {
  const named = (process.env.LEAFEN_LOCALE_BUNDLES ?? "").trim();
  if (named === "" || named === "all") return null;
  return new Set(named.split(",").map((bundle) => bundle.trim()).filter(Boolean));
}

/** Builds each language bundle the build doesn't keep empty. */
export function carriedLocaleBundles() {
  const kept = keptBundles();
  return {
    name: "leafen-carried-locale-bundles",
    apply: "build",
    enforce: "pre",
    load(id) {
      if (!kept) return null;
      const file = id.split("?")[0];
      if (!file.endsWith(".json") || basename(dirname(dirname(file))) !== "locales") return null;
      const bundle = basename(file, ".json");
      return bundle === "_meta" || kept.has(bundle) ? null : "{}";
    },
  };
}

/** Takes the documents' own faces out of a finished build, where it carries none. */
export function carriedDocumentFaces() {
  return {
    name: "leafen-carried-document-faces",
    apply: "build",
    // Before the service worker's list of the build's files is written.
    writeBundle: {
      order: "pre",
      sequential: true,
      handler(options) {
        if ((process.env.LEAFEN_DOCUMENT_FONTS ?? "").trim() !== "off" || !options.dir) return;
        const faces = join(options.dir, "fonts", "leafen");
        let names = [];
        try {
          names = readdirSync(faces);
        } catch {
          return;
        }
        for (const name of names) {
          if (/^(?:serif|mono)[.-]/u.test(name)) rmSync(join(faces, name));
        }
      },
    },
  };
}

import type { PostProcessorModule } from "i18next";
import { appReadsFromRight } from "@/lib/textDirection";

// A size a line's words hold as written ("5 MB", "0.5 GB", "32 KB") is set
// apart as a left-to-right run where the app reads from the right, as the one
// size formatter sets apart a size it writes (components/database/files.ts
// formatFileSize): an Arabic, Hebrew or Persian line shows "5 MB", where the
// line's own direction put the unit first ("MB 5"). A size already set apart
// — the formatter's, given as a value — is left as it is; a unit written in
// the language's own letters reads its own way and is left too.
const SIZE = /(?<![⁦\p{Nd}.,٫])\p{Nd}+(?:[.,٫]\p{Nd}+)?[  ]?[KMGT]i?B(?![A-Za-z])/gu;

export const isolateSizes: PostProcessorModule = {
  type: "postProcessor",
  name: "isolateSizes",
  process: (value: string) => appReadsFromRight() ? value.replace(SIZE, (size) => `⁦${size}⁩`) : value,
};

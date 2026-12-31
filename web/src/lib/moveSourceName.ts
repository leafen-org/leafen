import i18next from "i18next";

import { LEAFEN_FILE_TOOL } from "./bundleSourceWords";
import { appText } from "./leafenAppWords";

/**
 * What a move comes from, named in the screen's language; "" for a move from
 * Notion. The server's `source` is the name in the account's Korean or
 * English, or, in a notice, as it was when the move was made: a Leafen file
 * is the screen's word for one, and another tool's bundle what its app names
 * the tool — its card under "다른 도구에서 가져오기", which the words send the
 * person back to. An app that is gone leaves the name the source kept.
 */
export function moveSourceName(from: { source?: string; sourceTool?: string; sourceNames?: Record<string, string> } | null | undefined): string {
  if (!from?.source) return "";
  if (from.sourceTool === LEAFEN_FILE_TOOL) return i18next.t("importDialog:archive.sourceName");
  return from.sourceNames ? appText(from.sourceNames, i18next.language) : from.source;
}

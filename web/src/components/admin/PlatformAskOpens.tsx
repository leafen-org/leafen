import { useTranslation } from "react-i18next";
import { askedSentences } from "./PlatformAppAsks";
import type { PlatformAskedLine } from "./platformAskedApi";

/** What allowing a request opens to its app, in the words its install's review has for it. */
export function PlatformAskOpens({ lines }: { lines: readonly PlatformAskedLine[] }) {
  const { t } = useTranslation("serverConsole");
  return lines.flatMap((line) => askedSentences(line, t).map((each, at) => <span key={`${line.kind}-${at}`}>{each} </span>));
}

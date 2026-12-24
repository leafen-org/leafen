// At a window's head, before its ✕: takes it out of the page into a browser
// window of its own (takeOut.ts).
import * as I from "../icons";
import type { Words } from "../words";

export function ApartButton({ t, onPress }: { t: Words; onPress: () => void }) {
  return <button type="button" className="m-icon-button m-apart-button" aria-label={t("openInNewWindow")} title={t("openInNewWindow")} onClick={onPress}><I.OpenInNew size={18} /></button>;
}

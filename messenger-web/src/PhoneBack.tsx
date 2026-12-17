// The way back to the list on a phone, at the head of what was opened.
import * as I from "./icons";
import { goOut, useNarrow } from "./phone";
import type { Words } from "./words";

export function PhoneBack({ t, onClick }: { t: Words; onClick?: () => void }) {
  if (!useNarrow()) return null;
  return <button type="button" className="m-icon-button m-phone-back" aria-label={t("back")} onClick={onClick ?? goOut}><I.ArrowLeft size={20} /></button>;
}

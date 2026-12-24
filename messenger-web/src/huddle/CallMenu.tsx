// What a call button's ▾ opens, over a person's name and in a conversation's
// header alike: the call begun, joined or brought up, and its link copied.
import * as I from "../icons";
import { MenuParts } from "../MenuParts";
import { Under } from "../Under";
import type { Word, Words } from "../words";

export function CallMenu({ t, word, onCall, onCopy, onClose }: { t: Words; word: Word; onCall: () => void; onCopy: () => void; onClose: () => void }) {
  return (
    <Under label={t("huddle")} role="menu" className="m-call-menu" onClose={onClose}>
      <MenuParts t={t} menu="calling" rows={{
        call: (
          <button type="button" role="menuitem" onClick={() => (onClose(), onCall())}>
            <I.Headphones size={18} />
            <span>{t(word)}</span>
          </button>
        ),
        "copy-link": (
          <button type="button" role="menuitem" onClick={() => (onClose(), onCopy())}>
            <I.LinkIcon size={18} />
            <span>{t("huddleCopyLink")}</span>
          </button>
        ),
      }} />
    </Under>
  );
}

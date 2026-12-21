// The clip window's ✧, as Slack's: what stands behind the person — the room
// blurred ("배경 흐리게 하기", ✓ while it is), or a picture of their own
// ("배경 이미지 업로드") — changed at once, even while recording
// (huddle/background.ts).
import { useRef, useState } from "react";

import type { Backdrop } from "./huddle/background";
import * as I from "./icons";
import { Under } from "./Under";
import type { Words } from "./words";

export function ClipBackdrop(props: { t: Words; backdrop: Backdrop; onBackdrop: (next: Backdrop) => void }) {
  const { t, backdrop } = props;
  const [open, setOpen] = useState(false);
  const file = useRef<HTMLInputElement>(null);
  return (
    <span className="m-menu-holder">
      <button type="button" aria-label={t("clipBackground")} title={t("clipBackground")} aria-expanded={open} onClick={() => setOpen(!open)}>
        <I.Sparkle size={18} />
      </button>
      {open && (
        <Under label={t("clipBackground")} onClose={() => setOpen(false)}>
          <button type="button" role="menuitemcheckbox" aria-checked={backdrop === "blur"} onClick={() => (setOpen(false), props.onBackdrop(backdrop === "blur" ? "" : "blur"))}>
            <span>{t("blurBackground")}</span>
            {backdrop === "blur" && <I.Check size={16} />}
          </button>
          <button type="button" role="menuitemcheckbox" aria-checked={typeof backdrop === "object"} onClick={() => (setOpen(false), file.current?.click())}>
            <span>{t("uploadBackground")}</span>
            {typeof backdrop === "object" && <I.Check size={16} />}
          </button>
        </Under>
      )}
      <input
        ref={file}
        type="file"
        accept="image/*"
        hidden
        onChange={(event) => {
          const picked = event.target.files?.[0];
          event.target.value = "";
          if (picked) props.onBackdrop({ image: URL.createObjectURL(picked) });
        }}
      />
    </span>
  );
}

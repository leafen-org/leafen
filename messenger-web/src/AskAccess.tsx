// Asking a canvas's or a list's owner for more of it (files.access.request), who
// hears of it from the messenger's bot with a button to grant it. One the
// reader can't open — gone, or never given them — offers to ask for access:
// asked, it says so; one gone for good says it can't be found; one the reader
// was given since is opened again. One they may only view says so at its top,
// "View only", which offers to ask for edit access and, a canvas, for comment
// only access; asking again reminds its owner.
import { useState } from "react";

import { callMethod } from "./api";
import { acted, sayDone, sayWhy } from "./act";
import * as I from "./icons";
import { Under } from "./Under";
import type { Words } from "./words";

/** What the reader of a canvas or a list may ask more of. */
export type AskedLevel = "write" | "comment";

/** "View only" at a canvas's or a list's top, offering to ask for more. */
export function ViewOnly({ t, file, levels }: { t: Words; file: string; levels: AskedLevel[] }) {
  const [open, setOpen] = useState(false);
  const ask = (level: AskedLevel) => {
    setOpen(false);
    void acted("files.access.request", { file, access_level: level }).then((answer) => answer.ok && sayDone(t("accessAskedOwner")));
  };
  return (
    <span className="m-view-only">
      <button type="button" className="m-outline m-small" aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}>
        {t("canvasReadOnly")} <I.Caret size={10} />
      </button>
      {open && (
        <Under label={t("canvasReadOnly")} onClose={() => setOpen(false)}>
          {/* What one may do, over the asks. */}
          <p className="m-menu-note">{t("viewOnlyNote")}</p>
          {levels.map((level) => (
            <button key={level} type="button" role="menuitem" onClick={() => ask(level)}>{t(level === "write" ? "accessAskEdit" : "accessAskComment")}</button>
          ))}
        </Under>
      )}
    </span>
  );
}

export function AskAccess({ t, file, shut, onOpen }: { t: Words; file: string; shut: string; onOpen: () => void }) {
  const [state, setState] = useState<"" | "asking" | "asked" | "gone">("");
  const ask = async () => {
    if (state) return;
    setState("asking");
    const answer = await callMethod("files.access.request", { file });
    if (answer.ok) return setState("asked");
    if (answer.error === "already_has_access") return onOpen();
    if (answer.error === "file_not_found") return setState("gone");
    setState("");
    sayWhy(answer.error);
  };
  return (
    <div className="m-ask-access">
      <p className="m-empty">{state === "gone" ? t("accessAskGone") : shut}</p>
      {state === "asked" ? (
        <p className="m-dim" role="status">{t("accessAsked")}</p>
      ) : state !== "gone" && (
        <button type="button" className="m-green" aria-busy={state === "asking"} disabled={state === "asking"} onClick={() => void ask()}>{t("accessAsk")}</button>
      )}
    </div>
  );
}

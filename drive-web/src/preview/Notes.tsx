// What the preview says over a file: that it may do harm, and what whoever
// made it holds back of it, saving it for distribution — a Hangul file's
// copying or printing, which the preview's tools do without then.
import { useCallback, useEffect, useState } from "react";
import type { HangulHeld } from "@leafen/shared-web/hangulShut";
import { heldSaid } from "@leafen/shared-web/officeReadingWords";
import { riskWords } from "../files/risky";
import { Icon } from "../icons";
import type { Tools } from "./kinds";

type Risk = Parameters<typeof riskWords>[0];

export function Notes({ risk, held }: { risk: Risk | null; held: string }) {
  return (
    <>
      {risk && (
        <p className="pv-risk" role="alert">
          <Icon name="warning" size={18} /> {riskWords(risk)}
        </p>
      )}
      {held && <p className="pv-held" role="note">{held}</p>}
    </>
  );
}

/** What is held back of the file shown (viewer.ts onHeld): the words for it, and the tools less it. */
export function useHeld(id: string | undefined): { onHeld: (held: HangulHeld | null) => void; said: string; less: (tools: Tools) => Tools } {
  const [held, setHeld] = useState<{ of?: string; back: HangulHeld; said: string } | null>(null);
  const onHeld = useCallback((back: HangulHeld | null) => setHeld(back && { of: id, back, said: "" }), [id]);
  const now = held?.of === id ? held : null;
  const back = now?.back ?? null;
  useEffect(() => {
    if (!back) return;
    let live = true;
    void heldSaid(document.documentElement.lang, back).then((said) => live && setHeld((was) => (was?.back === back ? { ...was, said } : was)));
    return () => void (live = false);
  }, [back]);
  return {
    onHeld, said: now?.said ?? "",
    // Printing stands there and can't be pressed; a comment is on a part of a page drawn out, not on words picked.
    less: (tools) => ({ ...tools, print: tools.print && back?.printing ? "held" : tools.print, select: tools.select === "text" && back?.copying ? "area" : tools.select }),
  };
}

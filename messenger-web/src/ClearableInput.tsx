// A field a window asks a name in: what it holds is chosen whole as it opens,
// so typing takes its place, and while it holds something its end empties it.
import { useEffect, useRef } from "react";

import * as I from "./icons";
import type { Words } from "./words";

export function ClearableInput(o: { t: Words; id: string; value: string; placeholder?: string; onChange: (value: string) => void }) {
  const field = useRef<HTMLInputElement>(null);
  useEffect(() => (field.current?.focus(), field.current?.select()), []);
  return (
    <div className="m-name-field">
      <input ref={field} id={o.id} value={o.value} maxLength={80} placeholder={o.placeholder} onChange={(event) => o.onChange(event.target.value)} />
      {o.value && (
        <button type="button" className="m-name-clear" aria-label={o.t("clearAll")} title={o.t("clearAll")} onClick={() => (o.onChange(""), field.current?.focus())}>
          <I.Clear size={18} filled />
        </button>
      )}
    </div>
  );
}

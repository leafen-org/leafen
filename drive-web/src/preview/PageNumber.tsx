// The number of the page being read, in a field: another typed in it goes there.
import { useState } from "react";
import { t } from "../i18n";

export function PageNumber({ pages, onGo }: { pages: { at: number; count: number }; onGo: (page: number) => void }) {
  const [typed, setTyped] = useState<string | null>(null);
  return (
    <input
      value={typed ?? String(pages.at + 1)}
      inputMode="numeric"
      aria-label={t("preview.pageOf", { at: pages.at + 1, count: pages.count })}
      onFocus={(event) => event.target.select()}
      onChange={(event) => setTyped(event.target.value.replace(/\D/g, ""))}
      onBlur={() => setTyped(null)}
      onKeyDown={(event) => {
        event.stopPropagation();
        if (event.key === "Enter" && typed) {
          onGo(Math.max(1, Math.min(pages.count, Number(typed))) - 1);
          event.currentTarget.blur();
        }
        if (event.key === "Escape") event.currentTarget.blur();
      }}
    />
  );
}

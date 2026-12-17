// 환경설정 › 고급 "잠재적인 악성 링크에 대해 경고 메시지 표시하기": a link whose
// shown words name another address than the one it opens is asked about
// before it opens. No outside list of threats is asked — the server tells no
// one what its people open — so this is the one sign looked for.
import { useEffect, useState } from "react";
import { Confirm } from "./Confirm";
import { prefNow } from "./myPrefs";
import type { Words } from "./words";

/** The address a link's shown words name, when they read as one. */
function shownHost(words: string): string | null {
  const text = words.trim();
  if (!/^(https?:\/\/)?([a-z0-9-]+\.)+[a-z]{2,}(:\d+)?([/?#]\S*)?$/i.test(text)) return null;
  try {
    return new URL(/^https?:\/\//i.test(text) ? text : `https://${text}`).host.toLowerCase().replace(/^www\./, "");
  } catch {
    return null;
  }
}

/** Whether a link's shown words name another address than it opens. */
export function misleading(words: string, href: string): boolean {
  const shown = shownHost(words);
  if (!shown) return false;
  try {
    const opens = new URL(href);
    if (opens.protocol !== "http:" && opens.protocol !== "https:") return false;
    return opens.host.toLowerCase().replace(/^www\./, "") !== shown;
  } catch {
    return false;
  }
}

export function LinkGuard({ t }: { t: Words }) {
  const [asked, setAsked] = useState<{ words: string; href: string } | null>(null);
  useEffect(() => {
    const look = (event: MouseEvent) => {
      if (event.button === 2) return;
      const link = (event.target as Element | null)?.closest?.("a[href]") as HTMLAnchorElement | null;
      // Links in messages, wherever they are drawn.
      if (!link || !link.closest("[data-ts]") || prefNow("link_warning") === "false") return;
      const words = link.textContent ?? "";
      if (!misleading(words, link.href)) return;
      event.preventDefault();
      event.stopPropagation();
      setAsked({ words: words.trim(), href: link.href });
    };
    // A middle button's press opens a link too.
    for (const press of ["click", "auxclick"] as const) document.addEventListener(press, look, true);
    return () => {
      for (const press of ["click", "auxclick"] as const) document.removeEventListener(press, look, true);
    };
  }, []);
  if (!asked) return null;
  return (
    <Confirm
      t={t}
      title={t("linkWarnTitle")}
      help={t("linkWarnBody")}
      yes={t("linkWarnOpen")}
      onClose={() => setAsked(null)}
      onYes={() => (window.open(asked.href, "_blank", "noopener,noreferrer"), setAsked(null))}
    >
      <p className="m-link-warn"><span>{t("linkWarnShown")}</span> <strong>{asked.words}</strong></p>
      <p className="m-link-warn"><span>{t("linkWarnOpens")}</span> <strong>{asked.href}</strong></p>
    </Confirm>
  );
}

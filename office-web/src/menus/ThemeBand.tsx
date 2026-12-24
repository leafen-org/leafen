// The band over the slide while a presentation's theme builder is open (View › Theme builder): over the list of the
// theme and its layouts, the theme's name; over the slide, what is being edited — the theme, or one of its layouts
// —, how many of the slides use it, Rename, and at its end the close that goes back to the slides. The engine draws
// its own Slide Master view under it, a band's height lower (theme-band.css).
import { useEffect, useState } from "react";
import { CloseIcon } from "@leafen/shared-web/icons";
import { t } from "../i18n";
import type { Built } from "./here";
import "./theme-band.css";
import type { Do, Here } from "./types";

/** How many of the slides use what is being edited. */
function usage({ used, all }: Built): string {
  if (used === all) return t("builder.usedByAll");
  return t("builder.usedBy", { n: used, count: used });
}

export function ThemeBand({ stage, here, onDo }: { stage: HTMLElement; here: Here; onDo: (act: Do) => void }) {
  const built = here.view.built as Built | undefined;
  // Pressed, the close takes the band away on the next frame; the engine's own word on its view follows.
  const [closing, setClosing] = useState(false);
  useEffect(() => {
    if (closing) return;
    stage.dataset.themeBuilder = "";
    return () => void delete stage.dataset.themeBuilder;
  }, [stage, closing]);
  if (closing) return null;
  const width = typeof here.view.thumbsWidth === "number" ? Math.round(here.view.thumbsWidth) : 236;
  const close = () => {
    setClosing(true);
    onDo((doing) => doing.run("view.closeMaster").catch(() => setClosing(false)));
  };
  // The layout or the theme being edited is renamed in a small window: a theme's name is its master's.
  const rename = () => {
    if (!built) return;
    const { layout, theme, at } = built;
    onDo((doing) => doing.ask(layout === null ? {
      title: "builder.renameTheme",
      fields: [{ name: "name", label: "builder.themeName", value: theme }],
      press: "ask.ok",
      then: ({ name }) => doing.run("master.rename", { name, master: at.master }),
    } : {
      title: "builder.renameLayout",
      fields: [{ name: "name", label: "builder.layoutName", value: layout }],
      press: "ask.ok",
      then: ({ name }) => doing.run("master.renameLayout", { name, master: at.master, layout: at.layout }),
    }));
  };
  return (
    // Pressed, its buttons leave the keys with the slide, as the toolbar's do (ToolBar.tsx). Laid from the left in every
    // language, as the engine lays the list its first part stands over; its words read their own way.
    <div dir="ltr" className="theme-band" onPointerDown={(event) => event.preventDefault()}>
      <div dir="auto" className="theme-band-name" style={{ inlineSize: `${width}px` }}>{built?.theme}</div>
      <div className="theme-band-editing">
        {built && (
          <>
            <span dir="auto" className="theme-band-what">{t("builder.editing", { theme: built.theme, what: built.layout ?? t("builder.theme") })}</span>
            <span dir="auto" className="theme-band-usage">{usage(built)}</span>
            <button type="button" className="theme-band-rename" onClick={rename}>{t("menu.rename")}</button>
          </>
        )}
        <button type="button" className="theme-band-close" aria-label={t("builder.close")} title={t("builder.close")} onClick={close}>
          <CloseIcon size={18} />
        </button>
      </div>
    </div>
  );
}

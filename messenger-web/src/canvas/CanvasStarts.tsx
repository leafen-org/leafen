// What an empty canvas offers under its first line, dashed cards while nothing
// is written below the title: "템플릿 찾아보기", whose template, once picked in
// the gallery (TemplateGallery.tsx), fills this canvas — its title, cover and
// content; ours, its title and content. (No card writes it by AI: the messenger
// has none of its own.)
import { useState } from "react";

import { CanvasTemplates } from "../TemplateGallery";
import { canvasFromTemplate } from "./builtInTemplates";
import * as I from "../icons";
import type { Words } from "../words";
import "./canvasStart.css";

// onFill: what comes of it is the reader's own doing, no news to them.
export function CanvasStarts(props: { t: Words; id: string; names: Record<string, string>; onFill: () => void }) {
  const { t } = props;
  const [picking, setPicking] = useState(false);
  return (
    <div className="m-canvas-starts">
      <button type="button" className="m-canvas-start" onClick={() => setPicking(true)}>
        <span className="m-canvas-start-mark"><I.Copy size={17} /></span>
        <span className="m-canvas-start-words">
          <strong>{t("browseTemplates")}</strong>
          <small>{t("browseTemplatesFrom", { name: t("systemName") })}</small>
        </span>
      </button>
      {picking && (
        <CanvasTemplates
          t={t}
          names={props.names}
          except={props.id}
          onClose={() => setPicking(false)}
          onPick={(template) => {
            setPicking(false);
            props.onFill();
            void canvasFromTemplate(t, template, { into: props.id });
          }}
        />
      )}
    </div>
  );
}

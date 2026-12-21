// The workspace's icon, put on or taken off: in its details and in the
// customize page's own tab, as Slack has it in both.
import { useEffect, useRef, useState } from "react";

import { callMethod } from "./adminCalls";
import { whyWords } from "../FailedLine";
import type { Words } from "../words";
import { WorkspaceIcon } from "../ui";

// The workspace is the one the pages are of (place).
export function WorkspaceIconPart({ t, place, workspace, upload }: { t: Words; place: string; workspace: string; upload: string }) {
  const [pictured, setPictured] = useState(false);
  const [why, setWhy] = useState("");
  const picker = useRef<HTMLInputElement>(null);
  useEffect(() => {
    void callMethod("admin.teams.settings.info", { team_id: place }).then((answer) => {
      if (!answer.ok) return setWhy(answer.error);
      setPictured(!(answer.team as { icon?: { image_default?: boolean } }).icon?.image_default);
    });
  }, [place]);
  const setIcon = async (file?: File) => {
    const form = new FormData();
    form.append("team_id", place);
    if (file) form.append("image", file);
    else form.append("clear", "true");
    const answer = await callMethod("admin.teams.settings.setIcon", form);
    if (answer.ok) setPictured(Boolean(file));
    else setWhy(answer.error);
  };
  return (
    <>
      <span className="m-admin-icon">
        <span className="m-workspace-icon"><WorkspaceIcon workspace={workspace} /></span>
        <button type="button" className="m-plain" onClick={() => picker.current?.click()}>{upload}</button>
        {pictured && <button type="button" className="m-plain" onClick={() => void setIcon()}>{t("delete")}</button>}
      </span>
      <input ref={picker} type="file" accept="image/png,image/jpeg,image/gif,image/webp" hidden
        onChange={(event) => (event.target.files?.[0] && void setIcon(event.target.files[0]), (event.target.value = ""))} />
      {why && <p className="m-kit-wrong" role="alert">{whyWords(t, why)}</p>}
    </>
  );
}

// Insert › Image › By URL, as the original's window: an image's address
// pasted, the picture read from it shown in the field's place — or, where
// there is none to read, the original's words under the field —, then put in
// the file. Most sites give no other page leave to read their pictures, so
// the server reads it for the person, as it reads one copied to the
// clipboard: public addresses alone, a picture alone, no SVG
// (internal/app/outside_image_route.go).
import { useEffect, useState } from "react";
import { CloseIcon } from "@leafen/shared-web/icons";
import { API_ROOT, fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { base64Of } from "./base64";
import { t } from "./i18n";
import type { Picture } from "./menus/types";
import "./picture-windows.css";

/** The name a picture at an address goes by: its file's, else a plain one. */
function nameOf(address: string): string {
  try {
    return decodeURIComponent(new URL(address).pathname.split("/").pop() ?? "") || "image";
  } catch {
    return "image";
  }
}

type Read = { shown: string; picture: Picture } | "reading" | "failed" | null;

export function UrlPicture({ onPicked, onClose }: { onPicked: (picture: Picture) => void; onClose: () => void }) {
  const [address, setAddress] = useState("");
  const [read, setRead] = useState<Read>(null);
  useEffect(() => {
    const wanted = address.trim();
    setRead(null);
    if (!wanted) return;
    const asked = new AbortController();
    let shown = "";
    // Read once the address stops changing under the keys.
    const timer = window.setTimeout(() => {
      setRead("reading");
      fetchSignedIn(`${API_ROOT}/outside-image?url=${encodeURIComponent(wanted)}`, { signal: asked.signal })
        .then(async (answer) => {
          if (!answer.ok) throw new Error(String(answer.status));
          const blob = await answer.blob();
          const picture = { name: nameOf(wanted), mime: blob.type, base64: await base64Of(blob) };
          if (asked.signal.aborted) return;
          shown = URL.createObjectURL(blob);
          setRead({ shown, picture });
        })
        .catch(() => void (asked.signal.aborted || setRead("failed")));
    }, 300);
    return () => {
      asked.abort();
      window.clearTimeout(timer);
      if (shown) URL.revokeObjectURL(shown);
    };
  }, [address]);
  const picked = read && typeof read === "object" ? read : null;
  return (
    <div className="scrim">
      <form className={`dialog url-picture${picked ? " shown" : ""}`} role="dialog" aria-modal="true" aria-labelledby="url-picture-title"
        onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), onClose())}
        onSubmit={(event) => (event.preventDefault(), picked && onPicked(picked.picture))}>
        {picked ? (
          <div className="url-picture-shown">
            <img src={picked.shown} alt="" />
            <button type="button" className="url-picture-back" aria-label={t("urlPicture.closePreview")} title={t("urlPicture.closePreview")}
              onClick={() => setAddress("")}><CloseIcon /></button>
          </div>
        ) : (
          <>
            <h2 id="url-picture-title">{t("urlPicture.title")}</h2>
            <div className="url-picture-field">
              <input type="text" inputMode="url" spellCheck={false} defaultValue="" autoFocus aria-label={t("urlPicture.title")} placeholder={t("urlPicture.paste")}
                aria-invalid={read === "failed"} aria-describedby="url-picture-said" onChange={(event) => setAddress(event.target.value)} />
              {read === "reading" && <span className="url-picture-reading" role="progressbar" aria-label={t("urlPicture.reading")} />}
            </div>
            <div id="url-picture-said" className="url-picture-said">
              {read === "failed" && <p className="url-picture-failed" role="alert">{t("urlPicture.failed")}</p>}
              <p>{t("urlPicture.licence")}</p>
            </div>
          </>
        )}
        <div className="dialog-buttons">
          <button type="button" className="pill" onClick={onClose}>{t("home.cancel")}</button>
          <button type="submit" className="pill primary" disabled={!picked}>{t("urlPicture.insert")}</button>
        </div>
      </form>
    </div>
  );
}

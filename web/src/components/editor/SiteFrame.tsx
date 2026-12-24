import { type IframeHTMLAttributes, useEffect, useRef, useState } from "react";
import { onFrameLetGo } from "../../../../shared-web/src/framesOfOthers";
import { EmbedLoadFailedCard } from "./EmbedLoadFailedCard";

/** Another site's page framed in a block; let go for taking the focus on and on (typingKept.ts), the card says it isn't shown. */
export function SiteFrame(frame: IframeHTMLAttributes<HTMLIFrameElement>) {
  const ref = useRef<HTMLIFrameElement>(null), [letGo, setLetGo] = useState<string>();
  useEffect(() => onFrameLetGo(() => ref.current, () => setLetGo(ref.current?.getAttribute("src") ?? "")), []);
  return letGo !== undefined && letGo === frame.src ? <EmbedLoadFailedCard /> : <iframe ref={ref} {...frame} />;
}

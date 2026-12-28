import { useTranslation } from "react-i18next";
import { useLiveConnections, type LiveConnections } from "@/lib/addressLive";

/**
 * What a proxy in front of the server's address does to live connections, where it stops WebSockets: that they work by
 * plain requests all the same, what makes them faster and where that is turned on, or that neither gets through.
 * Nothing where they go as they should, and gone once they do.
 */
export function AddressLiveNote({ known, ready, className, onRead }: {
  known: LiveConnections | undefined;
  /** The address's own check is in, where there is one: this server answers there. */
  ready: boolean;
  className: string;
  onRead?: () => void;
}) {
  const { t } = useTranslation("serverConsole");
  const live = useLiveConnections(known, ready, onRead);
  if (!live) return null;
  return (
    <div className={className} role="status" data-address-live={live.way}>
      {t(live.way === "none" ? "remoteChoice.live.none" : "remoteChoice.live.requests", { address: live.address })}
    </div>
  );
}

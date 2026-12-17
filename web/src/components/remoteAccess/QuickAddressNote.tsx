import { useTranslation } from "react-i18next";
import { isQuickTunnelAddress } from "@/lib/quickTunnelAddress";
import { serverComputerContext } from "@/lib/serverComputer";

/**
 * The one sentence every place that shows a quick tunnel's address — or a
 * link, code or QR made at it — says beside it: the address changes each
 * time Leafen starts again, not only when the tunnel is turned off and on,
 * and what uses it stops working; where an address that stays is set. Any
 * other address says nothing.
 */
export function QuickAddressNote({ address, className, block = false }: { address: string | undefined | null; className?: string; block?: boolean }) {
  const { t } = useTranslation("common");
  if (!isQuickTunnelAddress(address)) return null;
  const Tag = block ? "p" : "span";
  return <Tag className={className} data-quick-address-note>{t("quickAddressChanges", { context: serverComputerContext() })}</Tag>;
}

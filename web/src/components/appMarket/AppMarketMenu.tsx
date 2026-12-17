import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { SidebarActionMenu, type SidebarMenuRow } from "@/components/sidebar/SidebarActionMenu";
import { DotsHorizontal } from "@/icons/leafen";
import { serverBeforePlatform } from "@/lib/earlierServer";
import css from "./AppMarket.module.css";

/**
 * The market's "⋯": the ways an app comes onto the server besides its list —
 * having an agent make one (in the market of the apps on the app platform,
 * which an agent makes), an app's release on GitHub, an app's package from a
 * file (either kind's, the last two not reviewed by Leafen) — then the apps
 * installed here and the catalogs the server trusts.
 */
export function AppMarketMenu({ onAgent, onGitHub, onChooseFile, onInstalled, onCatalogs }: {
  onAgent?: () => void;
  onGitHub(): void;
  /** Opens the file window for an app's package. */
  onChooseFile(): void;
  onInstalled(): void;
  onCatalogs(): void;
}) {
  const { t } = useTranslation("serverConsole");
  const button = useRef<HTMLButtonElement>(null);
  const [open, setOpen] = useState(false);
  const run = (then: () => void) => () => {
    setOpen(false);
    button.current?.focus();
    then();
  };
  const rows: SidebarMenuRow[] = [
    ...(onAgent ? [{ key: "agent", label: t("apps.market.menu.agent"), description: t("apps.market.menu.agentHint"), data: { "data-market-menu": "agent" },
      run: run(onAgent) }] : []),
    // A server from before the platform fetches no release from GitHub.
    ...(serverBeforePlatform() ? [] : [{ key: "github", label: t("apps.market.github.title"), description: t("apps.market.menu.githubHint"),
      data: { "data-market-menu": "github" }, run: run(onGitHub) }]),
    { key: "file", label: t("apps.installFile"), description: t("apps.market.menu.fileHint"), data: { "data-market-menu": "file" }, run: run(onChooseFile) },
    { key: "installed", label: t("apps.market.menu.installed"), separatorBefore: true, data: { "data-market-menu": "installed" }, run: run(onInstalled) },
    { key: "catalogs", label: t("apps.market.menu.catalogs"), data: { "data-market-menu": "catalogs" }, run: run(onCatalogs) },
  ];
  return (
    <>
      <button ref={button} type="button" className={css.iconButton} aria-haspopup="menu" aria-expanded={open}
        aria-label={t("apps.market.menu.label")} onClick={() => setOpen((value) => !value)} data-market-more>
        <DotsHorizontal size="regular" aria-hidden="true" />
      </button>
      {open ? <SidebarActionMenu button={button} rows={rows} width={300} label={t("apps.market.menu.label")} close={() => setOpen(false)} /> : null}
    </>
  );
}

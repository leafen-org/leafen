import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { StartMenu, type StartMenuRow } from "./StartMenu";
import { useServerMenu } from "./StartServerMenu";
import { useFittingLinks, type StartLink } from "./startLinks";
import type { StartServer } from "./useStartServer";
import css from "./StartBar.module.css";

/**
 * The start screen's foot, one line: at its start the server it is on — a dot
 * that greys while the server doesn't answer, and its name, whose menu says
 * the whole of it and holds what is done with servers (useServerMenu) —, in
 * its middle the room the search stands in (StartSearch.tsx), and at its end
 * what is the account's and the administrator's on the whole server
 * (`links`). In a narrower window the search stays and the links fold, from
 * the last on, into "⋯". A phone has the search's round field alone there
 * and "⋯", which then holds the server's rows too. What went wrong, and a
 * server that doesn't answer, is said over the line.
 */
export function StartBar({ server, links, failed, backTo }: {
  server: StartServer;
  links: readonly StartLink[];
  /** What a press of one of the links couldn't do, "" for nothing. */
  failed: string;
  /** What a menu opened from `control` gives the focus back to: the search where it has it (useStartField.ts). */
  backTo(control: HTMLElement | null): HTMLElement | null;
}) {
  const { t } = useTranslation("desktopLanding");
  const line = useRef<HTMLDivElement>(null), name = useRef<HTMLButtonElement>(null), more = useRef<HTMLButtonElement>(null);
  const fits = useFittingLinks(line, links);
  const [open, setOpen] = useState<"server" | "more" | null>(null);
  // What the menus and the server's dialog give the focus back to: the search, or the button the menu was opened from.
  const opener = useRef<HTMLElement | null>(null);
  const openMenu = (which: "server" | "more") => {
    opener.current = backTo(which === "more" ? more.current : name.current);
    setOpen(which);
  };
  const menu = useServerMenu(server, opener);
  const folded = links.slice(fits);
  // The page's corner cards and notices stand over the line while it does (StartBar.module.css).
  useEffect(() => {
    document.documentElement.dataset.startFoot = "";
    return () => { delete document.documentElement.dataset.startFoot; };
  }, []);
  // A phone's line has no server's name (StartBar.module.css), so its rows are the "⋯"'s.
  const withoutName = () => !name.current?.offsetWidth;
  const moreRows = (): StartMenuRow[] => [
    ...folded.filter(({ disabled }) => !disabled).map(({ key, label, count, waits, run }) => ({ key, label, note: count, waits: Boolean(waits), run })),
    ...(withoutName() ? menu.rows.map((row, index) => (index ? row : { ...row, apart: true })) : []),
  ];
  return (
    <footer className={css.bar} data-start-bar="">
      <div className={css.server} data-desktop-landing-status={server.away ? "away" : server.own ? "own" : "server"}>
        <button ref={name} type="button" className={css.name} aria-haspopup="menu" aria-expanded={open === "server"} aria-busy={menu.busy || undefined}
          onClick={() => openMenu("server")} data-start-server="">
          <span className={css.dot} data-away={server.away || undefined} aria-hidden="true" />
          <span className={css.serverName}>{server.name}</span>
        </button>
      </div>
      <div ref={line} className={css.links} data-desktop-landing-links="">
        {links.map((link, index) => (
          <button key={link.key} type="button" className={css.link} disabled={link.disabled} data-folded={index >= fits ? "" : undefined}
            onClick={link.run} data-start-link={link.key} {...link.attributes}>
            {link.label}
            {link.count ? <span className={css.count} data-waits={link.waits ? "" : undefined}>{link.count}</span>
              : link.waits ? <span className={css.waits} role="img" aria-label={link.waits} data-update-available /> : null}
          </button>
        ))}
        <button ref={more} type="button" className={css.more} title={t("start.more")} aria-haspopup="menu" aria-expanded={open === "more"}
          data-folded={folded.length ? undefined : ""} onClick={() => openMenu("more")} data-start-more="">
          <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true"><circle cx="3" cy="8" r="1.4" /><circle cx="8" cy="8" r="1.4" /><circle cx="13" cy="8" r="1.4" /></svg>
          {folded.some(({ waits }) => waits) ? <span className={css.waits} aria-hidden="true" /> : null}
        </button>
      </div>
      <div className={css.notes}>
        {/* Said in full to the screen's readers, and to everyone while the server doesn't answer. */}
        <span className={server.away ? css.note : css.said} role="status">{server.text}</span>
        {menu.failed ? <span className={css.note} data-failed="" role="alert">{menu.failed}</span> : null}
        {failed ? <span className={css.note} data-failed="" role="alert">{failed}</span> : null}
      </div>
      {/* Over the screen, not in the line: on a phone the line itself lets the pointer through to the places under it. */}
      {open === "server" && name.current ? createPortal(
        <StartMenu label={t("start.serverMenu")} heading={server.text} anchor={name.current} opener={opener.current} rows={menu.rows} onClose={() => setOpen(null)} />,
        document.body,
      ) : open === "more" && more.current ? createPortal(
        <StartMenu label={t("start.more")} heading={withoutName() ? server.text : undefined} anchor={more.current} opener={opener.current} align="end" rows={moreRows()}
          onClose={() => setOpen(null)} />,
        document.body,
      ) : null}
      {menu.dialog ? createPortal(menu.dialog, document.body) : null}
    </footer>
  );
}

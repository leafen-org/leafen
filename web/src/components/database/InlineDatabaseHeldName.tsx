import type { MouseEvent as ReactMouseEvent, ReactNode } from "react";
import { pushRoute } from "@/lib/router";
import { databaseNameReading } from "./DatabaseTitleField";

/**
 * An inline database's name not to be written in. Held by a lock — its own,
 * its page's or both — it is a link to the database opened alone, pressed
 * with ⌥ too, ⌘ or ⇧ leaving it to the browser. One who may only read it
 * reads it.
 */
export function InlineDatabaseHeldName({ className, href, children }: {
  className: string;
  /** Where the database opens alone, while a lock holds its name. */
  href?: string | null;
  children: ReactNode;
}) {
  const open = (event: ReactMouseEvent<HTMLAnchorElement>) => {
    if (!href || event.metaKey || event.ctrlKey || event.shiftKey) return;
    event.preventDefault();
    pushRoute(href);
  };
  return href ? (
    <a className={className} href={href} onClick={open} dir={databaseNameReading.dir} data-inline-database-title data-read-only="true" data-read-only-name>{children}</a>
  ) : (
    <span className={className} dir={databaseNameReading.dir} data-inline-database-title data-read-only="true" data-read-only-name>{children}</span>
  );
}

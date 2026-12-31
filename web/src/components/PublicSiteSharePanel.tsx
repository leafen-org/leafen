import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { LinkIcon, ServiceIcon } from "@/icons/leafen";
import { useCopyNotice } from "@/lib/copyNotice";
import { SITE_VISITOR_SHARE_SERVICES, socialShareHref } from "@/lib/socialShare";
import type { PageBodyLeadLine } from "./page/pageBodyLead";
import { SitePagePicture, type PicturedPage } from "./page/SitePagePicture";
import { TitleWithCustomEmoji, type NamedTitle } from "./page/TitleWithCustomEmoji";
import styles from "./PublicSiteSharePanel.module.css";

const SERVICE_NAMES = { linkedin: "LinkedIn", x: "X", whatsapp: "WhatsApp", facebook: "Facebook", email: "Email" } as const;
const SERVICE_LABELS = {
  linkedin: "shareOnLinkedIn", x: "shareOnX", whatsapp: "shareOnWhatsApp", facebook: "shareOnFacebook", email: "shareByEmail",
} as const;

/** The page a site's share panel pictures: its icon, its body's first lines as it stands, and the pages it names. */
export type PicturedSitePage = { page: PicturedPage; lead(): PageBodyLeadLine[]; pages: readonly PicturedPage[] };

/**
 * A published site's "사이트 공유" for its visitors: a 500px panel under the share button,
 * its title, the page drawn small as the share window draws it before it is
 * published (SitePagePicture), fading out at its foot, a line, the
 * address with a blue "URL 복사", and the services as round buttons.
 */
export function PublicSiteSharePanel({ link, title, titleNamed, pictured, heading }: {
  link: string; title: string; titleNamed?: NamedTitle;
  /** The page pictured; without it (a form's page) its name alone is. */
  pictured?: PicturedSitePage;
  /** What the panel says it shares, a site's "사이트 공유" unless given. */
  heading?: string;
}) {
  // The picture names the page as the site does, its custom emoji drawn (TitleWithCustomEmoji).
  const shown = <TitleWithCustomEmoji text={title} named={titleNamed} />;
  const { t } = useTranslation("publicSiteView");
  // Its body's first lines, as they stand as the panel opens.
  const [lead] = useState(() => pictured?.lead() ?? []);
  // "URL 복사" keeps its words while a toast says the address was copied.
  const notice = useCopyNotice();
  const field = useRef<HTMLInputElement>(null);
  // The address shows its end.
  useEffect(() => { if (field.current) field.current.scrollLeft = field.current.scrollWidth; }, [link]);
  return (
    <div className={styles.panel} role="dialog" aria-label={heading ?? t("sharePanelTitle")} data-site-menu="share">
      <h2 className={styles.title}>{heading ?? t("sharePanelTitle")}</h2>
      <div className={styles.preview} aria-hidden="true">
        <SitePagePicture page={pictured?.page} title={shown} lead={lead} pages={pictured?.pages ?? []} />
      </div>
      <div className={styles.address}>
        <input ref={field} className={styles.link} value={link} readOnly aria-label={t("siteAddress")}
          onFocus={(event) => event.currentTarget.select()} />
        <button type="button" className={styles.copy} data-site-copy-url
          onClick={() => void notice(link, t("linkCopied"))}>
          <LinkIcon size="small" aria-hidden="true" />{t("copyUrl")}
        </button>
      </div>
      <div className={styles.services}>
        {SITE_VISITOR_SHARE_SERVICES.map((service) => (
          <a key={service} className={styles.service} href={socialShareHref(service, link, title)}
            target={service === "email" ? undefined : "_blank"} rel="noopener noreferrer"
            aria-label={t(SERVICE_LABELS[service])} title={t(SERVICE_LABELS[service])}>
            <ServiceIcon service={service} name={SERVICE_NAMES[service]} size="regular" aria-hidden="true" />
          </a>
        ))}
      </div>
    </div>
  );
}

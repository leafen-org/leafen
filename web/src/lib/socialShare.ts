/** The services the publish tab's "소셜 미디어로 공유" hands the site's link
 * to, in its order: X, WhatsApp, LinkedIn, Facebook and an email. */
export const SOCIAL_SHARE_SERVICES = [
  { id: "x", name: "X" },
  { id: "whatsapp", name: "WhatsApp" },
  { id: "linkedin", name: "LinkedIn" },
  { id: "facebook", name: "Facebook" },
  { id: "email", name: "Email" },
] as const;

/** The round buttons under a published site's "사이트 공유" panel for its
 * visitors: LinkedIn, X, WhatsApp, Facebook and an email. */
export const SITE_VISITOR_SHARE_SERVICES = ["linkedin", "x", "whatsapp", "facebook", "email"] as const;

export type SocialShareService = typeof SOCIAL_SHARE_SERVICES[number]["id"];

/** Where each service takes a link to share it. */
export function socialShareHref(service: SocialShareService, link: string, title: string) {
  const url = encodeURIComponent(link);
  if (service === "x") return `https://x.com/intent/post?url=${url}&text=${encodeURIComponent(title)}`;
  if (service === "linkedin") return `https://www.linkedin.com/sharing/share-offsite/?url=${url}`;
  if (service === "whatsapp") return `https://wa.me/?text=${encodeURIComponent(title ? `${title} ${link}` : link)}`;
  if (service === "email") return `mailto:?subject=${encodeURIComponent(title)}&body=${url}`;
  return `https://www.facebook.com/sharer/sharer.php?u=${url}`;
}

/**
 * The code that puts a published page in another site, as "이 페이지
 * 임베드" gives it: a frame of the page alone,
 * with or without its title.
 */
export function siteEmbedCode(siteLink: string, showTitle: boolean) {
  return embedFrameCode(siteLink, showTitle ? {} : { title: "0" });
}

/**
 * The code that puts a form open to anyone with its link in another site, as
 * "이 양식 임베드" gives it: a frame of its link's embed address, which the
 * server lets another site frame for such a form alone (form_document.go).
 */
export function formEmbedCode(formLink: string) {
  return embedFrameCode(formLink, {});
}

/** A frame of an address opened as an embed (its "embed=1"), with more of its query. */
function embedFrameCode(link: string, query: Record<string, string>) {
  let src = link;
  try {
    const url = new URL(link);
    url.searchParams.set("embed", "1");
    for (const [name, value] of Object.entries(query)) url.searchParams.set(name, value);
    src = url.toString();
  } catch {
    // An address that isn't a URL stays as it is.
  }
  const escaped = src.replace(/&/gu, "&amp;").replace(/"/gu, "&quot;");
  return `<iframe src="${escaped}" width="100%" height="600" frameborder="0" allowfullscreen></iframe>`;
}

import { useEffect, useMemo, useState } from "react";
import { useOutsidePicture } from "@/lib/outsidePictures";
import { useMentionWindow } from "./mentionedOnScreen";
import { watchMentions } from "./mentionWatch";

const MENTION_WITH_ICON = 'a[data-mention="external"][data-icon-url]';
// The most mentions' icons drawn at a time, those nearest the view (useMentionWindow).
const ICONS_MOST = 200;
const iconOf = (element: HTMLElement) => element.dataset.iconUrl;

/**
 * The icons of the outside pages mentioned on screen, each drawn from where
 * the server shows it (lib/outsidePictures.ts): a mention's own markup
 * (linkMentionHtml) is written before that is known, so it keeps its icon's
 * room and these rules fill it, as a page mention's icon is drawn.
 */
export function LinkMentionIconStyles() {
  const [icons, setIcons] = useState<readonly string[]>([]);
  useEffect(() => watchMentions(MENTION_WITH_ICON, (elements) => {
    const found = [...new Set(elements.map(iconOf).filter((icon): icon is string => Boolean(icon)))];
    setIcons((current) => current.length === found.length && current.every((icon, index) => icon === found[index]) ? current : found);
  }), []);
  const taken = useMentionWindow(icons, MENTION_WITH_ICON, iconOf, ICONS_MOST);
  const shown = useMemo(() => icons.filter((icon) => taken.has(icon)), [icons, taken]);
  return <>{shown.map((icon) => <LinkMentionIconRule key={icon} icon={icon} />)}</>;
}

function LinkMentionIconRule({ icon }: { icon: string }) {
  const place = useOutsidePicture(icon);
  const url = place ? place.url : icon;
  if (!url) return null;
  const safe = url.replace(/["\\\n\r()]/gu, (character) => encodeURIComponent(character));
  return <style data-link-mention-icon="">
    {`[data-mention="external"][data-icon-url="${CSS.escape(icon)}"] [data-mention-icon="external"]{background-image:url("${safe}")}`}
  </style>;
}

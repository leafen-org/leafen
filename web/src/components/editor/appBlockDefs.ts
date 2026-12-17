import { useMemo } from "react";
import { appText } from "@/components/admin/administratorAppsApi";
import { type PlatformPageApp, usePagesApps } from "@/components/apps/platformPageApps";
import { useProductPages } from "@/components/product/productPagesContext";
import { i18next } from "@/i18n";
import type { BlockDef } from "./blockDefinitions";

// A page plugin's items are found by its kind's words too, and by "app", the
// word they were found by before they were named page plugins.
const PLUGIN_WORDS = ["plugin", "page plugin", "app"];
const PLUGIN_KO_WORDS = ["플러그인", "페이지 플러그인", "앱"];

/**
 * The "/" menu's items for the page plugins the person may use in the page's
 * organization (docs/app-platform.md 2·10-1), under "페이지 플러그인" with the
 * plugin's name beside each: its blocks, each making an embed whose service is "app", and
 * the items it declares — one of its blocks under the item's name, or one of
 * its actions, run where the item was chosen. A block an item puts in is
 * listed by that item alone, its keywords with it, so each block is one line,
 * where 결재's "결재 현황" once stood twice. The platform's apps the page's
 * organization uses come after them under "앱", the same way, an app of both
 * kinds once, as the platform's (usePagesApps). It also says whether the list
 * is still being read.
 */
export function useAppBlockDefs(enabled: boolean): { defs: BlockDef[]; reading: boolean } {
  const pages = useProductPages();
  const organizationId = pages?.organizationId;
  const asked = enabled && Boolean(organizationId) && Boolean(pages?.session);
  const { plugins: apps, platform, loaded } = usePagesApps(pages?.session, organizationId, asked);
  const defs = useMemo(() => {
    const language = i18next.language;
    const seen = new Set<string>();
    const defs: BlockDef[] = [];
    for (const app of apps) {
      if (app.tenancyKey !== `org:${organizationId}` || seen.has(app.appId)) continue;
      seen.add(app.appId);
      const name = appText(app.name, language);
      const blockContent = (key: string, title: string) => ({ service: "app", app: app.appId, block: key, name: title });
      const itemBlocks = new Set((app.slashItems ?? []).map((item) => item.block).filter(Boolean));
      for (const block of app.blocks ?? []) {
        if (itemBlocks.has(block.key)) continue;
        const title = appText(block.name, language);
        defs.push({
          id: `app:${app.appId}:${block.key}`, type: "embed", label: title, description: `A block of ${name}.`, glyph: "▣",
          group: "Plugins", keywords: [...PLUGIN_WORDS, name.toLowerCase()], koKeywords: PLUGIN_KO_WORDS,
          content: blockContent(block.key, title), appPlatform: true, app: { name, title },
        });
      }
      for (const item of app.slashItems ?? []) {
        const title = appText(item.name, language);
        const block = item.block ? app.blocks?.find((candidate) => candidate.key === item.block) : undefined;
        if (item.block && !block) continue;
        defs.push({
          id: `app-item:${app.appId}:${item.key}`, type: "embed", label: title, description: `${title} from ${name}.`, glyph: "▣",
          group: "Plugins", keywords: [...(item.keywords ?? []).map((word) => word.toLowerCase()), ...PLUGIN_WORDS, name.toLowerCase()],
          koKeywords: PLUGIN_KO_WORDS,
          appPlatform: true, app: { name, title, keywords: item.keywords ?? [] },
          ...(block ? { content: blockContent(block.key, appText(block.name, language)) } : { appAction: { usable: app, action: item.action ?? "" } }),
        });
      }
    }
    for (const app of platform) defs.push(...platformAppDefs(app));
    return defs;
  }, [apps, organizationId, platform]);
  // Until the list has been read its rows aren't "none" yet (SlashMenu's close).
  return { defs, reading: asked && !loaded };
}

/** A platform app's "/" items, as a page plugin's are made: its blocks not named by an item, then its items. */
function platformAppDefs(app: PlatformPageApp): BlockDef[] {
  const defs: BlockDef[] = [];
  const blockContent = (key: string, title: string) => ({ service: "app", app: app.id, block: key, name: title });
  const itemBlocks = new Set(app.slashItems.map((item) => item.block).filter(Boolean));
  const base = { type: "embed" as const, glyph: "▣", group: "Apps" as const, koKeywords: ["앱"], appPlatform: true };
  const named = (title: string, keywords?: readonly string[]) => ({ name: app.name, title, platform: true, ...(keywords ? { keywords } : {}) });
  for (const block of app.blocks) {
    if (itemBlocks.has(block.key)) continue;
    defs.push({ ...base, id: `app:${app.id}:${block.key}`, label: block.name, description: `A block of ${app.name}.`,
      keywords: ["app", app.name.toLowerCase()], content: blockContent(block.key, block.name), app: named(block.name) });
  }
  for (const item of app.slashItems) {
    const block = item.block ? app.blocks.find((candidate) => candidate.key === item.block) : undefined;
    if (item.block && !block) continue;
    defs.push({
      ...base, id: `app-item:${app.id}:${item.key}`, label: item.name, description: `${item.name} from ${app.name}.`,
      keywords: [...item.keywords.map((word) => word.toLowerCase()), "app", app.name.toLowerCase()],
      app: named(item.name, item.keywords),
      ...(block ? { content: blockContent(block.key, block.name) } : { appAction: { platform: app, action: item.action ?? "" } }),
    });
  }
  return defs;
}

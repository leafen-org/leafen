import type { UsableApp } from "../../appPlatformWire.generated";

// Leafen's two cards that move Obsidian vaults: the documents' WebDAV drive
// app's Obsidian card, which moved the vaults synced into the app's files,
// and the import toolbox's Markdown tools card, which moves a vault's ZIP
// and, while Leafen Drive answers, the vaults in the person's drive — where
// the app's files go when the drive takes the app's place, the app and its
// card going with it. Both name a vault's source the same way, and each
// carries on the moves the other made, so a vault's next move goes on with
// the migration its last one ran, through whichever card ran it.

const VAULT_CARDS: readonly string[] = ["app.leafen.importtoolbox:markdown", "app.leafen.webdav:obsidian"];

/** The card that lists the vaults in the person's drive above its screen. */
export const DRIVE_VAULT_CARD = VAULT_CARDS[0];

/** The card of a tool ("<app id>:<key>") among the apps the person may use in the organization. */
export function importToolIn(apps: readonly UsableApp[], organizationId: string | undefined, tool: string) {
  const usable = apps.find((app) => app.tenancyKey === `org:${organizationId}` && tool.startsWith(`${app.appId}:`));
  const source = usable?.importSources?.find(({ key }) => tool === `${usable.appId}:${key}`);
  return usable && source ? { usable, source } : null;
}

/** The tools ("<app id>:<key>") whose earlier moves a card's tool carries on, its own first. */
export function toolsCarriedOn(tool: string): string[] {
  return VAULT_CARDS.includes(tool) ? [tool, ...VAULT_CARDS.filter((other) => other !== tool)] : [tool];
}

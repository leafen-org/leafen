// What two people do around one page in the walks: the owner shares it by
// an email invitation — this server sends no mail, so the invite link is
// copied from the share window and passed on — and the second person opens
// the link in a browser of their own, gives a name and is in.

/** The share window's Share button, which shares with the people chosen. */
export function shareButton(page) {
  return page.locator('[data-overlay-root] button[data-menu-item]', { hasText: /^Share$/u })
}

/**
 * Shares the page the owner has open with an email address, as `role`
 * ("view", "comment", "edit" or "full_access"), and answers the invite
 * link copied from the person's row. The owner's browser may read the
 * clipboard.
 */
export async function shareByInvite(owner, email, role = 'view') {
  await owner.locator('[data-topbar-share-action]').click()
  await owner.getByRole('combobox', { name: 'Invite people' }).fill(email)
  await owner.keyboard.press('Enter')
  if (role !== 'view') {
    await owner.locator('[data-overlay-root] button[data-menu-item]', { hasText: 'Can view' }).click()
    await owner.locator(`[role="menuitemradio"][data-key="${role}"]`).click()
  }
  await shareButton(owner).click()
  await owner.locator('[data-share-invite-copy]').click()
  const invite = await owner.evaluate(() => navigator.clipboard.readText())
  await owner.keyboard.press('Escape')
  return invite
}

/** Opens an invite link in a new browser of its own, joins under `name` and answers the page it opens on. */
export async function joinByInvite(context, invite, name) {
  const page = await context.newPage()
  await page.goto(invite)
  // An invitation asks its language first, then goes straight in with the name.
  await page.getByRole('button', { name: 'Continue', exact: true }).click()
  await page.locator('#invitation-display-name').fill(name)
  await page.getByRole('button', { name: 'Join', exact: true }).click()
  await page.locator('[data-page-title-editor]').waitFor()
  return page
}

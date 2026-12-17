/**
 * Workspaces in the order an account dragged them to in the workspace menu:
 * those the order names first, as it names them, the rest after in their own
 * order (the server answers another account's list so too —
 * internal/app/account_workspace_order.go).
 */
export function inWorkspaceOrder<T extends { id: string }>(items: readonly T[], order: readonly string[]): T[] {
  const at = new Map(order.map((id, index) => [id, index]));
  return items.map((item, index) => ({ item, index }))
    .sort((a, b) => (at.get(a.item.id) ?? order.length + a.index) - (at.get(b.item.id) ?? order.length + b.index))
    .map(({ item }) => item);
}

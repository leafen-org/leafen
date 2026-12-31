/**
 * The folder of a frame's own files, by the address of its page: a page plugin's screens', its package's ui/
 * (/apps-frame/<ticket>/ui/…), and for a service's screen, which has no such folder in its address, the one its page lies in.
 */
export function appFolder(address: string): string {
  const screens = address.indexOf("/ui/");
  return screens < 0 ? address.slice(0, address.lastIndexOf("/") + 1) : address.slice(0, screens + "/ui/".length);
}

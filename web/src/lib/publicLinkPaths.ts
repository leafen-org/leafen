import { rootPagesPath } from "./pagesAddressSpace.mjs";

// The public links' kinds — a share's, a form's, a site's, a view link's and
// an app guest's —, each at the root's address and under the pages' own
// /pages/ alike (rootPagesPath).

export function isPublicSharePath(path: string) {
  const pathname = rootPagesPath(path);
  return pathname === "/share" || pathname.startsWith("/share/");
}

export function isPublicFormPath(path: string) {
  const pathname = rootPagesPath(path);
  return pathname === "/form" || pathname.startsWith("/form/");
}

export function isPublicSitePath(path: string) {
  const pathname = rootPagesPath(path);
  return pathname === "/site" || pathname.startsWith("/site/");
}

export function isPublicAnonymousPath(path: string) {
  const pathname = rootPagesPath(path);
  return isPublicSharePath(pathname) || isPublicFormPath(pathname) || isPublicSitePath(pathname) ||
    pathname === "/view" || pathname === "/view/" || pathname === "/app-guest" || pathname === "/app-guest/";
}

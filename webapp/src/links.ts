/** The path inside MetanoiaDocs a link opens (a page, task, board, folder or space), or null for any other link. */
export function docsPath(href: string, docsUrl: string): string | null {
  if (!docsUrl) return null;
  try {
    const u = new URL(href);
    if (u.origin !== new URL(docsUrl).origin || !/^\/(d|db|f|s)\/[^/]/.test(u.pathname)) return null;
    return u.pathname + u.search + u.hash;
  } catch { return null; }
}

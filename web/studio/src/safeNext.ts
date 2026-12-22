/** safeNext returns the in-app path of a ?next= value, or /bands. It keeps a redirect on this site: one leading
 *  slash, and none of the characters a browser reads as a slash or drops ("/\host" and "/<tab>/host" are "//host"). */
export function safeNext(raw: string | null | undefined): string {
  // eslint-disable-next-line no-control-regex
  if (raw && /^\/(?!\/)[^\\\u0000-\u001f]*$/.test(raw)) return raw;
  return "/bands";
}

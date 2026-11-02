// The library editor is an optional module for administrators. Its link in the top bar appears only when it is on
// and this person may use it; any failure leaves the link hidden. It is a desktop tool (wide table, keyboard editing),
// so a phone or tablet held by touch never shows it.
export async function showEditorLink(document, fetchImpl) {
  const link = document.querySelector("#editor-link");
  if (!link) return false;
  const view = document.defaultView;
  if (typeof view?.matchMedia === "function" && !view.matchMedia("(min-width: 900px) and (hover: hover) and (pointer: fine)").matches) return false;
  try {
    const modules = await (await fetchImpl("/api/modules")).json();
    const list = Array.isArray(modules) ? modules : modules.data || [];
    if (!list.some((module) => module.id === "editor" && module.enabled)) return false;
    const probe = await fetchImpl("/api/metadata/editor/books?library=-&limit=1");
    if (probe.status === 403 || probe.status === 401 || probe.status >= 500) return false;
    link.hidden = false;
    return true;
  } catch (_) {
    return false;
  }
}

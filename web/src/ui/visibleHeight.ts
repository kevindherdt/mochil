// visibleHeight — the height of the screen actually available to a floating primitive (law L8).
//
// The shell publishes the real visible viewport as `--vvh` (ui/ primitives cannot read window.innerHeight or
// viewport units themselves — law L1, enforced by eslint/stylelint). Before the shell has published it (standalone
// primitives, the gallery) the document's client height is the best fallback available here.
export function readVisibleHeight(): number {
  const published = Number.parseFloat(getComputedStyle(document.documentElement).getPropertyValue("--vvh"));
  if (Number.isFinite(published) && published > 0) return published;
  const fallback = document.documentElement.clientHeight;
  return Number.isFinite(fallback) && fallback > 0 ? fallback : 0;
}

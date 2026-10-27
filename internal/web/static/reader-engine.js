// Which engine opens EPUBs: Readium (the default) or the classic reader, kept as a fallback. The
// choice is per browser; ?engine=classic or ?engine=readium overrides it once.
import { highlightColor, highlightColors, highlightKey } from "./read-along-colors.js?v=1";
export const engineKey = "bobobooks-reader-engine";
const engines = new Set(["classic", "readium"]);

export function readerEngine(storage, search = "") {
  const asked = new URLSearchParams(search).get("engine");
  if (engines.has(asked)) return asked;
  try {
    const saved = storage.getItem(engineKey);
    return engines.has(saved) ? saved : "readium";
  } catch {
    return "readium";
  }
}

export const readerEngineHTML = `
      <label>Book reader<select id="reader-engine"><option value="readium">Readium</option><option value="classic">Classic</option></select></label>
      <label>Read-along highlight<select id="read-along-color">${Object.entries(highlightColors).map(([key, [name]]) => `<option value="${key}">${name}</option>`).join("")}</select></label>
      <small>Readium is the main reader and the only one with read-along narration. Classic stays available for books Readium cannot open.</small>`;

export function mountReaderEngine(document, storage) {
  const card = document.querySelector(".appearance-settings");
  if (!card || card.querySelector("#reader-engine")) return;
  card.insertAdjacentHTML("beforeend", readerEngineHTML);
  const select = card.querySelector("#reader-engine");
  select.value = readerEngine(storage);
  const color = card.querySelector("#read-along-color");
  color.value = highlightColor(storage);
  color.addEventListener("change", () => {
    try { storage.setItem(highlightKey, color.value); } catch {}
  });
  select.addEventListener("change", () => {
    try {
      storage.setItem(engineKey, engines.has(select.value) ? select.value : "readium");
    } catch {}
  });
}

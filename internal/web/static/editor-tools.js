// The Tools menu of the library editor: things to do to a library that are not editing a cell. Each tool is one entry
// in TOOLS ({ id, label, hint, run }), so adding another is adding an entry, not another button in the page.

// Counting reads every book's file, so it runs on the server in the background and the page only watches it.
async function countWordsAndPages({ state, api, status, reload }) {
  const ids = [...state.selected];
  const scope = ids.length ? `${ids.length} selected ${ids.length === 1 ? "book" : "books"}` : "the whole library";
  status(`Counting words and pages for ${scope}…`);
  try { await api("/api/metadata/editor/count", { method: "POST", body: { library: state.library, ids } }); }
  catch (error) { status(error.message); return; }
  for (;;) {
    await new Promise((done) => setTimeout(done, 1000));
    let job;
    try { job = await api(`/api/metadata/editor/count?library=${encodeURIComponent(state.library)}`); } catch (error) { status(error.message); return; }
    if (job.status === "ready" || job.status === "failed") {
      await reload();
      status(job.error || job.message || "Counted."); // after the reload, which writes its own status
      return;
    }
    status(`Counting words and pages… ${job.current || 0} of ${job.total || "?"}`);
  }
}

export const TOOLS = [
  { id: "count", label: "Count words and pages", hint: "Reads each book once; pages are estimated at 250 words", run: countWordsAndPages },
];

export function mountTools({ list, details, context }) {
  list.innerHTML = TOOLS.map((tool) => `<button type="button" class="ed-tool" data-tool="${tool.id}"><strong>${tool.label}</strong><small>${tool.hint}</small></button>`).join("");
  list.addEventListener("click", (event) => {
    const button = event.target.closest("[data-tool]");
    if (!button) return;
    details.open = false;
    TOOLS.find((tool) => tool.id === button.dataset.tool)?.run(context());
  });
}

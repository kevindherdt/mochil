// A line in the reader's Contents panel saying what this book is matched to on Hardcover, so a wrong match can be
// spotted while reading. It stays hidden unless the Hardcover module is on and the reader may see it.
export function hardcoverLine(reply) {
  if (!reply || !reply.enabled) return null;
  const match = reply.match;
  if (match) {
    const how = match.how === "linked" ? "linked by you" : "matched by name";
    const check = match.doubt ? " · check this match: several Hardcover books fit" : "";
    return { text: `Hardcover: ${match.hardcover_title || `book ${match.hardcover_id}`} (${how})${check}`, href: match.url || "" };
  }
  if (reply.skipped) return { text: "Hardcover: not matched. Link it in Settings → Metadata → Hardcover shelf.", href: "" };
  return { text: "Hardcover: nothing sent yet. It is sent once you read a page.", href: "" };
}

export function createReaderHardcover({ document, library, id, fetchImpl = globalThis.fetch }) {
  const line = document.querySelector("#hardcover-line");
  async function refresh() {
    if (!line) return;
    let reply = null;
    try {
      const response = await fetchImpl(`/api/metadata/hardcover/match?library=${encodeURIComponent(library)}&book=${encodeURIComponent(id)}`, { cache: "no-store" });
      if (response.ok) reply = await response.json();
    } catch (_) {}
    const shown = hardcoverLine(reply);
    line.hidden = !shown;
    if (!shown) return;
    line.textContent = shown.text;
    if (shown.href) {
      const link = document.createElement("a");
      link.href = shown.href;
      link.target = "_blank";
      link.rel = "noopener noreferrer";
      link.textContent = "View";
      line.append(" · ", link);
    }
  }
  return { refresh };
}

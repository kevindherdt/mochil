const storageKey = "bobobooks-hidden-libraries-v1";
const maximumLibraries = 512;

function parseHiddenLibraries(value) {
  if (!value) return [];
  try {
    const parsed = JSON.parse(value);
    if (!Array.isArray(parsed)) return [];
    return [
      ...new Set(
        parsed.filter(
          (id) => typeof id === "string" && id.length > 0 && id.length <= 256,
        ),
      ),
    ].slice(0, maximumLibraries);
  } catch {
    return [];
  }
}

function libraryKind(kind) {
  return (
    {
      books: "Books",
      comics: "Comics",
      manga: "Manga",
      mixed: "Books & comics",
      movies: "Movies",
      tv: "TV series",
      anime: "Anime",
      audiobooks: "Audiobooks",
      podcasts: "Podcasts",
    music: "Music",
    documents: "Documents",
    vault: "Obsidian vault",
    }[kind] || "Library"
  );
}

export function createLibraryVisibility({
  storage = localStorage,
  onChange = () => {},
} = {}) {
  let libraries = [];
  let host;
  let hidden = new Set(parseHiddenLibraries(storage.getItem(storageKey)));
  const visible = () => libraries.filter((library) => !hidden.has(library.id));
  const isVisible = (libraryID) => !hidden.has(libraryID);
  const save = () => storage.setItem(storageKey, JSON.stringify([...hidden]));

  function render() {
    if (!host) return;
    host.replaceChildren(
      ...libraries.map((library) => {
        const label = document.createElement("label");
        label.className = "library-visibility-row";
        const copy = document.createElement("span");
        const name = document.createElement("strong");
        const detail = document.createElement("small");
        const toggle = document.createElement("input");
        name.textContent = library.name || library.id;
        detail.textContent = `${libraryKind(library.kind)}${Number.isFinite(library.count) ? ` · ${library.count.toLocaleString()} items` : ""}`;
        copy.append(name, detail);
        toggle.type = "checkbox";
        toggle.checked = isVisible(library.id);
        toggle.setAttribute("role", "switch");
        toggle.setAttribute("aria-label", `Show ${library.name || library.id}`);
        toggle.onchange = () => {
          if (toggle.checked) hidden.delete(library.id);
          else hidden.add(library.id);
          save();
          onChange(visible());
        };
        label.append(copy, toggle);
        return label;
      }),
    );
  }

  function setLibraries(nextLibraries) {
    libraries = Array.isArray(nextLibraries) ? nextLibraries : [];
    const known = new Set(libraries.map((library) => library.id));
    const cleaned = new Set([...hidden].filter((id) => known.has(id)));
    if (cleaned.size !== hidden.size) {
      hidden = cleaned;
      save();
    }
    render();
    return visible();
  }

  function bind(element) {
    host = element;
    render();
  }
  function show(ids) {
    let changed = false;
    for (const id of ids || []) changed = hidden.delete(id) || changed;
    if (changed) {
      save();
      render();
      onChange(visible());
    }
  }
  return { bind, isVisible, setLibraries, visible, show };
}

export { parseHiddenLibraries };

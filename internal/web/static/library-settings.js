import { mountLibraryFormTemplate } from "./library-form-template.js?v=7";
import { attachFolderBrowse } from "./folder-picker.js?v=1";
import { iconForKind } from "./settings-icons.js?v=1";

export function defaultPreferredFormats(kind) {
  return ["comics", "manga"].includes(kind)
    ? ["cbz", "pdf", "epub"]
    : ["epub", "pdf", "mobi", "azw3"];
}

function pathGet(object, path) {
  return path.split(".").reduce((value, key) => value?.[key], object);
}

function pathSet(object, path, value) {
  const keys = path.split(".");
  let target = object;
  keys.slice(0, -1).forEach((key) => (target = target[key] ??= {}));
  target[keys.at(-1)] = value;
}

function sameFormats(left, right) {
  return (
    Array.isArray(left) &&
    left.length === right.length &&
    left.every((value, index) => value === right[index])
  );
}

export function normalizePreferredFormats(value) {
  return String(value || "")
    .split(",")
    .map((format) => format.trim().replace(/^\./, "").toLowerCase())
    .filter(Boolean);
}

export function applyLibraryKind(library, kind) {
  const previousKind = library.kind;
  const previousFormats = [...(library.preferred_formats || [])];
  library.kind = kind;
  if (sameFormats(previousFormats, defaultPreferredFormats(previousKind)))
    library.preferred_formats = defaultPreferredFormats(kind);
  if (kind === "manga" && library.inference.folder_layout === "auto")
    library.inference.folder_layout = "series";
  if (
    ["documents", "vault"].includes(kind) &&
    library.source.type === "calibre"
  )
    library.source.type = "filesystem";
}

export function newLibrary(number) {
  return {
    id: `new-library-${number}`,
    name: "New library",
    kind: "books",
    page_streaming: false,
    metadata_provider: "",
    preferred_formats: defaultPreferredFormats("books"),
    source: {
      type: "filesystem",
      path: "",
    },
    inference: { folder_layout: "auto", filename_author: false },
  };
}

const pendingIdPrefix = "new-library-";

// Library ids are an internal key, so they are derived from the name once and
// then never change; users never see or type them.
export function libraryIdFromName(name, taken = new Set()) {
  let base = String(name || "")
    .normalize("NFKD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 56)
    .replace(/-+$/, "");
  if (!base) base = "library";
  let id = base;
  for (let n = 2; taken.has(id); n++) id = `${base}-${n}`;
  return id;
}

// A first install has one obvious next step, so say it in plain words instead of leaving the reader
// to work out whether "Calibre", "Local folder" or "vault" is the thing they want.
export function shouldShowFirstLibraryHint(libraries) {
  return Array.isArray(libraries) && libraries.length === 0;
}

function kindLabel(kind = "books") {
  return kind.charAt(0).toUpperCase() + kind.slice(1);
}

function storageLabel(type) {
  if (type === "calibre") return "Calibre";
  return "Local folder";
}

function renderSource(card, type) {
  card.querySelectorAll("[data-source]").forEach((field) => {
    const active = field.dataset.source === type;
    field.hidden = !active;
    field.querySelectorAll("input,select").forEach((input) => {
      input.disabled = !active;
    });
  });
}

function renderContentKind(card, kind, library) {
  const media = [
    "movies",
    "tv",
    "anime",
    "audiobooks",
    "podcasts",
    "music",
    "documents",
    "vault",
  ].includes(kind);
  const storage = card.querySelector('[data-field="source.type"]');
  const provider = card.querySelector('[data-field="metadata_provider"]');
  const publication = ["books", "comics", "manga", "mixed"].includes(kind);
  const video = ["movies", "tv", "anime"].includes(kind);
  for (const option of provider.options)
    option.disabled =
      option.value &&
      !(
        (publication && ["openlibrary", "hardcover"].includes(option.value)) ||
        (video && option.value === "tmdb")
      );
  if (provider.selectedOptions[0]?.disabled) {
    provider.value = "";
    library.metadata_provider = "";
  }
  for (const option of storage.options)
    option.disabled =
      (["documents", "vault"].includes(kind) &&
        option.value !== "filesystem") ||
      option.textContent.includes("planned");
  card.querySelectorAll("[data-publication-only]").forEach((field) => {
    const active =
      !media &&
      (!field.dataset.source || field.dataset.source === storage.value);
    field.hidden = !active;
    field.querySelectorAll("input,select").forEach((input) => {
      input.disabled = !active;
    });
  });
  card.querySelectorAll("[data-vault-only]").forEach((field) => {
    const active = kind === "vault" && storage.value === "filesystem";
    field.hidden = !active;
    field.querySelectorAll("input,select").forEach((input) => {
      input.disabled = !active;
    });
  });
  const streaming = card.querySelector("[data-page-streaming]");
  const supportsStreaming = ["comics", "manga", "mixed"].includes(kind);
  streaming.hidden = !supportsStreaming;
  streaming.querySelector("input").disabled = !supportsStreaming;
  const note = card.querySelector(".media-support-note");
  note.hidden = !media;
  if (["movies", "tv", "anime"].includes(kind))
    note.textContent =
      "Local video folders support direct and compatibility playback, seasons, artwork, and resume.";
  else if (kind === "audiobooks")
    note.textContent =
      "Local audiobook folders support embedded tags and chapters, resume, speed, sleep timer, artwork, streaming, and downloads.";
  else if (kind === "podcasts")
    note.textContent =
      "Local podcast audio is indexed here. RSS feeds can also be added from this shelf after saving it.";
  else if (kind === "music")
    note.textContent =
      "Local music folders use embedded title, artist, album, disc, track, duration, and artwork tags.";
  else if (kind === "documents")
    note.textContent =
      "Local folders support read-only document indexing. BoboBooks never rewrites document sources.";
  else if (kind === "vault")
    note.textContent =
      library.vault_writes && storage.value === "filesystem"
        ? "This local vault allows guarded Markdown editing. BoboBooks preserves raw files and never indexes or changes hidden configuration such as .obsidian."
        : "Obsidian vaults preserve their folder structure and stay read-only until Wiki editing is explicitly enabled for a local folder.";
}

export function createLibrarySettings({
  document,
  $,
  $$,
  requestJSON,
  folderPicker,
  visibility = { isVisible: () => true, setVisible: () => {}, count: () => undefined },
  onLibraries,
  onLibraryActivated = () => {},
  onDirty = () => {},
  confirmRemoval = globalThis.confirm,
}) {
  mountLibraryFormTemplate(document);
  let libraries = [];

  async function scanLibrary(card, library) {
    const button = card.querySelector(".scan-library");
    const status = card.querySelector(".library-scan-status");
    button.disabled = true;
    button.textContent = "Starting…";
    try {
      onLibraryActivated([library.id]);
      const response = await requestJSON("/api/library-scan", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ library_id: library.id }),
      });
      const jobKey = response.data.job_key;
      button.textContent = "Scanning…";
      status.textContent = "Checking for new files and changed metadata…";
      for (let attempt = 0; attempt < 180; attempt += 1) {
        await new Promise((resolve) => globalThis.setTimeout(resolve, 1000));
        const jobs = await requestJSON("/api/jobs");
        const job = (jobs.data || []).find(
          (value) => value.queue === "library-scans" && value.key === jobKey,
        );
        if (!job || ["queued", "running"].includes(job.status)) continue;
        if (job.status === "ready") {
          status.textContent =
            "Scan complete. New and changed files are available.";
          onLibraries(libraries);
        } else status.textContent = job.error || "The scan did not complete.";
        return;
      }
      status.textContent = "The scan is still running in the background.";
    } catch (error) {
      status.textContent = error.message;
    } finally {
      button.disabled = false;
      button.textContent = "Scan now";
    }
  }

  function commit() {
    $$("#library-settings .library-form").forEach((card, index) => {
      const library = libraries[index];
      if (!library) return;
      card.querySelectorAll("[data-field]:not(:disabled)").forEach((input) => {
        const value =
          input.dataset.field === "preferred_formats"
            ? normalizePreferredFormats(input.value)
            : input.type === "checkbox"
              ? input.checked
              : input.value;
        pathSet(library, input.dataset.field, value);
      });
      library.name = String(library.name || "").trim();
    });
    libraries.forEach((library) => {
      if (!library.id.startsWith(pendingIdPrefix)) return;
      const taken = new Set(
        libraries.filter((other) => other !== library).map((other) => other.id),
      );
      library.id = libraryIdFromName(library.name, taken);
    });
  }

  function render() {
    const host = $("#library-settings");
    host.innerHTML = "";
    const hint = $("#first-library-hint");
    if (hint) hint.hidden = !shouldShowFirstLibraryHint(libraries);
    let migratedFormats = false;
    libraries.forEach((library, index) => {
      if (
        ["comics", "manga"].includes(library.kind) &&
        sameFormats(library.preferred_formats, defaultPreferredFormats("books"))
      ) {
        library.preferred_formats = defaultPreferredFormats(library.kind);
        migratedFormats = true;
      }
      const node = $("#library-form").content.cloneNode(true);
      const card = node.querySelector(".library-form");
      const updateSummary = () => {
        card.querySelector(".library-name").textContent =
          library.name || "New library";
        card.querySelector(".library-icon").dataset.icon = iconForKind(library.kind);
        const items = visibility.count(library.id);
        card.querySelector(".library-summary-meta").textContent =
          [kindLabel(library.kind), storageLabel(library.source.type), Number.isFinite(items) ? `${items.toLocaleString()} items` : ""].filter(Boolean).join(" · ");
      };
      updateSummary();
      if (folderPicker)
        card
          .querySelectorAll('[data-field="source.path"]')
          .forEach((input) => attachFolderBrowse(input, folderPicker));
      // A saved library can be hidden on this device; one still being created cannot yet.
      const advanced = card.querySelector(".library-advanced");
      const optionsToggle = card.querySelector(".library-options-toggle");
      optionsToggle.onclick = () => (advanced.open = !advanced.open);
      advanced.addEventListener("toggle", () => optionsToggle.setAttribute("aria-expanded", advanced.open));
      // The help line stays for screen readers but shows as a hover hint, which keeps the options grid compact.
      advanced.querySelectorAll("label").forEach((label) => {
        const help = label.querySelector(".field-help, .check-field small");
        if (help) label.title = help.textContent;
      });
      const showToggle = card.querySelector(".library-show-toggle");
      const showLabel = card.querySelector(".library-show");
      showLabel.hidden = library.id.startsWith(pendingIdPrefix);
      showToggle.checked = visibility.isVisible(library.id);
      showToggle.setAttribute("aria-label", `Show ${library.name || library.id} on this device`);
      showToggle.onchange = () => visibility.setVisible(library.id, showToggle.checked);
      card.querySelectorAll("[data-field]").forEach((input) => {
        if (input.dataset.field === "scan_every" && library.scan_every && ![...input.options].some((option) => option.value === library.scan_every))
          input.add(new Option(`Every ${library.scan_every}`, library.scan_every));
        if (input.type === "checkbox")
          input.checked = Boolean(pathGet(library, input.dataset.field));
        else if (input.dataset.field === "preferred_formats")
          input.value = (
            pathGet(library, input.dataset.field) ??
            defaultPreferredFormats(library.kind)
          ).join(", ");
        else input.value = pathGet(library, input.dataset.field) || "";
        input.oninput = () => {
          const value =
            input.dataset.field === "preferred_formats"
              ? normalizePreferredFormats(input.value)
              : input.type === "checkbox"
                ? input.checked
                : input.value;
          if (input.dataset.field === "kind")
            applyLibraryKind(library, input.value);
          else pathSet(library, input.dataset.field, value);
          if (input.dataset.field === "kind") {
            card.querySelector('[data-field="preferred_formats"]').value =
              library.preferred_formats.join(", ");
            card.querySelector('[data-field="inference.folder_layout"]').value =
              library.inference.folder_layout;
            card.querySelector('[data-field="source.type"]').value =
              library.source.type;
          }
          renderSource(
            card,
            input.dataset.field === "source.type"
              ? input.value
              : library.source.type,
          );
          renderContentKind(card, library.kind, library);
          updateSummary();
          onDirty();
        };
      });
      card.querySelector(".remove").onclick = () => {
        if (
          !confirmRemoval(
            `Remove “${library.name || "this library"}” from BoboBooks settings?`,
          )
        )
          return;
        libraries.splice(index, 1);
        render();
        onDirty();
      };
      const scanButton = card.querySelector(".scan-library");
      scanButton.disabled = library.id.startsWith(pendingIdPrefix);
      scanButton.title = scanButton.disabled
        ? "Save this library before scanning it"
        : "Find new files and refresh changed metadata";
      scanButton.onclick = () => scanLibrary(card, library);
      card.addEventListener("toggle", () => {
        if (!card.open) return;
        host
          .querySelectorAll(":scope > .library-form[open]")
          .forEach((other) => {
            if (other !== card) other.open = false;
          });
        requestAnimationFrame(() =>
          card.scrollIntoView({ behavior: "smooth", block: "start" }),
        );
      });
      renderSource(card, library.source.type);
      renderContentKind(card, library.kind, library);
      host.append(node);
    });
    if (migratedFormats) onDirty();
  }

  return {
    bind() {
      $("#add-library").onclick = () => {
        libraries.push(newLibrary(libraries.length + 1));
        render();
        onDirty();
        const added = $("#library-settings .library-form:last-child");
        added.open = true;
        added.scrollIntoView?.({ block: "center", behavior: "smooth" });
        added.querySelector("input")?.focus({ preventScroll: true });
      };
    },
    load(nextLibraries = []) {
      libraries = nextLibraries;
      render();
    },
    commit,
    values: () => libraries,
  };
}

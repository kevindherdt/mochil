// Hermes chat page. Conversations live in Hermes; this page keeps only a list of titles and a local copy of the
// transcript so reloading shows the thread immediately. Replies stream in as server-sent events from /api/hermes/chat.
const $ = (selector) => document.querySelector(selector);
const KEY = "bobobooks-hermes-v1";
const root = document.documentElement;
const read = (k) => { try { return localStorage.getItem(k); } catch (_) { return null; } };
const mode = read("bobobooks-theme-mode") || read("bobobooks-theme") || "system";
root.dataset.palette = read("bobobooks-palette") || "twilight";
root.dataset.theme = mode === "system" ? (matchMedia("(prefers-color-scheme: light)").matches ? "light" : "dark") : mode;

const escapeHTML = (value) => String(value ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);

/** A small, safe Markdown subset: fenced code, inline code, bold, italic, paragraphs. Everything is escaped first. */
export function renderMarkdown(text) {
  const parts = String(text).split(/```/);
  return parts.map((part, index) => {
    if (index % 2 === 1) return `<pre><code>${escapeHTML(part.replace(/^[^\n]*\n/, ""))}</code></pre>`;
    return escapeHTML(part).split(/\n{2,}/).filter((p) => p.trim()).map((p) => `<p>${p
      .replace(/`([^`\n]+)`/g, "<code>$1</code>")
      .replace(/\*\*([^*\n]+)\*\*/g, "<strong>$1</strong>")
      .replace(/(^|[\s(])\*([^*\n]+)\*/g, "$1<em>$2</em>")
      .replace(/\n/g, "<br>")}</p>`).join("");
  }).join("");
}

const load = () => { try { return JSON.parse(localStorage.getItem(KEY)) || { current: null, chats: [] }; } catch (_) { return { current: null, chats: [] }; } };
let store = load();
const save = () => { try { localStorage.setItem(KEY, JSON.stringify(store)); } catch (_) { /* the thread still lives in Hermes */ } };
const newId = () => "c" + crypto.randomUUID().replace(/-/g, "").slice(0, 24);
const chat = () => store.chats.find((c) => c.id === store.current);

let abort = null;

function startChat() {
  const existing = store.chats.find((c) => !c.messages.length);
  if (existing) { store.current = existing.id; } else {
    const c = { id: newId(), title: "New chat", updated: Date.now(), messages: [] };
    store.chats.unshift(c);
    store.current = c.id;
  }
  save();
  draw();
}

function drawList() {
  const list = $("#hm-list");
  list.replaceChildren(...store.chats.map((c) => {
    const li = document.createElement("li");
    if (c.id === store.current) li.setAttribute("aria-current", "true");
    const pick = document.createElement("button");
    pick.type = "button"; pick.className = "hm-pick"; pick.textContent = c.title;
    pick.onclick = () => { if (abort) return; store.current = c.id; save(); $("#hm-side").classList.remove("open"); draw(); };
    const del = document.createElement("button");
    del.type = "button"; del.className = "hm-del"; del.textContent = "✕"; del.setAttribute("aria-label", `Remove ${c.title} from this list`);
    del.onclick = () => {
      if (abort) return;
      store.chats = store.chats.filter((x) => x.id !== c.id);
      if (store.current === c.id) store.current = store.chats[0]?.id || null;
      if (!store.current) { startChat(); return; }
      save(); draw();
    };
    li.append(pick, del);
    return li;
  }));
}

function addMessage(role, text, extra = "") {
  const log = $("#hm-log");
  log.querySelector(".hm-empty")?.remove();
  const el = document.createElement("div");
  el.className = `hm-msg ${role === "user" ? "me" : "bot"} ${extra}`.trim();
  if (role === "user") el.textContent = text; else el.innerHTML = renderMarkdown(text);
  log.append(el);
  log.scrollTop = log.scrollHeight;
  return el;
}

function drawLog() {
  const c = chat();
  const log = $("#hm-log");
  log.replaceChildren();
  $("#hm-title").textContent = c.title;
  if (!c.messages.length) {
    const empty = document.createElement("p");
    empty.className = "hm-empty";
    empty.textContent = "Ask Hermes anything. It keeps its own memory, skills and tools.";
    log.append(empty);
    return;
  }
  for (const message of c.messages) addMessage(message.role, message.text, message.error ? "err" : "");
}

function draw() { drawList(); drawLog(); }

function setBusy(busy) {
  $("#hm-send").hidden = busy; $("#hm-stop").hidden = !busy; $("#hm-input").disabled = busy;
  if (!busy) $("#hm-input").focus();
}

async function send(text) {
  const c = chat();
  c.messages.push({ role: "user", text });
  if (c.title === "New chat") c.title = text.length > 48 ? text.slice(0, 47) + "…" : text;
  c.updated = Date.now();
  save(); drawList(); $("#hm-title").textContent = c.title;
  addMessage("user", text);
  const bubble = addMessage("assistant", "", "working");
  let reply = "";
  abort = new AbortController();
  setBusy(true);
  let failure = "";
  try {
    const response = await fetch("/api/hermes/chat", {
      method: "POST", credentials: "same-origin", signal: abort.signal,
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ session: c.id, message: text }),
    });
    if (!response.ok) {
      const body = await response.json().catch(() => ({}));
      throw new Error(body.error || `Request failed (${response.status})`);
    }
    const reader = response.body.getReader();
    const decoder = new TextDecoder();
    let pending = "";
    for (;;) {
      const { value, done } = await reader.read();
      if (done) break;
      pending += decoder.decode(value, { stream: true });
      let cut;
      while ((cut = pending.indexOf("\n")) >= 0) {
        const line = pending.slice(0, cut).trim();
        pending = pending.slice(cut + 1);
        if (!line.startsWith("data:")) continue;
        const data = line.slice(5).trim();
        if (!data || data === "[DONE]") continue;
        try {
          const delta = JSON.parse(data).choices?.[0]?.delta?.content;
          if (delta) { reply += delta; bubble.innerHTML = renderMarkdown(reply); $("#hm-log").scrollTop = $("#hm-log").scrollHeight; }
        } catch (_) { /* a keep-alive or tool-progress line */ }
      }
    }
  } catch (error) {
    if (error.name !== "AbortError") failure = error.message || "Hermes did not answer";
  }
  bubble.classList.remove("working");
  if (failure) {
    bubble.classList.add("err");
    bubble.textContent = reply ? reply + "\n\n" + failure : failure;
  }
  if (reply || failure) c.messages.push({ role: "assistant", text: reply || failure, error: Boolean(failure && !reply) });
  else if (!reply) bubble.remove();
  c.updated = Date.now();
  abort = null;
  save(); setBusy(false);
}

async function status() {
  const el = $("#hm-state");
  try {
    const s = await (await fetch("/api/hermes/status", { credentials: "same-origin" })).json();
    if (!s.configured) { el.textContent = "Not set up: add hermes.url and hermes.key to the config"; el.classList.add("bad"); }
    else if (!s.reachable) { el.textContent = "Hermes is not reachable"; el.classList.add("bad"); }
    else { el.textContent = "Connected"; el.classList.remove("bad"); }
  } catch (_) { el.textContent = "Offline"; el.classList.add("bad"); }
}

const input = $("#hm-input");
const grow = () => { input.style.height = "auto"; input.style.height = Math.min(input.scrollHeight, 160) + "px"; };
input.addEventListener("input", grow);
input.addEventListener("keydown", (event) => {
  if (event.key === "Enter" && !event.shiftKey && !event.isComposing) { event.preventDefault(); $("#hm-form").requestSubmit(); }
});
$("#hm-form").addEventListener("submit", (event) => {
  event.preventDefault();
  const text = input.value.trim();
  if (!text || abort) return;
  input.value = ""; grow();
  void send(text);
});
$("#hm-stop").onclick = () => abort?.abort();
$("#hm-new").onclick = () => { if (!abort) { $("#hm-side").classList.remove("open"); startChat(); } };
$("#hm-menu").onclick = () => $("#hm-side").classList.toggle("open");

if (!chat()) startChat(); else draw();
void status();

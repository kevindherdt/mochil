// Hermes chat page. Conversations are Hermes sessions saved on the server, so any device shows the same list and
// threads. Replies stream in as server-sent events from /api/hermes/chat. The assistant's name comes from Settings.
const $ = (selector) => document.querySelector(selector);
const root = document.documentElement;
const read = (k) => { try { return localStorage.getItem(k); } catch (_) { return null; } };
const write = (k, v) => { try { localStorage.setItem(k, v); } catch (_) { /* the server still has the chat */ } };
const mode = read("bobobooks-theme-mode") || read("bobobooks-theme") || "system";
root.dataset.palette = read("bobobooks-palette") || "twilight";
root.dataset.theme = mode === "system" ? (matchMedia("(prefers-color-scheme: light)").matches ? "light" : "dark") : mode;

const escapeHTML = (value) => String(value ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);

/** A small, safe Markdown subset: fenced code, inline code, bold, italic, paragraphs. Everything is escaped first. */
function renderMarkdown(text) {
  return String(text).split(/```/).map((part, index) => {
    if (index % 2 === 1) return `<pre><code>${escapeHTML(part.replace(/^[^\n]*\n/, ""))}</code></pre>`;
    return escapeHTML(part).split(/\n{2,}/).filter((p) => p.trim()).map((p) => `<p>${p
      .replace(/`([^`\n]+)`/g, "<code>$1</code>")
      .replace(/\*\*([^*\n]+)\*\*/g, "<strong>$1</strong>")
      .replace(/(^|[\s(])\*([^*\n]+)\*/g, "$1<em>$2</em>")
      .replace(/\n/g, "<br>")}</p>`).join("");
  }).join("");
}

const api = async (path, options) => {
  const response = await fetch(path, { credentials: "same-origin", ...options });
  if (!response.ok) {
    const body = await response.json().catch(() => ({}));
    throw new Error(body.error || `Request failed (${response.status})`);
  }
  return response.json();
};
const newId = () => "c" + crypto.randomUUID().replace(/-/g, "").slice(0, 24);

const state = { name: "Hermes", chats: [], current: read("bobobooks-hermes-current") || newId(), messages: [], abort: null };

function setName(name) {
  state.name = name || "Hermes";
  document.title = `${state.name} · BoboBooks`;
  $("#hm-brand").textContent = state.name;
  $("#hm-input").placeholder = `Message ${state.name}`;
}

function drawList() {
  const list = $("#hm-list");
  list.replaceChildren(...state.chats.map((chat) => {
    const li = document.createElement("li");
    if (chat.id === state.current) li.setAttribute("aria-current", "true");
    const pick = document.createElement("button");
    pick.type = "button"; pick.className = "hm-pick"; pick.textContent = chat.title;
    pick.onclick = () => open(chat.id);
    const edit = document.createElement("button");
    edit.type = "button"; edit.className = "hm-del"; edit.textContent = "✎"; edit.setAttribute("aria-label", `Rename ${chat.title}`);
    edit.onclick = () => rename(chat, li, pick);
    const del = document.createElement("button");
    del.type = "button"; del.className = "hm-del"; del.textContent = "✕"; del.setAttribute("aria-label", `Delete ${chat.title}`);
    del.onclick = () => remove(chat, del);
    li.append(pick, edit, del);
    return li;
  }));
}

function rename(chat, li, pick) {
  const input = document.createElement("input");
  input.className = "hm-rename"; input.value = chat.title; input.maxLength = 120; input.setAttribute("aria-label", "Chat name");
  li.replaceChild(input, pick);
  input.focus(); input.select();
  let done = false;
  const finish = async (save) => {
    if (done) return;
    done = true;
    const title = input.value.trim();
    if (save && title && title !== chat.title) {
      try { await api(`/api/hermes/chats/${chat.id}`, { method: "PATCH", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ title }) }); } catch (_) { /* the old name stays */ }
    }
    await refreshList();
  };
  input.onkeydown = (event) => { if (event.key === "Enter") finish(true); else if (event.key === "Escape") finish(false); };
  input.onblur = () => finish(true);
}

// A second tap confirms, so deleting is never one accidental click and needs no pop-up.
function remove(chat, button) {
  if (button.dataset.sure !== "1") {
    button.dataset.sure = "1"; button.textContent = "Delete?";
    setTimeout(() => { button.dataset.sure = ""; button.textContent = "✕"; }, 3000);
    return;
  }
  api(`/api/hermes/chats/${chat.id}`, { method: "DELETE" }).then(async () => {
    if (chat.id === state.current) { state.current = newId(); state.messages = []; write("bobobooks-hermes-current", state.current); drawLog(); }
    await refreshList();
  }).catch(() => { button.textContent = "✕"; });
}

async function refreshList() {
  try { state.chats = (await api("/api/hermes/chats")).chats; } catch (_) { /* keep the list we have */ }
  drawList();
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
  const log = $("#hm-log");
  log.replaceChildren();
  const current = state.chats.find((chat) => chat.id === state.current);
  $("#hm-title").textContent = current?.title || "New chat";
  if (!state.messages.length) {
    const empty = document.createElement("p");
    empty.className = "hm-empty";
    empty.textContent = `Say something to ${state.name}.`;
    log.append(empty);
    return;
  }
  for (const message of state.messages) addMessage(message.role, message.text);
}

async function open(id) {
  if (state.abort) return;
  state.current = id;
  write("bobobooks-hermes-current", id);
  $("#hm-side").classList.remove("open");
  drawList();
  try { state.messages = (await api(`/api/hermes/chats/${id}`)).messages; } catch (error) { state.messages = []; $("#hm-state").textContent = error.message; }
  drawLog();
}

function startChat() {
  if (state.abort) return;
  state.current = newId(); state.messages = [];
  write("bobobooks-hermes-current", state.current);
  $("#hm-side").classList.remove("open");
  drawList(); drawLog(); $("#hm-input").focus();
}

function setBusy(busy) {
  $("#hm-send").hidden = busy; $("#hm-stop").hidden = !busy; $("#hm-input").disabled = busy;
  if (!busy) $("#hm-input").focus();
}

async function send(text) {
  state.messages.push({ role: "user", text });
  addMessage("user", text);
  const bubble = addMessage("assistant", "", "working");
  let reply = "", failure = "";
  state.abort = new AbortController();
  setBusy(true);
  try {
    const response = await fetch("/api/hermes/chat", {
      method: "POST", credentials: "same-origin", signal: state.abort.signal,
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ session: state.current, message: text }),
    });
    if (!response.ok) throw new Error((await response.json().catch(() => ({}))).error || `Request failed (${response.status})`);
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
    if (error.name !== "AbortError") failure = error.message || `${state.name} did not answer`;
  }
  bubble.classList.remove("working");
  if (failure) { bubble.classList.add("err"); bubble.textContent = reply ? `${reply}\n\n${failure}` : failure; }
  if (reply) state.messages.push({ role: "assistant", text: reply });
  else if (!failure) bubble.remove();
  state.abort = null;
  setBusy(false);
  // Hermes names the chat after the first exchange; fetch the list again to pick that up.
  setTimeout(async () => { await refreshList(); const c = state.chats.find((x) => x.id === state.current); if (c) $("#hm-title").textContent = c.title; }, 1500);
}

async function status() {
  const el = $("#hm-state");
  try {
    const s = await api("/api/hermes/status");
    setName(s.name);
    if (!s.configured) { el.textContent = "Not set up: open Settings, Hermes"; el.classList.add("bad"); }
    else if (!s.reachable) { el.textContent = `${state.name} is not reachable`; el.classList.add("bad"); }
    else { el.textContent = "Connected"; el.classList.remove("bad"); }
  } catch (_) { el.textContent = "Offline"; el.classList.add("bad"); }
}

// Back goes to wherever you came from inside the app (the same window, so an installed app stays one window).
$(".hm-back").addEventListener("click", (event) => {
  if (history.length > 1 && document.referrer.startsWith(location.origin)) { event.preventDefault(); history.back(); }
});

const input = $("#hm-input");
const grow = () => { input.style.height = "auto"; input.style.height = Math.min(input.scrollHeight, 160) + "px"; };
input.addEventListener("input", grow);
input.addEventListener("keydown", (event) => {
  if (event.key === "Enter" && !event.shiftKey && !event.isComposing) { event.preventDefault(); $("#hm-form").requestSubmit(); }
});
$("#hm-form").addEventListener("submit", (event) => {
  event.preventDefault();
  const text = input.value.trim();
  if (!text || state.abort) return;
  input.value = ""; grow();
  void send(text);
});
$("#hm-stop").onclick = () => state.abort?.abort();
$("#hm-new").onclick = startChat;
$("#hm-menu").onclick = () => $("#hm-side").classList.toggle("open");
// Another device may have added or changed chats; look again when this tab comes back into view.
document.addEventListener("visibilitychange", () => { if (!document.hidden && !state.abort) void refreshList(); });

(async () => {
  await status();
  await refreshList();
  if (state.chats.some((chat) => chat.id === state.current)) await open(state.current); else drawLog();
})();

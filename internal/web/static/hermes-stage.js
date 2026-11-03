// The stage: the avatar beside the chat, the switcher between avatars, the voice each avatar speaks with, and the
// full-screen voice mode (a big avatar, small captions, one big microphone button).
import { createAvatar } from "./hermes-avatar.js?v=4";

/** The last words worth showing as a caption: the end of the text, cut at a word. */
export function captionText(text, limit = 180) {
  const flat = String(text ?? "").replace(/\s+/g, " ").trim();
  if (flat.length <= limit) return flat;
  const cut = flat.slice(-limit);
  return "…" + cut.slice(cut.indexOf(" ") + 1);
}

export function createStage({ $, api, read, write, analyser, setState, onVoiceMode = () => {}, onChange = () => {} }) {
  const info = { models: [], selected: "", voices: {} };
  let avatar = null, available = false, voiceMode = false;
  const KEY = "bobobooks-hermes-avatar";
  const current = () => info.models.find((model) => model.id === info.selected) || info.models[0];

  function show(on) {
    $("#hm-stage").hidden = !on;
    $(".hm-main").classList.toggle("with-avatar", on);
    if (!on) { avatar?.hide(); avatar = null; onChange(); return; }
    const model = current();
    if (!model) return;
    avatar ??= createAvatar({ host: $("#hm-stage-host"), analyser, onError: (error) => setState("bad", `Avatar: ${error.message}`) });
    void avatar.show(model);
    onChange();
  }

  function setVoiceMode(on) {
    voiceMode = on && available;
    $(".hm-main").classList.toggle("voicemode", voiceMode);
    $("#hm-vm").hidden = !voiceMode;
    if (voiceMode) show(true); else show($("#hm-avatar-on").checked);
    if (voiceMode) document.documentElement.requestFullscreen?.().catch(() => {});
    else if (document.fullscreenElement) document.exitFullscreen?.().catch(() => {});
    onVoiceMode(voiceMode);
  }

  const stage = {
    available: () => available,
    voiceMode: () => voiceMode,
    /** True while an avatar is on screen, so "her voice" means the voice of that avatar. */
    avatarActive: () => available && $("#hm-stage").hidden === false,
    voiceOf: () => info.voices[info.selected] || "",
    async setVoice(voice) {
      const model = info.selected;
      await api("/api/avatar/select", { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ model, voice }) });
      if (voice) info.voices[model] = voice; else delete info.voices[model];
      stage.voiceChanged();
    },
    /** The narration voice for what she says now: the avatar's own, or the default. */
    voiceFor: (fallback) => (available && $("#hm-stage").hidden === false && info.voices[info.selected]) || fallback,
    react: (text) => avatar?.react(text),
    calm: () => avatar?.calm(),
    starting: () => avatar?.voiceStarting(),
    caption(text, who = "") {
      const line = $("#hm-caption");
      line.textContent = text ? captionText(text) : "";
      line.dataset.who = who;
    },
    setStatus(text) { $("#hm-vm-state").textContent = text; },
    mic(listening) { $("#hm-vm-mic").classList.toggle("on", listening); },
    async load() {
      try {
        const data = await api("/api/avatar/models");
        info.models = data.models || []; info.selected = data.selected; info.voices = data.voices || {};
        available = Boolean(data.core) && info.models.length > 0;
      } catch (_) { available = false; }
      const box = $("#hm-avatar-on"), pick = $("#hm-avatar-pick");
      $("#hm-avatar-opt").hidden = $("#hm-avatar-pick-opt").hidden = !available;
      $("#hm-full").hidden = !available;
      if (!available) return;
      box.checked = read(KEY) === "1";
      pick.replaceChildren(...info.models.map((model) => Object.assign(document.createElement("option"), { value: model.id, textContent: model.id === "." ? model.name : model.id.replace(/\/(runtime|[^/]+)$/, (m, last) => (last === "runtime" ? "" : m)), selected: model.id === info.selected })));
      box.onchange = () => { write(KEY, box.checked ? "1" : "0"); show(box.checked); stage.starting(); };
      pick.onchange = async () => {
        info.selected = pick.value;
        try { await api("/api/avatar/select", { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ model: pick.value }) }); } catch (_) { /* it still shows for now */ }
        if (!box.checked && !voiceMode) { box.checked = true; write(KEY, "1"); }
        show(true);
        stage.voiceChanged();
      };
      $("#hm-full").onclick = () => setVoiceMode(true);
      $("#hm-vm-exit").onclick = () => setVoiceMode(false);
      document.addEventListener("keydown", (event) => { if (event.key === "Escape" && voiceMode) setVoiceMode(false); });
      document.addEventListener("fullscreenchange", () => { if (!document.fullscreenElement && voiceMode) setVoiceMode(false); });
      show(box.checked);
      stage.voiceChanged();
    },
    /** Tell the person which voice the chosen avatar speaks with. */
    voiceChanged() { $("#hm-avatar-voice-note").textContent = info.voices[info.selected] ? "Speaks with the voice set for her in Settings, Avatar." : "Speaks with your default voice. Choose another in Settings, Avatar."; },
    setVoiceMode,
  };
  return stage;
}

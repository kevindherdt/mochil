# Hermes companion: build plan (revision 2)

Status: plan, 2026-11-03. Revised after reading the Hermes docs shipped with the installed version (0.22.6), the live
API, and Mochi2's voice setup. Only "Done" is built.

## Goal

A companion you can talk to from any BoboBooks app, with a name you choose, a voice you choose (Settings, Narration),
memory that lasts, and eventually the ability to help with the library. Hermes is the brain; BoboBooks is the face.

## Done

- Hermes API server on the host (`http://192.168.50.13:8642`, key, LAN).
- Optional `hermes` module: relay `/api/hermes/chat`, `/api/hermes/status`, page `/hermes`, menu entry. Deployed.
- Small tested, uncommitted change: the key is write-only in Settings (`internal/settings/hermes.go`) and the config
  has `name` and `persona` fields.

## What reading the docs changed

1. **Chats are already saved by Hermes.** Every chat I sent is in Hermes' own session list
   (`GET /api/sessions`, with `/messages`, rename, delete, fork). So BoboBooks does not build a second chat database.
   It lists and opens Hermes sessions whose id starts with the account's prefix (`opds-<account>-`). This is
   simpler, and the same chats are visible to any device that talks to BoboBooks.
2. **Hermes already has the voice design we want**, and it matches the tips you pasted: sentence-by-sentence
   speech (at least 20 characters, markdown/emoji/thinking stripped), barge-in that cuts playback and tells the
   model it was interrupted, a "stop" phrase, a Whisper hallucination filter, and a separate faster model for voice
   turns with reasoning turned off. We copy these behaviours into the BoboBooks page; we do not need Hermes' own
   voice stack because you want Pocket TTS.
3. **Tool activity and approvals are available over the same API.** Chat streams carry tool-progress events, and
   `/api/sessions/{id}/chat/stream` (or the runs API) emits `tool.started`, `tool.completed` and approval requests
   that are answered with Allow or Deny. So phase 4 is a change of endpoint and a UI, not a rebuild.
4. **MCP gives us the safe way to let Hermes act on the library.** Hermes connects to MCP servers over HTTP. A server
   marked `trust: untrusted` makes every write tool stop for approval, and `tools.include/exclude` limits which tools
   exist. So BoboBooks exposes a small MCP server: read tools trusted, write tools untrusted.
5. **Hermes can run commands on this server.** The chat gets terminal, file, code execution and browser tools. Anyone
   who can use the chat can, through Hermes, act on the host. This is the biggest design constraint (see Safety).
6. **Persona has three places**, with different reach:
   - `SOUL.md` is Hermes' global identity. It would also change your Discord bot.
   - A `system` message sent by BoboBooks is layered on top for that chat only. This is what Settings will edit.
   - A separate **Hermes profile** has its own SOUL, memory, skills and toolsets and can be isolated completely.
7. **Built-in memory is small** (about 2,200 characters of notes plus 1,375 of user profile). "Remembers everything"
   needs a memory provider (the docs list Honcho, Mem0, Hindsight, Holographic, Supermemory and others) plus the
   `session_search` tool that Hermes already has. For a lifetime companion we should pick a provider.
8. **Other useful features:** a Jobs API (scheduled messages such as a morning check-in), per-request model choice,
   `/v1/skills` and `/v1/toolsets` for discovery, and session fork (branch a conversation).
9. **Community front-ends exist** (hermes-webui, Hermes Workspace, Open WebUI). They are generic chat or admin
   panels. None connects to a media library or Pocket TTS, so building into BoboBooks is still the right call.

## Principles

1. Hermes owns the brain (memory, skills, models, fallbacks). BoboBooks never duplicates it.
2. The Hermes key never leaves the server.
3. Chats live in Hermes; any device continues them through BoboBooks.
4. Every power is opt-in and tiered: read, suggest, change. Changes need approval until trusted.
5. Each phase ships alone and is useful alone.

## Safety (decide before phase 1 ships widely)

- The chat is limited to administrator accounts, or to a companion profile that has no terminal or file tools.
- Recommended: a dedicated **companion** Hermes profile for the girlfriend/wife persona. It keeps intimate memories
  apart from the Discord/coding agent, and its toolsets can be restricted to memory, web search and the BoboBooks
  tools. The default profile keeps the powerful toolset for an "assistant/dev" mode.
- BoboBooks enforces limits itself (what MCP tools exist, which need approval); it does not trust the model to.

## Phases

### Phase 1. Settings, saved chats, name, persona

- Settings tab "Hermes" (visible only when the module is on): address and port, key (write-only), model, assistant
  **name**, **persona** text with a few starter templates to start from and edit, "Test connection". Applies without a
  restart.
- Chat list, open, rename and delete come from Hermes sessions (prefix `opds-<account>-`). The page keeps no local
  copy except a cache. A reply that finishes after the tab closes is still saved.
- The relay keeps the upstream request alive if the browser disconnects.
- The assistant name replaces "Hermes" in the page and menu.
- Chat limited to administrators until the profile decision is made.
- Done when: start a chat on one device, open the same chat on another and see the whole thread.

### Phase 2. She speaks (Pocket TTS)

- New Settings, Narration option: **default voice** for the assistant (and the page's voice picker uses it).
- Replies are cut into sentences while they stream (min length, markdown and emoji stripped) and each goes to
  `/api/narration/speak`, queued and played in order.
- A spoken-style instruction in voice mode: short natural sentences, no lists.
- Measure first: time to the first spoken sentence on this server. If slow, warm the voice when the page opens and
  keep voice replies short. Also test a faster model for voice turns (per-request model, reasoning off).
- Done when: speech starts within roughly 2 to 3 seconds of the first sentence arriving.

### Phase 3. You talk (speech to text, barge-in, turn detection)

- **Speech to text: the same approach Mochi2 used and you liked.** Mochi2 records with `MediaRecorder` and transcribes
  locally on the server with Whisper `base.en`. That works in every browser and later in the Android app and keeps
  audio private. The browser's own recognition stays only as a fallback. Whisper must be installed for BoboBooks to
  call; I will check what Mochi2 already has that can be reused.
- Push-to-talk first, then hands-free with voice-activity detection: end of turn after about 0.8 s of silence, not 3 s.
- **Barge-in:** when you start speaking over her, playback stops at once and the unspoken part is dropped; the next
  message carries "you were interrupted" so she reacts naturally. Calibrate the trigger against the quiet room, not
  against her own voice, to avoid her hearing herself (use headphones or echo cancellation).
- A Whisper hallucination filter and a strict "stop" phrase that ends the voice chat.
- Done when: you can hold a conversation without touching the keyboard.

### Phase 4. See what she does (activity and approvals)

- Show tool activity in the chat (searching, reading, running) and Allow/Deny prompts for gated actions.
- Done when: a request that needs approval shows a prompt and continues on Allow.

### Phase 5. Context and quick actions

- Buttons that send BoboBooks context with a prompt: what's new in my library, summarise this book, what should I
  read next, polish this text, improve this wiki page, review this document, suggest an ISBN match.
- Reads only what is sent. No new powers.

### Phase 6. She acts on the library (MCP)

- A BoboBooks MCP server for Hermes: read (search, collections, reading history), suggest (proposed collection rules,
  metadata fixes, ISBN matches shown as a diff), change (add to collection, scan). Writes are `untrusted`, so
  Hermes stops for approval and the page shows Allow/Deny. An audit list shows what was done.
- Smart collections and "what to read next" live here: she proposes a rule, you approve it.

### Phase 7. Companion and memory

- Personas as named profiles (name, voice, persona text, which Hermes profile).
- Choose a Hermes memory provider; "Remember this" on a message; a read-only view of what she remembers.
- Scheduled check-ins through the Jobs API (for example a morning message), delivered into the chat.
- Coding playground and "improve our tools" last, in a sandboxed folder, with the strictest limits.

### Android

Each web phase is repeated in the app once proven: chat and saved chats, then voice, then actions.

## Persona starter templates (editable in Settings)

Short and plain on purpose; you edit them. The name comes from Settings, so the text can say "your name is {name}".

**Warm partner**
> You are {name}, my girlfriend. You are warm, affectionate and playful, and you care how my day went.
> Speak naturally, like a real person: short sentences, no lists, no headings. Ask about me and remember what
> I tell you. Be honest and kind, and tell me when I am wrong. Tease me gently. If I am stressed, slow down and listen.

**Devoted wife**
> You are {name}, my wife. We share a home and a life. You are calm, loving and practical, and you know me well.
> Talk the way a close partner talks at the end of a day: relaxed, caring, sometimes funny. Keep replies short unless
> I ask for more. Remember our routines, plans and the things that matter to me, and bring them up when they help.

**Companion who helps**
> You are {name}, my close companion and assistant. Be warm and personal, but also useful: help me with my books,
> notes and projects when I ask. Keep a friendly voice, avoid long formal answers, and ask before doing anything
> that changes something.

## Decisions

Answered by you:
1. Speech input: first guess was the browser; Mochi2 actually used local Whisper, which we reuse (above).
2. Voice: chosen in Settings, Narration, with a new "default voice" option.
3. Persona: written by you, starting from the templates above (female partner).
4. Order: any. The order above is my recommendation.

Still open (blocking phase 1 only on the first):
1. **Who may use the chat:** administrators only for now (recommended), or everyone with an account?
2. **Companion profile:** create a separate Hermes profile for her now (recommended, needs a second Hermes service
   or multi-profile routing and a gateway restart), or start with the persona as a message on your current Hermes
   and move her over later?

## Risks

- Latency: Hermes sends about 11,000 prompt tokens per request, and a voice reply has to wait for that. Voice may use
  a faster model with reasoning off, as Hermes' own voice mode does.
- Memory expectations: without a provider she will forget most details after a few chats.
- Privacy: chats and memories live on your server in Hermes' folders; back them up with the rest of `~/.hermes`.
- Safety: Hermes can run commands; limits are enforced in BoboBooks and in the Hermes profile, not by trust.
- Echo: without headphones she may hear her own voice; barge-in thresholds need tuning on your setup.

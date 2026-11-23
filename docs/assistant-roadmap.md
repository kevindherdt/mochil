# The assistant: what it is now, and where it could go

Kevin, 23 Nov 2026: *"the configuring of hermes or openai api endpoint seem like something important that should be
possible since most people wont run ai the same i do if at all"* — followed by a much larger list of possibilities
(multiple endpoints, Hermes profiles, a programming workspace with tool calls and diffs, harness functionality).

This file is the honest map: what exists, what was just built, and what is an idea rather than a plan.

## What exists today

The assistant is one screen (`/lyana`) talking to one endpoint.

- **Transport.** `POST /api/hermes/chat` proxies to `<url>/v1/chat/completions` — the OpenAI wire format — and streams
  the reply back as Server-Sent Events. This is why a plain OpenAI-compatible endpoint works for the chat itself.
- **Hermes-only extras.** The conversation list (`GET /api/sessions`), the "here is the book I mean" cards
  (`hermes.cards`), the memory panel and the avatar all come from a Hermes gateway. A plain endpoint has none of them;
  since 0.1.89 a missing session API reads as an empty list rather than an error.
- **Settings.** `hermes.url`, `hermes.key`, `hermes.model`, `hermes.name`, `hermes.persona` in `config.json`. The key is
  redacted on read and preserved when a save leaves it blank.
- **Since 0.1.90** the endpoint is settable from Settings → Assistant (address, model, key, name, test connection), so a
  new install does not need to hand-edit JSON.

## Ideas, in the order they would pay off

1. **More than one endpoint.** A list of saved endpoints, and a picker on the chat screen or per conversation. The chat
   transport already takes a settings struct; the work is a list in the config document, a selector in the UI, and
   deciding what happens to the Hermes-only features when the active endpoint is not a gateway.
2. **Hermes profiles as endpoints.** One gateway already serves many profiles (`/p/<profile>`). Making that a first-class
   thing — "this chat is my companion profile, that one is my coding profile" — is mostly UI once (1) exists.
3. **Model and reasoning per chat.** Pass-through fields on the request, surfaced as a control on the composer. Depends on
   the endpoint accepting them; the proxy should not pretend otherwise.
4. **A workspace mode.** Render what a coding agent produces: tool calls, diffs, the model's reasoning, compression
   events. Two of the events already exist in the stream (`hermes.waiting`, and the legacy `hermes.tool.progress`) and
   are currently discarded by the client. This is the "frontend for Hermes" idea, and it is a message-model change, not
   new plumbing.
5. **Harness functionality.** Running work rather than talking about it. A different product with its own security
   surface (what runs, as whom, with which files reachable). Deliberately out of scope until (4) exists.

## What this is not

Not a promise, and not a design that has been agreed. Items 1 and 3 are small enough to do on request; item 4 is a
project; item 5 is a decision about what Mochil is for.

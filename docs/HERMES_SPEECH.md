# Hermes using this server's voice and speech recognition

Hermes can use any server that speaks the OpenAI audio format for its voice (TTS) and its speech recognition (STT).
BoboBooks answers that format with the narration module it already has (Pocket TTS and faster-whisper), so Hermes
needs no cloud voice and nothing new runs for speech. This is separate from the BoboBooks chat, which already has
its own voice.

Needs: the Narration module on, with the voice runtime installed (Settings, Narration).

## Turn it on

1. Settings, Hermes, "Voice for Hermes itself": press **Make a key**, copy it, **Save changes**. The key is stored
   only on the server and is hidden afterwards. Blank means the endpoints do not exist.
2. In Hermes (`~/.hermes/config.yaml`, and the key in `~/.hermes/.env`), for each profile that should use it:

```yaml
tts:
  provider: openai
  openai:
    base_url: http://<this server>:<port>/v1     # the address you open BoboBooks on, plus /v1
    model: tts-1                                  # ignored by this server
    voice: alba                                   # a BoboBooks voice id or name; unknown names use the default voice
stt:
  provider: openai
```

```
VOICE_TOOLS_OPENAI_KEY=<the speech key>
STT_OPENAI_BASE_URL=http://<this server>:<port>/v1
```

Restart the Hermes gateway after changing it.

## What it serves

| Route | Does |
|---|---|
| `POST /v1/audio/speech` | `{input, voice, response_format}` returns audio. `wav` (default), `pcm`, and `mp3`/`opus`/`aac`/`flac` through ffmpeg (falls back to wav) |
| `POST /v1/audio/transcriptions` | multipart `file` returns `{"text": ...}` (or plain text with `response_format=text`) |

Both need `Authorization: Bearer <speech key>`; no other route accepts it, and a signed-in session does not open them.
Speech recognition is English only (`base.en`). One speech request runs at a time; a second gets 429.

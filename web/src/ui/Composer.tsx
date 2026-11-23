// Composer — a message input with a send button, plus an optional microphone.
//
// History worth keeping: this shipped field + send only, with a comment claiming the mic was a real gap because no
// dictation path existed on /next. That was half stale: `/api/narration/transcribe` has existed all along
// (internal/web/narration_transcribe.go — raw audio bytes in, `{ text }` out). The mic is now real: tap to record,
// tap again to stop, text lands in the field (or is sent immediately when hands-free is on). The `+` is still
// absent on purpose — neither `/api/hermes/chat` nor the transcription path accepts an image or a document, so a
// paperclip would open a file picker that could not send anything (Kevin's standing rule: no control that does
// nothing).
import { useEffect, useRef, useState } from "react";
import { Mic, Send, Square } from "lucide-react";
import styles from "./Composer.module.css";

export interface ComposerProps {
  value: string;
  onChange: (value: string) => void;
  onSend: () => void;
  disabled?: boolean;
  placeholder?: string;
  /** Omitted when speech recognition is not set up on this server — the mic is then not drawn at all. */
  onTranscribe?: ((recording: Blob) => Promise<string | undefined>) | undefined;
  /** Receives the transcribed text; hands-free sends it immediately, otherwise it fills the field. */
  onTranscribed?: ((text: string) => void) | undefined;
}

export function Composer({
  value,
  onChange,
  onSend,
  disabled = false,
  placeholder = "Message",
  onTranscribe,
  onTranscribed,
}: ComposerProps) {
  const recorderRef = useRef<MediaRecorder | null>(null);
  const chunksRef = useRef<Blob[]>([]);
  const [recording, setRecording] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // A recorder left running when the screen unmounts would hold the microphone open — stop it and release the
  // stream, or the browser keeps its "recording" indicator until the tab closes.
  useEffect(() => {
    return () => {
      const recorder = recorderRef.current;
      if (recorder !== null && recorder.state !== "inactive") recorder.stop();
      recorder?.stream.getTracks().forEach((track) => track.stop());
    };
  }, []);

  async function startRecording() {
    if (onTranscribe === undefined || busy) return;
    setError(null);
    try {
      const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
      const recorder = new MediaRecorder(stream);
      chunksRef.current = [];
      recorder.ondataavailable = (event) => {
        if (event.data.size > 0) chunksRef.current.push(event.data);
      };
      recorder.onstop = () => {
        stream.getTracks().forEach((track) => track.stop());
        const blob = new Blob(chunksRef.current, { type: recorder.mimeType || "audio/webm" });
        if (blob.size === 0) return;
        setBusy(true);
        void onTranscribe(blob)
          .then((text) => {
            if (text !== undefined && text.trim() !== "") onTranscribed?.(text.trim());
            else setError("Nothing was heard — try again closer to the microphone.");
          })
          .catch((caught: unknown) => setError(caught instanceof Error ? caught.message : "Could not transcribe that recording."))
          .finally(() => setBusy(false));
      };
      recorderRef.current = recorder;
      recorder.start();
      setRecording(true);
    } catch {
      setError("The microphone could not be opened. Check this site's microphone permission.");
    }
  }

  function stopRecording() {
    const recorder = recorderRef.current;
    if (recorder !== null && recorder.state !== "inactive") recorder.stop();
    setRecording(false);
  }

  return (
    <div>
      <form
        className={styles.row}
        onSubmit={(event) => {
          event.preventDefault();
          onSend();
        }}
      >
        <input
          className={styles.input}
          value={value}
          placeholder={placeholder}
          aria-label={placeholder}
          disabled={disabled}
          onChange={(event) => onChange(event.target.value)}
        />
        {onTranscribe !== undefined && (
          <button
            type="button"
            className={styles.send}
            aria-label={recording ? "Stop recording" : "Speak a message"}
            aria-pressed={recording}
            disabled={disabled || busy}
            onClick={() => (recording ? stopRecording() : void startRecording())}
          >
            {recording ? <Square size={15} /> : <Mic size={16} />}
          </button>
        )}
        <button type="submit" className={styles.send} aria-label="Send" disabled={disabled || busy || value.trim() === ""}>
          <Send size={16} />
        </button>
      </form>
      {(busy || error !== null) && (
        <p style={{ margin: "var(--space-4) 0 0", fontSize: "11px", color: error === null ? "var(--color-muted)" : "var(--color-error)" }}>
          {busy ? "Transcribing…" : error}
        </p>
      )}
    </div>
  );
}

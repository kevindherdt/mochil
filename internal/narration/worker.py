"""Narration worker: keeps one Pocket TTS model loaded and speaks one sentence per request.

Protocol: one JSON object per line on stdin, one per line on stdout. The real
stdout is reserved for replies; anything a library prints goes to stderr.
  request:  {"id": 1, "text": "...", "voice": "alba" | "/path/state.safetensors" | "/path/sample.wav"}
  reply:    {"id": 1, "ok": true, "sample_rate": 24000, "pcm": "<base64 int16 LE>", "seconds": 1.2, "took": 0.5}
            {"id": 1, "ok": false, "code": "..."}
A first line {"ready": true, "load_seconds": N, "sample_rate": N} is sent once the model is loaded.
"""
import base64
import json
import os
import re
import sys
import time
import unicodedata

reply_stream = sys.stdout
sys.stdout = sys.stderr

MAX_TEXT = 1200
MAX_VOICES = 4


def speakable(text):
    """One sentence of book text, made safe for a model trained on punctuated sentences."""
    text = ''.join(ch for ch in text if unicodedata.category(ch) not in ('So', 'Cs', 'Co', 'Cc') or ch in '\n\t')
    text = re.sub(r'\s+[—–-]\s+|—|–', ', ', text)
    text = re.sub(r'[*_`#~|>\[\]{}]+', ' ', text)
    text = re.sub(r'\s+', ' ', text).strip(' ,;')
    if not re.search(r'\w', text):
        return ''
    core = text.rstrip('"\'”’»)')
    if core and core[-1] in ':;,':
        text = core[:-1].rstrip() + '.' + text[len(core):]
    elif core and core[-1] not in '.!?…':
        text += '.'
    return text


def send(value):
    reply_stream.write(json.dumps(value) + '\n')
    reply_stream.flush()


def main():
    config = json.loads(sys.argv[1]) if len(sys.argv) > 1 else {}
    os.environ['HF_HOME'] = config.get('cache') or os.path.expanduser('~/.cache/huggingface')
    os.environ['OMP_NUM_THREADS'] = str(config.get('threads', 2))
    os.environ['OPENBLAS_NUM_THREADS'] = '1'
    os.environ['HF_HUB_DISABLE_IMPLICIT_TOKEN'] = '1'
    if config.get('offline'):
        os.environ['HF_HUB_OFFLINE'] = '1'
    if config.get('token'):
        os.environ['HF_TOKEN'] = config['token']
        os.environ['HF_HUB_DISABLE_IMPLICIT_TOKEN'] = '0'
    started = time.perf_counter()
    import numpy as np
    import torch
    torch.set_num_threads(config.get('threads', 2))
    torch.set_num_interop_threads(1)
    from pocket_tts import TTSModel
    torch.set_num_threads(config.get('threads', 2))  # importing pocket_tts resets the count
    model = TTSModel.load_model(language=config.get('language') or 'english', quantize=config.get('quantize', True), temp=config.get('temperature', 0.3))
    voices = {}
    send({'ready': True, 'load_seconds': time.perf_counter() - started, 'sample_rate': model.sample_rate})

    for line in sys.stdin:
        try:
            request = json.loads(line)
        except ValueError:
            continue
        identifier = request.get('id')
        began = time.perf_counter()
        try:
            text = speakable(str(request.get('text', ''))[:MAX_TEXT])
            key = str(request.get('voice') or 'alba')
            if key not in voices:
                if len(voices) >= MAX_VOICES:
                    voices.pop(next(iter(voices)))
                voices[key] = model.get_state_for_audio_prompt(key)
            if not text:
                send({'id': identifier, 'ok': True, 'sample_rate': model.sample_rate, 'pcm': '', 'seconds': 0, 'took': 0})
                continue
            parts = []
            for chunk in model.generate_audio_stream(voices[key], text, copy_state=True):
                part = chunk.detach().cpu().numpy() if hasattr(chunk, 'detach') else np.asarray(chunk)
                parts.append(part.reshape(-1))
            audio = np.concatenate(parts) if parts else np.zeros(0, dtype=np.float32)
            if not len(audio) or not np.isfinite(audio).all():
                raise ValueError('invalid_audio')
            pcm = (np.clip(audio, -1, 1) * 32767).astype('<i2').tobytes()
            send({'id': identifier, 'ok': True, 'sample_rate': model.sample_rate,
                  'pcm': base64.b64encode(pcm).decode('ascii'),
                  'seconds': len(audio) / model.sample_rate, 'took': time.perf_counter() - began})
        except Exception as error:  # never echo exception text back to a client
            print('narration worker error:', repr(error)[:300], file=sys.stderr, flush=True)
            send({'id': identifier, 'ok': False, 'code': 'generation_failed'})


if __name__ == '__main__':
    main()

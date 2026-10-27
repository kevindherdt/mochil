export const videoPlayerHTML = `
  <header>
    <div class="video-heading">
      <strong id="video-title"></strong><small><span id="video-runtime"></span><span id="video-playback-mode"></span></small>
    </div>
    <div class="video-player-actions">
      <details class="track-menu" id="track-menu" hidden>
        <summary aria-label="Choose audio and subtitles" title="Audio and subtitles">
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 10v4M8 7v10M12 5v14M16 8h4M16 12h4M16 16h4" /></svg>
        </summary>
        <div>
          <label id="audio-track-field">Audio<select id="audio-track"></select></label>
          <label id="subtitle-track-field">Subtitles<select id="subtitle-track"></select></label>
        </div>
      </details>
      <button id="video-close" aria-label="Close video">
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="m7 7 10 10M17 7 7 17" /></svg>
      </button>
    </div>
  </header>
  <div class="video-stage">
    <video id="video-element" controls playsinline preload="metadata"></video>
    <figure class="video-preview" id="video-preview" hidden aria-hidden="true">
      <span id="video-preview-image"></span>
      <figcaption id="video-preview-time"></figcaption>
    </figure>
  </div>
  <p id="video-message" role="status"></p>`;

export function mountVideoPlayer(document) {
  if (document.getElementById("video-player")) return;
  const player = document.createElement("dialog");
  player.className = "video-player";
  player.id = "video-player";
  player.innerHTML = videoPlayerHTML;
  document.body.append(player);
}

// Preview follows focus/hover; only activation changes selection or announces it.
export function bindEpisodeOverview(root, episodes) {
  const buttons = [...root.querySelectorAll('[data-episode-index]')];
  const title = root.querySelector('[data-episode-title]');
  const description = root.querySelector('[data-episode-description]');
  const announcement = root.querySelector('[data-episode-announcement]');
  let selected = null;
  const episodeFor = button => {
    const index = Number(button?.dataset.episodeIndex);
    return button && Number.isInteger(index) ? episodes[index] : null;
  };
  const preview = button => {
    const episode = episodeFor(button);
    if (!episode) return;
    title.textContent = episode.displayTitle;
    description.textContent = typeof episode.overview === 'string' && episode.overview.trim() ? episode.overview : 'No description available.';
  };
  const fromEvent = event => event.target.closest?.('[data-episode-index]') || event.target.closest?.('.video-episode-card')?.querySelector('[data-episode-index]');
  buttons.forEach(button => button.setAttribute('aria-pressed', String(button === selected)));
  root.addEventListener('focusin', event => preview(fromEvent(event)));
  root.addEventListener('pointerover', event => { if (event.pointerType === 'mouse') preview(fromEvent(event)); });
  root.addEventListener('click', event => {
    const button = event.target.closest?.('[data-episode-index]');
    if (!episodeFor(button)) return;
    preview(button);
    buttons.forEach(candidate => candidate.setAttribute('aria-pressed', String(candidate === button)));
    if (selected !== button) {
      selected = button;
      announcement.textContent = `${title.textContent}. ${description.textContent}`;
    }
  });
  preview(buttons[0]);
}

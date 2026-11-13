// Hover and focus preview; only the episode button starts playback.
let nextDescriptionID = 0;
export function bindEpisodeOverview(root, episodes) {
  const buttons = [...root.querySelectorAll('[data-episode-index]')];
  const title = root.querySelector('[data-episode-title]');
  const description = root.querySelector('[data-episode-description]');
  const toggle = root.querySelector('[data-episode-toggle]');
  const overview = root.querySelector('.video-episode-overview');
  description.id = `episode-preview-description-${++nextDescriptionID}`;
  toggle.setAttribute('aria-describedby', description.id);
  let current = null;
  const setExpanded = expanded => {
    overview.classList.toggle('is-expanded', expanded);
    toggle.setAttribute('aria-expanded', String(expanded));
    toggle.textContent = expanded ? 'Show less' : 'Show full description';
  };
  const preview = button => {
    const index = Number(button?.dataset.episodeIndex);
    const episode = button && Number.isInteger(index) ? episodes[index] : null;
    if (!episode || button === current) return;
    current = button;
    setExpanded(false);
    title.textContent = episode.displayTitle;
    description.textContent = typeof episode.overview === 'string' && episode.overview.trim() ? episode.overview : 'No description available.';
  };
  const fromEvent = event => event.target.closest?.('[data-episode-index]') || event.target.closest?.('.video-episode-card')?.querySelector('[data-episode-index]');
  root.addEventListener('focusin', event => preview(fromEvent(event)));
  root.addEventListener('pointerover', event => { if (event.pointerType === 'mouse') preview(fromEvent(event)); });
  root.addEventListener('click', event => {
    if (event.target.closest?.('[data-episode-toggle]')) {
      setExpanded(toggle.getAttribute('aria-expanded') !== 'true');
    } else if (event.target.closest?.('.video-episode-preview')) {
      preview(fromEvent(event));
      toggle.focus();
    }
  });
  preview(buttons[0]);
}

const HTML = `
  <div class="system-card settings-fields" id="login-look-card">
    <label>Sign-in background<select id="login-background"><option value="glow">Glow (warm amber and violet light)</option><option value="spines">Book spines (faded, drifting)</option></select></label>
    <small>What is behind the sign-in card, for every device. Saved with the other settings.</small>
  </div>`

/** One server-wide appearance choice: the sign-in screen backdrop. */
export function createLoginLookSettings({ document, $, onDirty = () => {} }) {
  const field = () => $('#login-background')
  function mount() {
    if (field()) return
    document.querySelector('[data-settings-panel="appearance"]')?.insertAdjacentHTML('beforeend', HTML)
    field()?.addEventListener('input', onDirty)
  }
  return {
    load(settings) { mount(); if (field()) field().value = settings?.login_background === 'spines' ? 'spines' : 'glow' },
    write(settings) { mount(); settings.appearance = { login_background: field()?.value === 'spines' ? 'spines' : 'glow' } },
  }
}

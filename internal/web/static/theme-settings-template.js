export const themeSettingsHTML = `
  <section class="settings-panel" data-settings-panel="appearance" hidden>
    <header><h2>Appearance</h2><p>How BoboBooks looks and reads in this browser.</p></header>
    <div class="system-card appearance-settings">
      <label>Theme family<select id="theme-palette"><optgroup label="Calm"><option value="bobobooks">BoboBooks (warm)</option><option value="dusk">Dusk (slate blue)</option><option value="twilight">Twilight (violet)</option><option value="tide">Tide (soft blue)</option><option value="rosewood">Rosewood (warm rose)</option><option value="ember">Ember (glow)</option></optgroup><optgroup label="Other"><option value="eink">E-ink</option><option value="manjaro">Manjaro-inspired</option><option value="ubuntu">Ubuntu-inspired</option><option value="material">Material-inspired</option></optgroup></select></label>
      <small>Calm palettes use soft mid-tones that are easy on the eyes. E-ink removes shadows and uses maximum contrast.</small>
      <label>Brightness<select id="theme-mode"><option value="system">Follow device</option><option value="light">Light</option><option value="dark">Dark</option></select></label>
      <small>Saved only in this browser. The header button still gives you a quick light/dark switch.</small>
      <label class="check-field"><input type="checkbox" id="reduce-motion"><span><strong>Reduce animations</strong><small>Panels, lists and page changes happen at once instead of sliding or fading. On by default with the E-ink theme and when your device asks for less motion.</small></span></label>
      <label>Tap zones in books<select id="tap-zones-default"><option value="edges">Edges</option><option value="one hand">One hand</option><option value="off">Off</option></select></label>
      <small>Edges turns the page at the outer quarters. One hand goes back from the left fifth and forward from the rest. The middle always shows the menu, except with Off, where every tap does.</small>
    </div>
  </section>`;

export function mountThemeSettings(document) {
  if (document.querySelector('[data-settings-panel="appearance"]')) return;
  document
    .querySelector("#settings-view")
    .insertAdjacentHTML("beforeend", themeSettingsHTML);
}

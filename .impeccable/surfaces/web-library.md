# Web library and administration surface

## Mode

Operate

## Build authority

Code-led redesign pinned by the user. The earlier e-ink comp is historical and
does not govern this surface. Direction seed round `95a2219f` was considered;
its assigned hardware-control form was rejected because it contradicted the
user's explicit request for fewer controls and more edge-to-edge content.
Android mobile is the shared interaction reference: web, phone, TV, and e-ink
use the same restrained hierarchy, recognizable icons, library visibility model,
and terminology. Density and navigation adapt to the viewport and input method;
mobile layouts are not copied literally onto desktop.
Quality-bar reference: the cover-led compositional confidence of
`https://impeccable.style/worlds/cards/posters-covers-sleeves-yeye-pop-sleeve-hero.webp`,
without borrowing its saturated palette or portrait composition.

## Direction contract

BoboBooks behaves like a warm modern cinema library: espresso or oat canvas,
apricot active states, literary serif titles, and precise humanist controls.
Covers provide the chromatic field. A slim borderless masthead scrolls with the
page and keeps only the wordmark, Settings, and theme visible; OPDS lives inside
Settings. Browsing switches between collapsed Series List, visual
Series Covers, and All Books through one compact control. The `#`/A–Z row stays
swipeable and sticky. The reader removes the shell
edge-to-edge and restores controls only on tap, pointer movement, or keyboard
focus. Settings use the same typesetting and rule system but favor an honest
split list/detail workspace over decorative cards. Errors name the storage
operation and recovery. Empty-cover states remain typographic artifacts, never
generic placeholders.

## Component grammar

- Corners are nearly square; only compact controls use 12px rounding.
- Hairline ink rules separate regions; broad shadows are reserved for lifted
  book covers and the mobile detail sheet.
- Serif display: high-contrast editorial face. Sans: humanist and compact.
- Vermilion denotes selection, progress, destructive confirmation, and focus.
- Controls use authored 1.75px line icons and text labels.

## Visible inventory

| Ingredient | Commitment | Medium |
| --- | --- | --- |
| Masthead | Wordmark plus Settings and theme; OPDS is progressively disclosed in Settings | Semantic HTML + authored SVG |
| Search and library switcher | One quiet top reading line | HTML controls |
| Cover field | Dense responsive field, 6–8 columns desktop | Real cover endpoint + typographic fallback |
| Series index | Collapsed-by-default rows with counts and lazy cover grids | Native details/summary + JSON API |
| Series covers | Representative earliest-volume cover, name, count, focused drill-in | JSON API + cover cache |
| Theme | Device-aware warm dark/light modes with remembered override | CSS custom properties + localStorage |
| Book card | Aligned cover, title, author, direct Read and Download actions | Semantic HTML |
| Settings | Library list and storage-aware editor | HTML forms + JSON API |
| EPUB reader | Edge-to-edge Foliate viewer with minimal overlay | Foliate web components |
| Paper material | Subtle fiber across shell, absent from reader | Generated raster texture or accepted omission if imperceptible |
| Type | Editorial serif and humanist sans | Self-hosted WOFF2 |

## Non-literal parts

Generated cover titles and descriptions are compositional examples, not product
data. The implementation uses the user's indexed books, honest missing-cover
fallbacks, and no invented metadata.

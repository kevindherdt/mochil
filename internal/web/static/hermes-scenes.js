// The scenes behind the avatar. They are plain gradients, so there is nothing to download; "image" is the one picture
// the administrator uploads (Settings of the chat). The frame says how big the model sits and where.

// A drawn scene: a small SVG (400x220, scaled to cover the stage) turned into a CSS background.
const drawn = (svg) => `center / cover no-repeat url("data:image/svg+xml,${encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 220" preserveAspectRatio="xMidYMid slice">${svg}</svg>`)}")`;

const room = drawn(`
<defs>
 <linearGradient id="w" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#3f2c3d"/><stop offset="1" stop-color="#5a3d4a"/></linearGradient>
 <linearGradient id="f" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#7a5239"/><stop offset="1" stop-color="#5a3b29"/></linearGradient>
 <radialGradient id="l" cx=".5" cy=".5" r=".5"><stop offset="0" stop-color="#ffd698" stop-opacity=".75"/><stop offset="1" stop-color="#ffd698" stop-opacity="0"/></radialGradient>
 <linearGradient id="n" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#1c2748"/><stop offset="1" stop-color="#3b4f7e"/></linearGradient>
</defs>
<rect width="400" height="220" fill="url(#w)"/>
<rect y="132" width="400" height="6" fill="#33232f"/>
<rect y="138" width="400" height="82" fill="url(#f)"/>
<g stroke="#4d3223" stroke-width="1" opacity=".5"><path d="M0 160H400M0 186H400M70 138L40 220M190 138L175 220M310 138L330 220"/></g>
<rect x="18" y="30" width="86" height="82" rx="4" fill="#2a1d29"/>
<rect x="23" y="35" width="76" height="72" fill="url(#n)"/>
<circle cx="78" cy="56" r="9" fill="#f6efd2"/><circle cx="82" cy="53" r="8" fill="#2c3a63"/>
<g fill="#fff"><circle cx="38" cy="50" r="1"/><circle cx="55" cy="72" r="1.2"/><circle cx="88" cy="88" r=".9"/><circle cx="44" cy="96" r=".8"/></g>
<path d="M23 107V86l14-6 12 8 14-8 14 6 10-4v25z" fill="#1a2038"/>
<path d="M61 35v72M23 71h76" stroke="#2a1d29" stroke-width="3"/>
<path d="M8 22c10 0 22 4 24 30 2 28-2 54-6 66H8z" fill="#8e4b5a"/><path d="M114 22c-10 0-22 4-24 30-2 28 2 54 6 66h18z" fill="#8e4b5a"/>
<rect x="4" y="20" width="118" height="4" rx="2" fill="#4a2b33"/>
<ellipse cx="338" cy="72" rx="78" ry="70" fill="url(#l)"/>
<g><rect x="326" y="104" width="24" height="5" rx="2" fill="#3a2a2a"/><rect x="336" y="76" width="4" height="30" fill="#3a2a2a"/><path d="M322 76l8-22h20l8 22z" fill="#ffc977"/></g>
<rect x="268" y="52" width="110" height="5" rx="2" fill="#4a3226"/>
<g><rect x="276" y="32" width="9" height="20" fill="#c25b5b"/><rect x="286" y="28" width="8" height="24" fill="#5b8cc2"/><rect x="295" y="35" width="10" height="17" fill="#e0b25a"/><rect x="306" y="30" width="7" height="22" fill="#6fae8a"/></g>
<g><path d="M350 52c-5-12-3-20 0-24 3 4 5 12 0 24zM350 52c-12-6-16-12-15-18 7 2 13 8 15 18zM350 52c12-6 16-12 15-18-7 2-13 8-15 18z" fill="#4f9a6a"/><rect x="343" y="46" width="14" height="6" rx="2" fill="#a8603f"/></g>
<ellipse cx="205" cy="196" rx="120" ry="16" fill="#8e4b5a" opacity=".85"/><ellipse cx="205" cy="196" rx="96" ry="11" fill="none" stroke="#e8c27a" stroke-width="1.5" opacity=".6"/>
`);

const night = drawn(`
<defs>
 <linearGradient id="s" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#0d1330"/><stop offset=".7" stop-color="#26356b"/><stop offset="1" stop-color="#46508a"/></linearGradient>
 <radialGradient id="m" cx=".5" cy=".5" r=".5"><stop offset="0" stop-color="#f6efd2" stop-opacity=".5"/><stop offset="1" stop-color="#f6efd2" stop-opacity="0"/></radialGradient>
</defs>
<rect width="400" height="220" fill="url(#s)"/>
<circle cx="322" cy="52" r="50" fill="url(#m)"/><circle cx="322" cy="52" r="20" fill="#f6efd2"/><circle cx="330" cy="46" r="18" fill="#26356b" opacity=".18"/>
<g fill="#fff"><circle cx="30" cy="30" r="1.4"/><circle cx="76" cy="60" r="1"/><circle cx="120" cy="22" r="1.6"/><circle cx="170" cy="50" r="1"/><circle cx="214" cy="26" r="1.3"/><circle cx="262" cy="70" r="1"/><circle cx="372" cy="100" r="1.2"/><circle cx="52" cy="104" r="1"/><circle cx="150" cy="90" r=".9"/></g>
<path d="M0 180V150h26v-20h22v24h18v-34h26v40h24v-18h30v28h22v-36h24v30h26v-22h28v32h20v-26h26v36h24v-30h28V220H0z" fill="#12183a"/>
<g fill="#ffd27a" opacity=".85"><rect x="32" y="138" width="4" height="5"/><rect x="74" y="128" width="4" height="5"/><rect x="104" y="150" width="4" height="5"/><rect x="196" y="140" width="4" height="5"/><rect x="262" y="152" width="4" height="5"/><rect x="330" y="146" width="4" height="5"/></g>
<rect y="196" width="400" height="24" fill="#0b0f26"/>
<rect x="0" y="0" width="400" height="220" fill="none" stroke="#2a1d29" stroke-width="0"/>
<path d="M0 0h18v220H0zM382 0h18v220h-18zM0 0h400v14H0z" fill="#1c1426" opacity=".9"/>
`);

const sunset = drawn(`
<defs>
 <linearGradient id="a" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#2d1b4e"/><stop offset=".55" stop-color="#b8456b"/><stop offset="1" stop-color="#f4a261"/></linearGradient>
 <radialGradient id="g" cx=".5" cy=".5" r=".5"><stop offset="0" stop-color="#ffe3a8" stop-opacity=".9"/><stop offset="1" stop-color="#ffe3a8" stop-opacity="0"/></radialGradient>
</defs>
<rect width="400" height="220" fill="url(#a)"/>
<circle cx="300" cy="140" r="70" fill="url(#g)"/><circle cx="300" cy="140" r="26" fill="#ffe3a8"/>
<g fill="#fff" opacity=".35"><ellipse cx="70" cy="50" rx="46" ry="6"/><ellipse cx="110" cy="62" rx="36" ry="5"/><ellipse cx="250" cy="38" rx="40" ry="5"/></g>
<path d="M0 170c50-22 100-26 150-8s100 10 150-6 70-8 100 4V220H0z" fill="#7a3358"/>
<path d="M0 190c60-16 120-18 180-4s140 8 220-6V220H0z" fill="#4a2146"/>
<path d="M0 206c80-10 160-6 240 0s110 2 160-4V220H0z" fill="#2d1b4e"/>
`);

const studio = drawn(`
<defs>
 <radialGradient id="b" cx=".5" cy=".35" r=".7"><stop offset="0" stop-color="#454956"/><stop offset="1" stop-color="#14151a"/></radialGradient>
 <radialGradient id="p" cx=".5" cy=".5" r=".5"><stop offset="0" stop-color="#fff" stop-opacity=".22"/><stop offset="1" stop-color="#fff" stop-opacity="0"/></radialGradient>
</defs>
<rect width="400" height="220" fill="url(#b)"/>
<ellipse cx="200" cy="170" rx="170" ry="40" fill="url(#p)"/>
<path d="M0 150Q200 128 400 150V220H0z" fill="#1d1e25"/>
<path d="M0 150Q200 128 400 150" fill="none" stroke="#5a5e6b" stroke-width="1.5" opacity=".7"/>
<g fill="#2a2c35"><rect x="24" y="12" width="46" height="9" rx="3"/><rect x="330" y="12" width="46" height="9" rx="3"/></g>
<path d="M30 21L8 130h92L70 21zM370 21L392 130H300l30-109z" fill="#fff" opacity=".05"/>
`);

const mint = drawn(`
<defs><linearGradient id="a" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#e4f7ee"/><stop offset="1" stop-color="#a6d8c4"/></linearGradient></defs>
<rect width="400" height="220" fill="url(#a)"/>
<circle cx="70" cy="46" r="26" fill="#fff" opacity=".55"/>
<g fill="#fff" opacity=".5"><ellipse cx="300" cy="40" rx="44" ry="7"/><ellipse cx="334" cy="52" rx="30" ry="6"/></g>
<path d="M0 160c60-30 130-34 200-14s130 6 200-18V220H0z" fill="#8cc9b0"/>
<path d="M0 186c70-18 140-20 210-6s130 2 190-10V220H0z" fill="#6fb59b"/>
<g fill="#4f9a82"><path d="M40 190c-4-16 0-28 8-34 4 12 2 24-8 34zM356 192c4-18 0-30-8-36-4 12-2 26 8 36z"/></g>
`);

export const scenes = [
  { id: "", label: "Soft (default)" },
  { id: "clear", label: "Transparent (she lives in the chat)", css: "linear-gradient(transparent, transparent)" },
  { id: "room", label: "Cosy room", css: room },
  { id: "night", label: "Night window", css: night },
  { id: "sunset", label: "Sunset", css: sunset },
  { id: "studio", label: "Studio", css: studio },
  { id: "mint", label: "Mint", css: mint },
];

export const imageScene = { id: "image", label: "My picture" };

/** The CSS background for a scene, or "" for the default look. `imageUrl` is only used by the "image" scene. */
export function sceneCss(id, imageUrl = "") {
  if (id === "image") return imageUrl ? `center / cover no-repeat url("${imageUrl}")` : "";
  return scenes.find((scene) => scene.id === id)?.css || "";
}

export const DEFAULT_FRAME = Object.freeze({ zoom: 1, x: 0, y: 0 });

/** A frame kept inside what the server accepts; anything else becomes the default. */
export function clampFrame(frame) {
  const number = (value, low, high, fallback) => (Number.isFinite(Number(value)) ? Math.min(high, Math.max(low, Number(value))) : fallback);
  return { zoom: number(frame?.zoom, 0.3, 2.2, 1), x: number(frame?.x, -1, 1, 0), y: number(frame?.y, -1, 1, 0) };
}

/** Scale and place the model: `base` is the default fit, the frame zooms about the middle and nudges by up to half the frame. */
export function placeModel({ width, height, modelWidth, modelHeight, frame, corner = false }) {
  if (corner) {
    // Standing in the chat: sized as if she had a card of her own, and put in the bottom right corner of the whole area.
    const box = { width: Math.min(width, 340), height: Math.min(height * 0.6, 480) };
    const inner = placeModel({ width: box.width, height: box.height, modelWidth, modelHeight, frame });
    return { scale: inner.scale, x: inner.x + (width - box.width), y: inner.y + (height - box.height) };
  }
  const f = clampFrame(frame);
  const base = Math.max((width / modelWidth) * 1.45, height / (modelHeight * 0.55));
  const scale = base * f.zoom;
  return { scale, x: (width - modelWidth * scale) / 2 + f.x * width * 0.5, y: -modelHeight * scale * 0.02 + f.y * height * 0.5 };
}

/** Shrinks a picture to at most `side` pixels on its longest edge and returns it as a JPEG blob (a phone photo can be 12 MB). */
export async function shrinkPicture(file, side = 1600, quality = 0.85) {
  const bitmap = await createImageBitmap(file);
  const ratio = Math.min(1, side / Math.max(bitmap.width, bitmap.height));
  const canvas = document.createElement("canvas");
  canvas.width = Math.max(1, Math.round(bitmap.width * ratio));
  canvas.height = Math.max(1, Math.round(bitmap.height * ratio));
  canvas.getContext("2d").drawImage(bitmap, 0, 0, canvas.width, canvas.height);
  bitmap.close?.();
  return new Promise((resolve, reject) => canvas.toBlob((blob) => (blob ? resolve(blob) : reject(new Error("Could not read that picture"))), "image/jpeg", quality));
}

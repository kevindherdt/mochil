// The scenes behind the avatar. They are plain gradients, so there is nothing to download; "image" is the one picture
// the administrator uploads (Settings of the chat). The frame says how big the model sits and where.

export const scenes = [
  { id: "", label: "Soft (default)" },
  { id: "room", label: "Cosy room", css: "radial-gradient(45% 40% at 80% 28%, rgb(255 214 150 / .5), transparent 72%), linear-gradient(180deg, #4a3340 0 64%, #6b4a3a 64% 100%)" },
  { id: "night", label: "Night window", css: "radial-gradient(1.6px 1.6px at 18% 22%, #fff, transparent), radial-gradient(1.2px 1.2px at 62% 14%, #fff, transparent), radial-gradient(1.4px 1.4px at 82% 34%, #fff, transparent), radial-gradient(1px 1px at 34% 46%, #fff, transparent), radial-gradient(1.2px 1.2px at 8% 58%, #fff, transparent), linear-gradient(180deg, #0b1030, #1d2a5c 68%, #2b3f7a)" },
  { id: "sunset", label: "Sunset", css: "linear-gradient(180deg, #2d1b4e 0%, #b8456b 55%, #f4a261 100%)" },
  { id: "studio", label: "Studio", css: "radial-gradient(80% 70% at 50% 35%, #3a3d46, #17181d)" },
  { id: "mint", label: "Mint", css: "linear-gradient(180deg, #d9f2e6, #a6d8c4)" },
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
  return { zoom: number(frame?.zoom, 0.6, 2.2, 1), x: number(frame?.x, -1, 1, 0), y: number(frame?.y, -1, 1, 0) };
}

/** Scale and place the model: `base` is the default fit, the frame zooms about the middle and nudges by up to half the frame. */
export function placeModel({ width, height, modelWidth, modelHeight, frame }) {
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

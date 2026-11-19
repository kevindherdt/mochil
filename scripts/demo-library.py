#!/usr/bin/env python3
"""Build a library of public-domain EPUBs with typographic covers, for documentation screenshots.

Every title here is public domain and every cover is generated from type and colour, so nothing in a
screenshot is someone else's artwork. Run it, point a server at the output folder, and shoot.
"""
import pathlib
import subprocess
import zipfile
from xml.sax.saxutils import escape

FFMPEG = "/root/.hermes/tools/ffmpeg-9.0.1-linux-x64/bin/ffmpeg"
OUT = pathlib.Path("/tmp/demo-library")
COVERS = OUT / "_covers"
BOOKS = OUT / "books"
FONT_BOLD = "/usr/share/fonts/truetype/dejavu/DejaVuSerif-Bold.ttf"
FONT_ITALIC = "/usr/share/fonts/truetype/dejavu/DejaVuSerifCondensed-Italic.ttf"

TITLES = [
    ("Pride and Prejudice", "Jane Austen", "0x2f4858", "0xf2e8d5"),
    ("Moby-Dick", "Herman Melville", "0x1d3557", "0xece2cf"),
    ("Frankenstein", "Mary Shelley", "0x2b3a2f", "0xe9dfd0"),
    ("Dracula", "Bram Stoker", "0x3d1f1f", "0xf0e6d2"),
    ("The Time Machine", "H. G. Wells", "0x30343f", "0xefe7d8"),
    ("The War of the Worlds", "H. G. Wells", "0x3a2c1f", "0xf3ead9"),
    ("Treasure Island", "Robert Louis Stevenson", "0x1f3a3d", "0xeee4d1"),
    ("Alice's Adventures in Wonderland", "Lewis Carroll", "0x43264a", "0xf4ecdd"),
    ("The Picture of Dorian Gray", "Oscar Wilde", "0x2a2a33", "0xece3d3"),
    ("Meditations", "Marcus Aurelius", "0x35301f", "0xf1e9d7"),
    ("Walden", "Henry David Thoreau", "0x24352a", "0xeee5d2"),
    ("The Turn of the Screw", "Henry James", "0x2c2530", "0xefe6d6"),
]


def cover(title: str, author: str, bg: str, fg: str, path: pathlib.Path) -> None:
    """A 600x900 cover: a rule, the title set in serif, the author beneath, nothing borrowed."""
    words = title.split()
    lines, current = [], ""
    for word in words:
        candidate = (current + " " + word).strip()
        if len(candidate) > 14 and current:
            lines.append(current)
            current = word
        else:
            current = candidate
    lines.append(current)
    lines = lines[:4]
    top = 210
    draw = []
    for i, line in enumerate(lines):
        draw.append(
            f"drawtext=fontfile={FONT_BOLD}:text='{line.replace(chr(39), chr(39) + chr(92) + chr(39) + chr(39))}':"
            f"fontcolor={fg}:fontsize=58:x=(w-text_w)/2:y={top + i * 76}"
        )
    draw.append(f"drawbox=x=70:y={top - 60}:w=iw-140:h=3:color={fg}@0.85:t=fill")
    draw.append(f"drawbox=x=70:y={top + len(lines) * 76 + 40}:w=iw-140:h=3:color={fg}@0.85:t=fill")
    draw.append(
        f"drawtext=fontfile={FONT_ITALIC}:text='{author}':fontcolor={fg}@0.92:fontsize=34:"
        f"x=(w-text_w)/2:y={top + len(lines) * 76 + 70}"
    )
    subprocess.run(
        [FFMPEG, "-y", "-hide_banner", "-loglevel", "error", "-f", "lavfi",
         "-i", f"color=c={bg}:s=600x900", "-vf", ",".join(draw), "-frames:v", "1", str(path)],
        check=True,
    )


def epub(title: str, author: str, cover_png: pathlib.Path, path: pathlib.Path) -> None:
    ident = "urn:uuid:" + str(abs(hash(title)))
    opf = f"""<?xml version="1.0" encoding="utf-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="bookid">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:title>{escape(title)}</dc:title>
    <dc:creator>{escape(author)}</dc:creator>
    <dc:language>en</dc:language>
    <dc:identifier id="bookid">{ident}</dc:identifier>
    <meta property="dcterms:modified">2026-01-01T00:00:00Z</meta>
  </metadata>
  <manifest>
    <item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>
    <item id="chapter" href="chapter.xhtml" media-type="application/xhtml+xml"/>
    <item id="cover-img" href="cover.png" media-type="image/png" properties="cover-image"/>
    <item id="cover" href="cover.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine>
    <itemref idref="cover"/>
    <itemref idref="chapter"/>
  </spine>
</package>
"""
    chapter_text = " ".join(["This is a demonstration library used to take screenshots of Mochil."] * 60)
    chapter = f"""<?xml version="1.0" encoding="utf-8"?>
<html xmlns="http://www.w3.org/1999/xhtml"><head><title>{escape(title)}</title></head>
<body>
<h1>{escape(title)}</h1>
<p>{escape(author)}</p>
<p>{chapter_text}</p>
<p>{chapter_text}</p>
</body></html>
"""
    cover_page = """<?xml version="1.0" encoding="utf-8"?>
<html xmlns="http://www.w3.org/1999/xhtml"><head><title>Cover</title>
<style>html,body{margin:0;padding:0}img{width:100%;height:auto}</style></head>
<body><img src="cover.png" alt="Cover"/></body></html>
"""
    nav = f"""<?xml version="1.0" encoding="utf-8"?>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops"><head><title>Contents</title></head>
<body><nav epub:type="toc"><ol><li><a href="chapter.xhtml">{escape(title)}</a></li></ol></nav></body></html>
"""
    container = """<?xml version="1.0" encoding="utf-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>
"""
    with zipfile.ZipFile(path, "w") as z:
        z.writestr(zipfile.ZipInfo("mimetype"), "application/epub+zip", compress_type=zipfile.ZIP_STORED)
        z.writestr("META-INF/container.xml", container, compress_type=zipfile.ZIP_DEFLATED)
        z.writestr("OEBPS/content.opf", opf, compress_type=zipfile.ZIP_DEFLATED)
        z.writestr("OEBPS/chapter.xhtml", chapter, compress_type=zipfile.ZIP_DEFLATED)
        z.writestr("OEBPS/cover.xhtml", cover_page, compress_type=zipfile.ZIP_DEFLATED)
        z.writestr("OEBPS/nav.xhtml", nav, compress_type=zipfile.ZIP_DEFLATED)
        z.write(cover_png, "OEBPS/cover.png", compress_type=zipfile.ZIP_STORED)


def main() -> None:
    COVERS.mkdir(parents=True, exist_ok=True)
    BOOKS.mkdir(parents=True, exist_ok=True)
    for title, author, bg, fg in TITLES:
        slug = "".join(c if c.isalnum() else "-" for c in title.lower()).strip("-")
        cover_path = COVERS / f"{slug}.png"
        if not cover_path.exists():
            cover(title, author, bg, fg, cover_path)
        epub(title, author, cover_path, BOOKS / f"{slug}.epub")
    print(f"{len(TITLES)} books in {BOOKS}")


if __name__ == "__main__":
    main()

"""Makes main/font.h: two sizes of a 1-bit font for the status screen.
   python3 tools/mkfont.py /usr/share/fonts/truetype/dejavu"""
import sys
from PIL import Image, ImageDraw, ImageFont
d = sys.argv[1] if len(sys.argv) > 1 else "/usr/share/fonts/truetype/dejavu"
out = ["// Made by tools/mkfont.py from the DejaVu fonts (free license: see DejaVu's LICENSE). Do not edit.", "#pragma once", "#include <stdint.h>",
       "typedef struct { uint8_t w, adv; uint16_t at; } glyph_t;", "typedef struct { uint8_t h, base; const glyph_t *g; const uint8_t *bits; } font_t;"]
for name, file, size in (("font_small", "DejaVuSans.ttf", 17), ("font_big", "DejaVuSans-Bold.ttf", 22)):
    f = ImageFont.truetype(f"{d}/{file}", size); asc, desc = f.getmetrics(); h = asc + desc
    glyphs, bits = [], []
    for c in range(32, 127):
        ch = chr(c); adv = round(f.getlength(ch)); w = max(1, adv)
        im = Image.new("1", (w, h), 0); ImageDraw.Draw(im).text((0, 0), ch, font=f, fill=1)
        at = len(bits)
        for y in range(h):  # each row packed into bytes, high bit first
            row = 0; n = 0
            for x in range(w):
                row = row << 1 | (1 if im.getpixel((x, y)) else 0); n += 1
                if n == 8: bits.append(row); row = n = 0
            if n: bits.append(row << (8 - n))
        glyphs.append(f"{{{w},{adv},{at}}}")
    out.append(f"static const uint8_t {name}_bits[] = {{{','.join(str(b) for b in bits)}}};")
    out.append(f"static const glyph_t {name}_g[] = {{{','.join(glyphs)}}};")
    out.append(f"static const font_t {name} = {{{h}, {asc}, {name}_g, {name}_bits}};")
open("main/font.h", "w").write("\n".join(out) + "\n")

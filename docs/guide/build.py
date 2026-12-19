"""Builds docs/DipDesk-User-Guide.pdf from guide.html. Needs Python with playwright, a Chrome browser and pdftotext.
Usage: python3 build.py [path to Chrome]"""
import os, re, subprocess, sys
from playwright.sync_api import sync_playwright
here = os.path.dirname(os.path.abspath(__file__)); root = os.path.join(here, "..", "..")
read = lambda *p: open(os.path.join(*p), encoding="utf-8").read()
out = os.path.join(here, "..", "DipDesk-User-Guide.pdf"); tmp = os.path.join(here, "_guide.html")
W, H = 1340, 790  # size of the screenshots, in the app's own pixels
marks = lambda l: "".join(f'<span class="n" style="left:{x/W*100:.2f}%;top:{y/H*100:.2f}%">{i}</span>' for i, (x, y) in enumerate(l, 1))
server = read(root, "server.go"); version = re.search(r'appVersion = "([^"]+)"', server)[1]
coax = re.findall(r'\{"([^"]+)", (\.\d+)\}', server[server.index("var coaxTable"):server.index("type lossBand")])
groups = {}
for vf in sorted({v for _, v in coax}): groups[vf] = ", ".join(n for n, v in coax if v == vf)
rows = re.findall(r'\{\d+, "([^"]+)", (\d), (\d+), (\d+)\}', read(root, "bands_table.go").split("modeHz")[0])
mhz = lambda v: f"{int(v)/1e6:.4f}".rstrip("0").rstrip(".")
def bands():
    cell = lambda g: "".join(f"<tr><td>{n}</td><td>{mhz(a)} to {mhz(b)}</td></tr>" for n, q, a, b in rows if int(q) in g)
    t = lambda g, name: f'<table style="flex:1"><thead><tr><th>{name}</th><th>MHz</th></tr></thead>{cell(g)}</table>'
    return f'<div style="display:flex;gap:.25in;align-items:flex-start">{t([0], "HF")}<div style="flex:1">{t([1], "VHF / UHF")}{t([2], "LoRa / ISM")}</div>{t([3], "Other")}</div>'
src = read(here, "guide.html")
toc = re.findall(r'id="(\w+)" data-toc="([^"]+)" data-sub="([^"]+)"', src)
def page(nums):
    t = "".join(f'<li><a href="#{i}"><span>{a}<em>{b}</em></span><span>{nums.get(i, "")}</span></a></li>' for i, a, b in toc)
    v = {"css": read(here, "guide.css").replace("FONT", FONT), "version": version, "toc": t, "bands": bands(),
         "win": marks([(222, 250), (440, 21), (1154, 57), (1234, 57), (222, 690), (668, 762)]),
         "chk": marks([(440, 104), (365, 247), (405, 288), (365, 330), (365, 371), (365, 412), (440, 494), (440, 590)]),
         "coax": "".join(f"<tr><td>{n}</td><td>{float(k):.2f}</td></tr>" for k, n in groups.items())}
    return re.sub(r"\{\{(\w+)\}\}", lambda m: v[m[1]], src)
FONT = "../../ui/fonts/" + next(f for f in sorted(os.listdir(os.path.join(root, "ui", "fonts"))) if f.endswith(".woff2"))
with sync_playwright() as p:
    b = p.chromium.launch(executable_path=sys.argv[1] if len(sys.argv) > 1 else None, args=["--no-sandbox"]); g = b.new_page(); nums = {}
    for _ in range(2):  # the second pass fills in the page numbers
        open(tmp, "w", encoding="utf-8").write(page(nums)); g.goto("file://" + tmp); g.evaluate("document.fonts.ready")
        g.pdf(path=out, prefer_css_page_size=True, print_background=True, tagged=True, outline=True)
        text = subprocess.run(["pdftotext", "-layout", out, "-"], capture_output=True, text=True).stdout.split("\f")
        nums = {i: next(n for n, t in enumerate(text, 1) if n > 2 and re.search(r"^\s*" + re.escape(a) + r"\s*$", t, re.M)) for i, a, _ in toc}
    b.close()
os.remove(tmp); print(len(text) - 1, "pages", nums)

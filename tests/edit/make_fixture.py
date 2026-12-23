
"""Make the public fixture of edit_image: a synthetic scanned spread.
Every text and every box comes from this file, so the fixture is its own source.
usage: make_fixture.py <out.jpg> <out.json> --bold <ttf> --regular <ttf> [--set <region id>=<text>] [--regions <out.json>]

The committed fixture used Noto Serif Bold and Noto Serif Regular.
--set replaces the text of one keep region: a control with one known change."""
import json, sys
from PIL import Image, ImageDraw, ImageFont, ImageFilter

W, H = 3872, 1760
SERIF_B = sys.argv[sys.argv.index('--bold') + 1]
SERIF_R = sys.argv[sys.argv.index('--regular') + 1]

# keep: text that the edit must keep. remove: text that the edit must remove.
KEEP = [
    # id, text, x, y, size, bold
    ("paper-title", "TIN CẢNG", 2560, 250, 120, True),
    ("paper-issue", "Số 27", 2560, 400, 54, False),
    ("paper-date", "Ngày 5 tháng 9 năm 1902", 2800, 400, 54, False),
    ("paper-head-1", "TÀU LẠ ĐẾN BẾN LÚC RẠNG ĐÔNG", 2560, 500, 56, True),
    ("paper-head-2", "AI ĐÃ THẤY NGỌN ĐÈN XANH?", 2560, 600, 56, True),
    ("paper-body-1", "Người gác đèn chưa từng gặp chuyện gì như vậy!", 2560, 710, 44, False),
    ("paper-body-2", "Thuyền trưởng nói: đừng sợ, hãy chờ đến sáng.", 2560, 780, 44, False),
    ("sign", "QUÁN NHỎ", 560, 1010, 60, True),
]
REMOVE = [
    ("story-left", ["Sáng hôm ấy, cả bến cảng thức dậy", "trong tiếng còi tàu và mùi cá nướng.", "Không ai biết con tàu lạ từ đâu tới."], 300, 180, 58),
    ("story-right", ["Lũ trẻ chạy dọc cầu tàu,", "tay cầm những tờ báo còn thơm mùi mực."], 2300, 1380, 58),
]

def build():
    im = Image.new("RGB", (W, H), (176, 214, 232))
    d = ImageDraw.Draw(im)
    d.rectangle([0, 1150, W, H], fill=(64, 128, 168))                 # sea
    d.ellipse([1500, 120, 1800, 420], fill=(250, 214, 96))            # sun
    for x, c in [(200, (214, 120, 96)), (760, (232, 190, 120)), (1250, (150, 170, 110))]:   # houses, left page
        d.rectangle([x, 760, x + 420, 1150], fill=c)
        d.polygon([(x - 30, 760), (x + 210, 560), (x + 450, 760)], fill=(120, 70, 60))
        d.rectangle([x + 150, 960, x + 270, 1150], fill=(90, 60, 50))
    for x in (1700, 2500, 3200):                                       # boats
        d.polygon([(x, 1250), (x + 420, 1250), (x + 340, 1380), (x + 80, 1380)], fill=(150, 80, 50))
        d.rectangle([x + 200, 960, x + 214, 1250], fill=(70, 50, 40))
        d.polygon([(x + 214, 970), (x + 400, 1220), (x + 214, 1220)], fill=(245, 240, 225))
    d.rectangle([2500, 200, 3660, 880], fill=(238, 228, 200), outline=(90, 80, 60), width=6)   # the newspaper
    d.rectangle([520, 980, 960, 1110], fill=(245, 236, 210), outline=(90, 60, 50), width=6)    # the sign
    regions = []
    def put(rid, kind, lines, x, y, size, bold):
        f = ImageFont.truetype(SERIF_B if bold else SERIF_R, size)
        x0, y0, x1, y1 = W, H, 0, 0
        for i, line in enumerate(lines):
            yy = y + i * int(size * 1.35)
            d.text((x, yy), line, font=f, fill=(24, 22, 20))
            b = d.textbbox((x, yy), line, font=f)
            x0, y0, x1, y1 = min(x0, b[0]), min(y0, b[1]), max(x1, b[2]), max(y1, b[3])
        pad = max(12, size // 4)
        regions.append({"id": rid, "kind": kind, "text": " ".join(lines),
                        "box": [max(0, x0 - pad), max(0, y0 - pad), min(W, x1 + pad), min(H, y1 + pad)]})
    for rid, text, x, y, size, bold in KEEP:
        put(rid, "keep", [text], x, y, size, bold)
    for rid, lines, x, y, size in REMOVE:
        put(rid, "remove", lines, x, y, size, False)
    # the scan: the fold, the strips of other pages, the glare, a little blur
    fold = Image.new("L", (W, H), 0)
    fd = ImageDraw.Draw(fold)
    for i in range(70):
        fd.rectangle([W // 2 - 70 + i, 0, W // 2 + 70 - i, H], fill=int(150 * i / 70))
    im = Image.composite(Image.new("RGB", (W, H), (40, 34, 30)), im, fold)
    d = ImageDraw.Draw(im)
    d.rectangle([0, 0, 44, H], fill=(210, 200, 180)); d.rectangle([W - 44, 0, W, H], fill=(96, 110, 90))
    glare = Image.new("L", (W, H), 0)
    ImageDraw.Draw(glare).ellipse([900, 300, 1500, 620], fill=120)
    im = Image.composite(Image.new("RGB", (W, H), (255, 255, 255)), im, glare.filter(ImageFilter.GaussianBlur(90)))
    im = im.filter(ImageFilter.GaussianBlur(1.2))
    regions.append({"id": "fold", "kind": "fold", "box": [W // 2 - 70, 0, W // 2 + 70, H]})
    regions.append({"id": "edge-left", "kind": "edge", "box": [0, 0, 44, H]})
    regions.append({"id": "edge-right", "kind": "edge", "box": [W - 44, 0, W, H]})
    return im, regions

# --set id=text replaces the text of one keep region (a control with one known change)
for i, a in enumerate(sys.argv):
    if a == '--set':
        rid, text = sys.argv[i + 1].split('=', 1)
        KEEP = [(k[0], text if k[0] == rid else k[1]) + k[2:] for k in KEEP]
im, regions = build()
im.save(sys.argv[1], quality=90)
json.dump({"width": W, "height": H, "regions": regions}, open(sys.argv[2], "w"), ensure_ascii=False, indent=1)
# --regions <file> writes the argument regions of edit_image for the kept texts: the box and the text of each one.
if "--regions" in sys.argv:
    keep = [{"box": r["box"], "text": r["text"], "description": "printed black text"} for r in regions if r["kind"] == "keep"]
    json.dump(keep, open(sys.argv[sys.argv.index("--regions") + 1], "w"), ensure_ascii=False, indent=1)
print(W, H, len(regions))

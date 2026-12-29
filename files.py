import csv, io, math, zipfile, re
from pathlib import Path
from statistics import mean
from docx import Document
from openpyxl import load_workbook
from pptx import Presentation
from pptx.util import Inches, Pt
from pptx.chart.data import CategoryChartData
from pptx.enum.chart import XL_CHART_TYPE
from pptx.dml.color import RGBColor
from pypdf import PdfReader


def parse(path):
    ext = path.suffix.lower()
    if ext in (".xlsx", ".docx", ".pptx"):
        with zipfile.ZipFile(path) as z:
            if sum(i.file_size for i in z.infolist()) > 40000000:
                raise ValueError("文档解压后过大")
    if ext == ".pdf":
        return "\n".join(p.extract_text() or "" for p in PdfReader(path).pages[:60]), []
    if ext == ".docx":
        return "\n".join(p.text for p in Document(path).paragraphs), []
    if ext == ".pptx":
        return "\n".join(
            s.text
            for slide in Presentation(path).slides
            for s in slide.shapes
            if s.has_text_frame
        ), []
    if ext == ".xlsx":
        wb = load_workbook(path, read_only=True, data_only=True, keep_links=False)
        sheet = wb.active
        rows = list(
            sheet.iter_rows(
                max_row=min(2001, sheet.max_row or 2001),
                max_col=min(50, sheet.max_column or 50),
                values_only=True,
            )
        )
        wb.close()
    else:
        try:
            text = path.read_text("utf-8-sig")
        except UnicodeError:
            text = path.read_text("gb18030")
        if ext != ".csv":
            return text, []
        import itertools

        rows = list(itertools.islice(csv.reader(io.StringIO(text)), 2001))
    rows = [
        [str(x if x != None else "")[:300] for x in r[:50]]
        for r in rows
        if any(x != None and str(x).strip() for x in r)
    ]
    return "\n".join(" | ".join(r) for r in rows), rows


def analyze(rows):
    if not rows:
        return "", None
    out = [f"共读取 {len(rows) - 1} 行数据，{len(rows[0])} 列。"]
    chart = None
    for j, h in enumerate(rows[0]):
        pairs = []
        for row in rows[1:]:
            try:
                v = float(row[j].replace(",", ""))
            except (ValueError, IndexError):
                continue
            if math.isfinite(v) and abs(v) < 1e100:
                pairs.append((row[0][:40], v))
        if not pairs:
            continue
        a = [v for _, v in pairs]
        out.append(
            f"{h} · 有效 {len(a)} 项，合计 {sum(a):,.2f}，均值 {mean(a):,.2f}，范围 {min(a):,.2f} 至 {max(a):,.2f}"
        )
        if chart is None or chart[0] == rows[0][0]:
            chart = (h, pairs[:24])
    return "\n\n".join(out), chart


def export(path, title, body, chart):
    lines = [
        re.sub(r"[*#`]+", "", s).strip()[:135] for s in body.splitlines() if s.strip()
    ][:40]
    if path.suffix == ".docx":
        d = Document()
        d.add_heading(title[:50], 0)
        for line in body.splitlines():
            d.add_paragraph(line)
        d.save(path)
        return
    p = Presentation()

    def page(heading, items):
        slide = p.slides.add_slide(p.slide_layouts[6])
        for i, t in enumerate([heading] + items):
            box = slide.shapes.add_textbox(
                Inches(0.6), Inches(0.5 + i * 1.28), Inches(8.8), Inches(1.26)
            )
            box.text_frame.word_wrap = True
            para = box.text_frame.paragraphs[0]
            para.text = t
            para.font.size = Pt(25 if not i else 14)
            para.font.bold = not i
            para.font.color.rgb = RGBColor.from_string("00796E" if not i else "243641")
        return slide

    page("opscopilot  /  工作简报", [title[:100]])
    for n in range(0, len(lines), 4):
        page(f"要点  /  {n // 4 + 1:02}", lines[n : n + 4])
    if chart:
        key, pairs = chart
        data = CategoryChartData()
        data.categories = [x for x, y in pairs]
        data.add_series(key, [y for x, y in pairs])
        page(key[:30], []).shapes.add_chart(
            XL_CHART_TYPE.COLUMN_CLUSTERED,
            Inches(0.6),
            Inches(1.6),
            Inches(8.8),
            Inches(5),
            data,
        )
    p.save(path)

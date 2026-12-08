"""Build the explanatory PDF from editable Markdown; requires PyMuPDF/matplotlib.

This utility does not build or run the Go application.
"""
from pathlib import Path
import json
import re
import fitz
import matplotlib

matplotlib.use('Agg')
from matplotlib import pyplot as plt
from matplotlib import patches, font_manager

ROOT = Path(__file__).resolve().parent.parent
OUT = ROOT / 'docs'
TEMP = ROOT / '.cache/report'
TEMP.mkdir(parents=True, exist_ok=True)
FONT_DIR = Path('C:/Windows/Fonts')
REGULAR = FONT_DIR / 'times.ttf'
BOLD = FONT_DIR / 'timesbd.ttf'
if not REGULAR.exists():
    raise SystemExit('Set FONT_DIR to a Times New Roman installation')
font_manager.fontManager.addfont(str(REGULAR))
plt.rcParams.update({'font.family': 'Times New Roman', 'font.size': 12})


def figures():
    figure, axis = plt.subplots(figsize=(8, 4.5))
    axis.set(xlim=(0, 9.6), ylim=(0, 5.5))
    axis.axis('off')
    nodes = {
        'car_models': (.2, 4.35, 'id PK\nнорматив расхода'),
        'tariff_categories': (3.3, 4.35, 'id PK\nназвание, доступность'),
        'tariff_prices': (6.4, 4.35, 'id PK, category_id FK\nставка, период'),
        'cars': (.2, 2.55, 'vin PK, model_id FK\ncategory_id FK, топливо'),
        'bookings': (3.3, 2.55, 'id PK, user_id FK\ncar_vin FK, состояние'),
        'users': (6.4, 2.55, 'id PK\nemail UK, роль'),
        'finish_zones': (.2, .75, 'id PK\nцентр, радиус'),
        'trips': (3.3, .75, 'id PK, booking_id UK FK\nprice_id FK, итог'),
        'payments': (6.4, .75, 'id PK, trip_id UK FK\nсумма, момент'),
    }
    for title, (x, y, detail) in nodes.items():
        axis.add_patch(patches.Rectangle((x, y), 2.5, .9, linewidth=.8, edgecolor='black', facecolor='white'))
        axis.plot([x, x+2.5], [y+.6, y+.6], color='black', linewidth=.6)
        axis.text(x+1.25, y+.75, title, ha='center', va='center', fontsize=12)
        axis.text(x+1.25, y+.29, detail, ha='center', va='center', fontsize=10)
    def arrow(points, label=None, label_position=None):
        for first, last in zip(points, points[1:-1]):
            axis.plot([first[0], last[0]], [first[1], last[1]], color='black', linewidth=.8)
        axis.annotate('', xy=points[-1], xytext=points[-2], arrowprops={'arrowstyle': '->', 'lw': .8, 'color': 'black'})
        if label:
            axis.text(*label_position, label, fontsize=9, ha='center', va='center', bbox={'facecolor': 'white', 'edgecolor': 'none', 'pad': 1})
    arrow([(1.45, 4.35), (1.45, 3.45)], '1:N', (1.7, 3.9))
    arrow([(3.6, 4.35), (2.5, 3.45)], '1:N', (3.15, 3.85))
    arrow([(5.8, 4.8), (6.4, 4.8)], '1:N', (6.1, 5.12))
    arrow([(2.7, 3), (3.3, 3)], '1:N', (3, 3.28))
    arrow([(6.4, 3), (5.8, 3)], '1:N', (6.1, 3.28))
    arrow([(4.55, 2.55), (4.55, 1.65)], '1:0..1', (4.97, 2.2))
    arrow([(2.7, 1.2), (3.3, 1.2)], None)
    arrow([(5.8, 1.2), (6.4, 1.2)], '1:0..1', (6.1, .5))
    arrow([(8.9, 4.8), (9.3, 4.8), (9.3, 2.03), (5.55, 2.03), (5.55, 1.65)])
    figure.tight_layout(pad=.3)
    figure.savefig(OUT/'er.png', dpi=240, facecolor='white')
    figure.savefig(OUT/'er.svg', facecolor='white')
    plt.close(figure)

    results = json.loads((OUT/'performance/summary.json').read_text())[:3]
    figure, axis = plt.subplots(figsize=(7.2, 2.7))
    positions = list(range(3))
    axis.bar([x-.18 for x in positions], [r['before_ms'] for r in results], width=.35, color='#a8a8a8', label='До')
    axis.bar([x+.18 for x in positions], [r['after_ms'] for r in results], width=.35, color='#333333', label='После')
    axis.set_xticks(positions, ['Q04 Выручка', 'Q06 Конверсия', 'Q03 История'])
    axis.set_ylabel('Время, мс')
    axis.set_axisbelow(True)
    axis.grid(axis='y', alpha=.22)
    axis.spines[['top', 'right']].set_visible(False)
    axis.legend(frameon=False, ncol=2)
    figure.tight_layout(pad=.5)
    figure.savefig(OUT/'performance/comparison.png', dpi=240, facecolor='white')
    plt.close(figure)


REGULAR_FONT = fitz.Font(fontfile=str(REGULAR))
BOLD_FONT = fitz.Font(fontfile=str(BOLD))
WIDTH, HEIGHT = fitz.paper_size('a4')
LEFT, RIGHT, TOP, BOTTOM = 30/25.4*72, WIDTH-10/25.4*72, 20/25.4*72, HEIGHT-20/25.4*72


def wrap(text, width, size=14, bold=False):
    font = BOLD_FONT if bold else REGULAR_FONT
    lines, current = [], ''
    for word in text.split():
        candidate = (current+' '+word).strip()
        if font.text_length(candidate, fontsize=size) <= width:
            current = candidate
            continue
        if current:
            lines.append(current)
            current = ''
        while font.text_length(word, fontsize=size) > width:
            end = 1
            while end < len(word) and font.text_length(word[:end+1], fontsize=size) <= width:
                end += 1
            lines.append(word[:end])
            word = word[end:]
        current = word
    if current:
        lines.append(current)
    return lines


class Page:
    def __init__(self, document):
        self.page = document.new_page(width=WIDTH, height=HEIGHT)
        self.page.insert_font(fontname='TimesRegular', fontfile=str(REGULAR))
        self.page.insert_font(fontname='TimesBold', fontfile=str(BOLD))
        self.y = TOP+14

    def line(self, text, x=LEFT, size=14, bold=False):
        if self.y > BOTTOM:
            raise RuntimeError(f'Page overflow: {text[:60]}')
        self.page.insert_text((x, self.y), text, fontname='TimesBold' if bold else 'TimesRegular', fontsize=size)

    def paragraph(self, text, bold=False, center=False, indent=True, size=14):
        text = text.replace('`', '').replace('**', '')
        width = RIGHT-LEFT-(12.5/25.4*72 if indent and not center else 0)
        lines = wrap(text, width, size, bold)
        for index, line in enumerate(lines):
            x = LEFT+(12.5/25.4*72 if index == 0 and indent and not center else 0)
            if center:
                font = BOLD_FONT if bold else REGULAR_FONT
                x = (LEFT+RIGHT-font.text_length(line, fontsize=size))/2
            if not center and index < len(lines)-1 and len(line.split()) > 1:
                font = BOLD_FONT if bold else REGULAR_FONT
                words = line.split()
                spacing = (RIGHT-x-sum(font.text_length(word,fontsize=size) for word in words))/(len(words)-1)
                for word in words:
                    self.line(word,x,size,bold)
                    x += font.text_length(word,fontsize=size)+spacing
            else:
                self.line(line, x, size, bold)
            self.y += size*1.5
        self.y += 6

    def heading(self, text):
        self.paragraph(text, bold=True, indent=False)
        self.y += 14

    def table(self, rows):
        count = len(rows[0])
        weights = [0.33, .67] if count == 2 else [.39, .21, .21, .19] if count == 4 else [.28, .18, .18, .18, .18]
        widths = [(RIGHT-LEFT)*weight for weight in weights]
        for index, row in enumerate(rows):
            cells = [wrap(cell, width-12, size=12, bold=index == 0) for cell, width in zip(row, widths)]
            height = max(len(cell) for cell in cells)*16+12
            if self.y+height > BOTTOM:
                raise RuntimeError('Table overflow')
            x = LEFT
            for width, lines in zip(widths, cells):
                self.page.draw_rect(fitz.Rect(x, self.y-11, x+width, self.y+height-11), color=(0,0,0), fill=(.95,.95,.95) if index == 0 else None, width=.5)
                for line_index, text in enumerate(lines):
                    self.page.insert_text((x+6,self.y+4+line_index*16),text,fontname='TimesBold' if index == 0 else 'TimesRegular',fontsize=12)
                x += width
            self.y += height
        self.y += 13

    def figure(self, kind):
        filename = OUT/'er.png' if kind == 'er' else OUT/'performance/comparison.png'
        height = 255 if kind == 'er' else 155
        self.page.insert_image(fitz.Rect(LEFT,self.y-6,RIGHT,self.y+height-6),filename=str(filename),keep_proportion=True)
        self.y += height+8


def build():
    figures()
    sections = (OUT/'coursework_report.md').read_text(encoding='utf-8').split('<!-- page -->')
    titles = [next(line[2:] for line in section.strip().splitlines() if line.startswith('# ')) for section in sections]
    document = fitz.open()
    for index, section in enumerate(sections):
        page = Page(document)
        if index == 0:
            page.paragraph('Министерство науки и высшего образования Российской Федерации', center=True, indent=False)
            page.paragraph('Московский авиационный институт\n(национальный исследовательский университет)', center=True, bold=True, indent=False)
            page.paragraph('Институт № 8 «Компьютерные науки и прикладная математика»', center=True, indent=False)
            page.paragraph('Кафедра № 806 «Вычислительная математика и программирование»', center=True, indent=False)
            page.y += 45
            for text, bold in [('КУРСОВАЯ РАБОТА', True), ('по дисциплине «Базы данных»', False), ('Информационная система каршеринга «Рядом»', True), ('Пояснительная записка', False)]:
                page.paragraph(text, center=True, bold=bold, indent=False)
            page.y += 40
            for text in ['Выполнил: Мартыч Иван Владимирович','Группа: М8О-303БВ-24','Руководитель: Грубенко М. Д.']:
                page.paragraph(text, indent=False)
            page.y = BOTTOM-10
            page.paragraph('Москва — 2026', center=True, indent=False)
            continue
        page.heading(titles[index])
        if index == 2:
            for chapter, title in enumerate(titles[3:], 4):
                lines = wrap(title, RIGHT-LEFT-30)
                for line_index, line in enumerate(lines):
                    page.line(line)
                    if line_index == len(lines)-1:
                        page.line(str(chapter), RIGHT-18)
                    page.y += 21
                page.y += 8
        else:
            blocks = re.split(r'\n\s*\n', section.strip())
            for block in blocks[1:]:
                block = block.strip()
                if not block:
                    continue
                if block.startswith('<!-- figure:'):
                    page.figure('er' if ' er ' in block else 'performance')
                elif block.startswith('|'):
                    rows = [[cell.strip() for cell in line.strip().strip('|').split('|')] for line in block.splitlines()]
                    rows = [row for row in rows if not all(re.fullmatch(r':?-+:?', cell) for cell in row)]
                    page.table(rows)
                else:
                    centered = block.startswith('Рисунок ')
                    page.paragraph(' '.join(block.splitlines()), center=centered, indent=not centered and not block.startswith('Таблица '))
        footer = str(index+1)
        page.page.insert_text(((WIDTH-REGULAR_FONT.text_length(footer,fontsize=12))/2, HEIGHT-28),footer,fontname='TimesRegular',fontsize=12)
    document.set_metadata({'title':'Информационная система каршеринга «Рядом»','author':'Мартыч Иван Владимирович','subject':'Курсовая работа по базам данных','keywords':'Go, PostgreSQL, каршеринг'})
    document.set_toc([[1,title,index+1] for index,title in enumerate(titles) if index])
    document.subset_fonts()
    target=OUT/'coursework_report.pdf'
    document.save(target,garbage=4,deflate=True)
    document.close()
    result=fitz.open(target)
    assert len(result)==17
    for index,page in enumerate(result):
        text=page.get_text()
        assert '\ufffd' not in text
        page.get_pixmap(matrix=fitz.Matrix(1.15,1.15)).save(TEMP/f'page-{index+1:02d}.png')
    print(f'{target}: {len(result)} pages, rendered all pages')


if __name__ == '__main__':
    build()

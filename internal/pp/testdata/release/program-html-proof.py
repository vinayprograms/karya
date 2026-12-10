"""Offline CSS renderer proof. Render actual handler output, with no layout overrides."""
from pathlib import Path
import sys
import pymupdf

html, png = map(Path, sys.argv[1:])
story = pymupdf.Story(html=html.read_text())
page = pymupdf.Rect(0, 0, 1440, 2400)
doc = story.write_with_links(lambda index, filled: (page, page, None))
for p in doc:
    if 'Program schedule' in p.get_text():
        p.get_pixmap().save(png)
        break
else:
    raise RuntimeError('Schedule not found in rendered HTML')

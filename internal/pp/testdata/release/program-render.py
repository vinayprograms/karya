"""Render the emitted schedule geometry via librsvg (not a browser CSS screenshot)."""
import re
import subprocess
import sys
from pathlib import Path
from xml.etree import ElementTree as ET
from bs4 import BeautifulSoup

html, png = map(Path, sys.argv[1:])
doc = BeautifulSoup(html.read_text(), 'html.parser')
css = '\n'.join(s.get_text() for s in doc.select('style'))
days = [t['datetime'] for t in doc.select('.pg-axis time')]
assert len(days) == 28 and days[0] == '2026-06-01'
rows = doc.select('.pg-lane .pg-line')
assert len(rows) == 9 and len(doc.select('.pg-lane[open]')) == 3
assert len(doc.select('.pg-warning')) == 1 and '^design' in doc.select_one('.pg-warning').get_text()
backlog = doc.select_one('.pg-backlog')
assert 'Schedule retrospective' in backlog.get_text() and not backlog.select('.pg-bar')
expected = [[(1,10)],[(1,3)],[(4,7),(10,1)],[(8,12)],[(8,9)],[(12,4)],[(17,3),(19,1)],[(22,3)],[(22,3),(24,1)]]
unit, sheet, width = 31, 590, 1458
height = 135 + len(rows)*55 + 82
svg = ET.Element('svg', xmlns='http://www.w3.org/2000/svg', width=str(width), height=str(height))
def shape(tag, **attrs):
    return ET.SubElement(svg, tag, {k:str(v) for k,v in attrs.items()})
def rect(x,y,w,h,color): shape('rect',x=x,y=y,width=w,height=h,fill=color)
def text(x,y,label,size=14,color='#192e38'):
    shape('text', x=x,y=y,fill=color, **{'font-size':size,'font-family':'DejaVu Sans'}).text=label
rect(0,0,width,height,'white');rect(0,0,width,76,'#163a3c')
text(18,29,doc.h1.get_text(),21,'white');text(18,55,'Program schedule   /   offline geometry proof',15,'#ace2d3')
text(18,99,'Duration  ▬     Summary  ┏━┓     Deadline  ◆     Handoff  ↳')
rect(0,110,width,25,'#deeae5');text(18,128,'WBS      Work breakdown');text(480,128,'Status')
for i,day in enumerate(days): text(sheet+i*unit+4,128,day[-2:],12)
for i,row in enumerate(rows):
    y=135+i*55; summary=row.name=='summary'; rect(0,y,width,54,'#eff5f3' if summary else '#fcfdfb')
    for j in range(29): rect(sheet+j*unit,y,1,55,'#d7e1de')
    cells=row.select_one('.pg-sheet').find_all(recursive=False);text(14,y+22,cells[0].get_text(strip=True),13)
    label=cells[1].select_one('a') or cells[1];text(80,y+22,label.get_text(strip=True));text(480,y+22,cells[2].get_text(strip=True),12)
    for j,extra in enumerate(cells[1].select('small')):text(80,y+36+j*14,extra.get_text(strip=True),10,'#834614')
    coords=[]
    for mark in row.select('.pg-track > .pg-bar, .pg-track > .pg-bracket, .pg-track > .pg-diamond'):
        classes=' '.join(mark['class']);col=int(re.search(r'col-(\d+)',classes)[1]);s=re.search(r'span-(\d+)',classes);span=int(s[1]) if s else 1
        assert re.search(r'\.col-%d\s*\{\s*grid-column-start:\s*%d\b'%(col,col),css)
        if s: assert re.search(r'\.span-%d\s*\{\s*--span:\s*%d\b'%(span,span),css)
        coords.append((col,span)); x=sheet+(col-1)*unit; w=span*unit
        assert sheet <= x < x+w <= width
        if 'pg-bracket' in classes:
            rect(x+1,y+22,w-2,4,'#304f4e');rect(x+1,y+22,2,10,'#304f4e');rect(x+w-3,y+22,2,10,'#304f4e')
        elif 'pg-diamond' in classes:text(x+6,y+32,'◆',17,'#9a501b')
        else:rect(x+1,y+19,w-2,15,'#127566')
    assert coords==expected[i],(label.get_text(), coords,expected[i])
text(18,height-48,'Unscheduled backlog');text(18,height-23,backlog.select_one('div').get_text(' ',strip=True))
subprocess.run(['rsvg-convert','-o',str(png)],input=ET.tostring(svg),check=True)

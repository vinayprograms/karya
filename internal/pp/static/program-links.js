// Text handoffs in the sheet remain available without this decorative layer.
const svgNS = 'http://www.w3.org/2000/svg';
function enhance(canvas) {
  const svg = document.createElementNS(svgNS, 'svg');
  svg.classList.add('pg-cables');
  svg.setAttribute('aria-hidden', 'true');
  svg.setAttribute('focusable', 'false');
  canvas.append(svg);

  function draw() {
    const origin = canvas.getBoundingClientRect();
    const rows = canvas.querySelectorAll('.pg-line[data-source-id][data-predecessors]');
    const sources = new Map();
    const edges = [];
    for (const row of rows) {
      const id = row.dataset.sourceId;
      // Count duplicates even in closed lanes; never guess a source.
      const track = row.querySelector('.pg-track');
      const mark = track?.querySelector('.pg-bar') || track?.querySelector('.pg-diamond');
      const box = mark && !row.closest('details:not([open])') && mark.getBoundingClientRect();
      const point = box && box.width > 0 && box.height > 0 ? {
        start: box.left - origin.left, end: box.right - origin.left,
        y: box.top - origin.top + box.height / 2
      } : null;
      if (id) sources.set(id, sources.has(id) ? null : point);
      if (point) edges.push([point, row.dataset.predecessors]);
    }
    const paths = document.createDocumentFragment();
    for (const [to, predecessors] of edges) {
      for (const id of new Set(predecessors.split(/\s+/))) {
        const from = sources.get(id);
        if (!from || from === to) continue;
        const x = from.end, y = from.y, u = to.start, v = to.y;
        if (![x, y, u, v].every(Number.isFinite)) continue;
        const mid = (y + v) / 2;
        const path = document.createElementNS(svgNS, 'path');
        path.setAttribute('d', `M ${x} ${y} h 4 V ${mid} H ${u - 5} V ${v} H ${u} m -3 -3 l 3 3 -3 3`);
        paths.append(path);
      }
    }
    svg.replaceChildren(paths);
  }
  let frame = 0;
  function schedule() {
    if (!frame) frame = requestAnimationFrame(() => { frame = 0; draw(); });
  }
  canvas.addEventListener('toggle', schedule, true);
  window.addEventListener('resize', schedule);
  if ('ResizeObserver' in window) new ResizeObserver(schedule).observe(canvas);
  document.fonts?.ready.then(schedule);
  schedule();
}
for (const canvas of document.querySelectorAll('.pg-canvas[data-gantt-canvas]')) enhance(canvas);

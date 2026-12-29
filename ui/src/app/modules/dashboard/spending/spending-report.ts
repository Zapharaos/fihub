import {BarInput, buildBarChart, buildLineChart, ChartGeometry, ChartLabel, ChartTick, LineInput} from '@shared/utils/portfolio-charts';
import {axisLeftMargin} from '@shared/components/charts/chart-format';
import {DonutSlice} from '@modules/dashboard/pages/overview/chart-utils';

export interface ReportChart {
  title: string;
  /** Drawing made by barSvg, lineSvg or donutSvg. */
  svg: string;
  legend: {label: string; color: string}[];
}

export interface ReportTable {
  title: string;
  note?: string;
  columns: {label: string; num?: boolean}[];
  rows: string[][];
  /** The last row is a total. */
  total?: boolean;
}

export interface Report {
  lang: string;
  title: string;
  subtitle: string;
  tiles: {label: string; value: string; details: string[]}[];
  charts: ReportChart[];
  tables: ReportTable[];
}

const GEOMETRY: ChartGeometry = {width: 640, height: 240, left: 52, right: 12, top: 12, bottom: 26};
/** Half of the page: the texts keep their size. */
const HALF: ChartGeometry = {...GEOMETRY, width: 360, height: 220};

const STYLE = `
@page { margin: 14mm }
* { box-sizing: border-box; -webkit-print-color-adjust: exact; print-color-adjust: exact }
body { max-width: 60rem; margin: 0 auto; padding: 2rem 1rem; background: #fff; color: #18181b; font: 14px/1.45 system-ui, sans-serif }
h1 { margin: 0; font-size: 1.5rem } h1::first-letter, td:first-child::first-letter { text-transform: uppercase }
h2 { margin: 0 0 .75rem; font-size: 1rem; break-after: avoid }
p, small { color: #52525b; font-size: .8rem; margin: .25rem 0 0 }
section { margin-top: 2rem } section > p { margin: -.5rem 0 .5rem }
.tiles { display: grid; grid-template-columns: repeat(auto-fit, minmax(9rem, 1fr)); gap: .75rem }
.tiles div { border: 1px solid #e4e4e7; border-radius: .5rem; padding: .75rem; break-inside: avoid }
.tiles span, .tiles small { display: block } .tiles strong { font-size: 1.15rem }
.charts { display: flex; flex-wrap: wrap; gap: 2rem } .charts figure { flex: 1 1 18rem; margin: 0; break-inside: avoid }
svg { display: block; width: 100%; max-height: 20rem } svg text { font-size: 10px; fill: #52525b }
ul { display: flex; flex-wrap: wrap; gap: .25rem 1rem; margin: .5rem 0 0; padding: 0; list-style: none; font-size: .8rem }
li i { display: inline-block; width: .65rem; height: .65rem; margin-right: .35rem; border-radius: 2px }
table { width: 100%; border-collapse: collapse; font-size: .8rem } tr { break-inside: avoid }
th, td { padding: .35rem .5rem; border-bottom: 1px solid #e4e4e7; text-align: left; overflow-wrap: anywhere }
th { color: #52525b } .num { text-align: right; white-space: nowrap; font-variant-numeric: tabular-nums } .total td { font-weight: 600 }
@media print { body { padding: 0; max-width: none } }
`;

/** The names of the payments and the categories come from the banks and the user: nothing is written unescaped. */
const esc = (text: string) => text.replace(/[&<>"']/g, c => `&#${c.charCodeAt(0)};`);

/** A page of its own: no script, and nothing to load. */
export function reportHtml(r: Report): string {
  const cell = (tag: string, text: string, num?: boolean) => `<${tag}${num ? ' class="num"' : ''}>${esc(text)}</${tag}>`;
  const table = (t: ReportTable) => `<section><h2>${esc(t.title)}</h2>${t.note ? `<p>${esc(t.note)}</p>` : ''}<table><thead><tr>`
    + `${t.columns.map(c => cell('th', c.label, c.num)).join('')}</tr></thead><tbody>`
    + t.rows.map((row, i) => `<tr${t.total && i === t.rows.length - 1 ? ' class="total"' : ''}>${row.map((text, c) => cell('td', text, t.columns[c].num)).join('')}</tr>`).join('')
    + '</tbody></table></section>';
  const chart = (c: ReportChart) => `<figure><h2>${esc(c.title)}</h2>${c.svg}<ul>`
    + `${c.legend.map(l => `<li><i style="background:${esc(l.color)}"></i>${esc(l.label)}</li>`).join('')}</ul></figure>`;
  return `<!DOCTYPE html><html lang="${esc(r.lang)}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">`
    + `<title>${esc(r.title)}</title><style>${STYLE}</style></head><body><h1>${esc(r.title)}</h1><p>${esc(r.subtitle)}</p>`
    + `<section class="tiles">${r.tiles.map(t => `<div><span>${esc(t.label)}</span><strong>${esc(t.value)}</strong>${t.details.map(d => `<small>${esc(d)}</small>`).join('')}</div>`).join('')}</section>`
    + (r.charts.length ? `<section class="charts">${r.charts.map(chart).join('')}</section>` : '')
    + `${r.tables.map(table).join('')}</body></html>`;
}

/** Axes of a chart, around its drawing. */
function plot(g: ChartGeometry, ticks: ChartTick[], labels: ChartLabel[], format: (value: number) => string, label: (text: string) => string, drawing: string): string {
  return `<svg viewBox="0 0 ${g.width} ${g.height}">`
    + ticks.map(t => `<line x1="${g.left}" x2="${g.width - g.right}" y1="${t.y}" y2="${t.y}" stroke="#e4e4e7"/><text x="${g.left - 6}" y="${t.y + 3}" text-anchor="end">${esc(format(t.value))}</text>`).join('')
    + drawing + labels.map(l => `<text x="${l.x}" y="${g.height - 8}" text-anchor="middle">${esc(label(l.text))}</text>`).join('') + '</svg>';
}

const fitted = (g: ChartGeometry, ticks: ChartTick[], format: (value: number) => string): ChartGeometry => ({...g, left: axisLeftMargin(ticks.map(t => format(t.value)))});

export function barSvg(rows: BarInput[], colors: string[], format: (value: number) => string, label: (text: string) => string): string {
  const g = fitted(GEOMETRY, buildBarChart(rows, colors, GEOMETRY).ticks, format);
  const {bars, ticks, labels} = buildBarChart(rows, colors, g);
  return plot(g, ticks, labels, format, label, bars.flatMap(b => b.segments.map(s =>
    `<rect x="${b.x}" y="${s.y}" width="${b.width}" height="${s.height}" fill="${esc(s.color)}"/>`)).join(''));
}

export function lineSvg(dates: string[], lines: LineInput[], format: (value: number) => string): string {
  const g = fitted(HALF, buildLineChart(dates, lines, HALF, true).ticks, format);
  const chart = buildLineChart(dates, lines, g, true);
  return plot(g, chart.ticks, chart.labels, format, text => text, chart.lines.map(l =>
    `<path d="${l.path}" fill="none" stroke="${esc(l.color)}" stroke-width="2"${l.dashed ? ' stroke-dasharray="5 4"' : ''}/>`).join(''));
}

export function donutSvg(slices: DonutSlice[]): string {
  return `<svg viewBox="0 0 42 42" style="max-width:13rem;margin:auto">${slices.map(s =>
    `<circle cx="21" cy="21" r="15.9155" fill="none" stroke-width="4.5" stroke="${esc(s.color)}" stroke-dasharray="${s.dash}" stroke-dashoffset="${s.offset}"/>`).join('')}</svg>`;
}

/** Opens the print window of the browser, which saves as PDF. The page itself is not printed. */
export function printHtml(document: Document, html: string, filename: string): void {
  const frame = document.createElement('iframe');
  // display: none would print an empty page in some browsers
  frame.style.cssText = 'position:fixed;width:0;height:0;border:0;visibility:hidden';
  frame.setAttribute('aria-hidden', 'true');
  frame.srcdoc = html;
  frame.onload = () => {
    const view = frame.contentWindow!;
    // the browser names the file after one title or the other
    const title = document.title;
    document.title = view.document.title = filename;
    view.onafterprint = () => {
      document.title = title;
      setTimeout(() => frame.remove());
    };
    view.focus();
    view.print();
  };
  document.body.append(frame);
}

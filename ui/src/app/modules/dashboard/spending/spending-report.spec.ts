import {buildDonutSlices} from '@modules/dashboard/pages/overview/chart-utils';
import {barSvg, donutSvg, lineSvg, Report, reportHtml} from './spending-report';

describe('spending report', () => {
  const report: Report = {
    lang: 'en', title: 'Spending · 2026', subtitle: 'EUR', tiles: [{label: 'Income', value: '10', details: ['+5 % vs 2025']}],
    charts: [{title: 'By month', svg: barSvg([{label: '2026-01', parts: [3, 2]}], ['#f00', '#0f0'], String, () => 'Jan'), legend: [{label: 'Pets', color: '#f00'}]}],
    tables: [{title: 'Payments', total: true, columns: [{label: 'Name'}, {label: 'Amount', num: true}], rows: [['<img src=x onerror="alert(1)">', '3'], ['Total', '3']]}],
  };

  it('writes the names coming from the bank as text', () => {
    const page = new DOMParser().parseFromString(reportHtml(report), 'text/html');
    expect(page.querySelector('img, script')).toBeNull();
    expect([...page.querySelectorAll('tbody td')].map(td => td.textContent)).toEqual(['<img src=x onerror="alert(1)">', '3', 'Total', '3']);
    expect(page.querySelectorAll('tr.total')).toHaveLength(1);
    expect(page.querySelectorAll('figure rect')).toHaveLength(2);
    expect(page.title).toBe('Spending · 2026');
  });

  it('draws the lines and the shares', () => {
    const svg = lineSvg(['1', '2'], [{key: 'a', label: 'A', values: [1, 2]}, {key: 'b', label: 'B', values: [2], dashed: true}], String);
    expect(svg.match(/<path/g)).toHaveLength(2);
    expect(svg).not.toContain('NaN');
    expect(donutSvg(buildDonutSlices([{label: 'A', weight: '60'}, {label: 'B', weight: '40'}], 'Others')).match(/<circle/g)).toHaveLength(2);
  });
});

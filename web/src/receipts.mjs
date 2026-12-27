// Only keep the fields needed for a local receipt. Never retain prompt, response or key.
export function receipt(alias, response, { run = null, independent = false } = {}) {
  const filtered = response.billing === 'filtered-no-charge';
  return {
    at: new Date().toISOString(), alias, run, independent,
    provider: response.provider || null, model: response.model || null,
    status: response.cancelled ? 'cancelled' : response.error ? 'error' : filtered ? 'filtered' : 'completed',
    costUSD: Number.isFinite(response.cost) && response.cost >= 0 ? response.cost : null,
    tokens: response.tokens ?? null, latencyMs: response.ms ?? null,
    useful: false,
  };
}

export function totals(rows) {
  const unknown = rows.filter(row => row.costUSD == null).length;
  const useful = rows.filter(row => row.status === 'completed' && row.useful).length;
  const known = rows.reduce((sum, row) => sum + (row.costUSD ?? 0), 0);
  return { known, unknown, useful, perOutput: useful && !unknown ? known / useful : null };
}

// A comparison is descriptive of this session, not a quality benchmark.
// Unknown charges (including interrupted calls) never become zero.
export function comparisonRows(rows, { byRoute = false, independentOnly = false } = {}) {
  const groups = new Map();
  for (const row of rows) {
    if (independentOnly && !row.independent) continue;
    const parts = byRoute ? [row.alias, row.provider ?? null, row.model ?? null] : [row.alias];
    const id = JSON.stringify(parts);
    if (!groups.has(id)) groups.set(id, { id, alias: row.alias, provider: byRoute ? parts[1] : null, model: byRoute ? parts[2] : null, rows: [] });
    groups.get(id).rows.push(row);
  }
  return [...groups.values()].map(({ rows, ...group }) => {
    const times = rows.filter(r => r.status === 'completed' && Number.isFinite(r.latencyMs) && r.latencyMs >= 0)
      .map(r => r.latencyMs).sort((a, b) => a - b);
    const m = Math.floor(times.length / 2);
    const medianMs = times.length ? (times.length % 2 ? times[m] : (times[m - 1] + times[m]) / 2) : null;
    return { ...group, ...totals(rows), attempts: rows.length,
      completed: rows.filter(r => r.status === 'completed').length,
      filtered: rows.filter(r => r.status === 'filtered').length,
      errors: rows.filter(r => r.status === 'error').length,
      cancelled: rows.filter(r => r.status === 'cancelled').length,
      measured: times.length, medianMs };
  }).sort((a,b) => a.alias.localeCompare(b.alias) || (a.provider ?? '').localeCompare(b.provider ?? '') || (a.model ?? '').localeCompare(b.model ?? ''));
}

// Only fixed receipt fields leave the browser. Prefix potential spreadsheet
// formulas (including a sign, tab or newline) in untrusted model/alias text.
const csvCell = value => {
  let text = value == null ? '' : String(value);
  if (typeof value === 'string' && /^[\s]*[=+@-]|^[\t\r\n]/.test(text)) text = "'" + text;
  return '"' + text.replace(/"/g, '""') + '"';
};
export function receiptsCSV(rows) {
  const fields = ['at','run','independent','alias','provider','model','status','costUSD','tokens','latencyMs','useful'];
  return [fields.join(','), ...rows.map(row => fields.map(field => csvCell(row[field])).join(','))].join('\r\n') + '\r\n';
}

// Only keep the fields needed for a local receipt. Never retain prompt, response or key.
export function receipt(alias, response) {
  const filtered = response.billing === 'filtered-no-charge';
  return {
    at: new Date().toISOString(), alias,
    provider: response.provider || null, model: response.model || null,
    status: response.error ? 'error' : filtered ? 'filtered' : 'completed',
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

// Same-origin API calls with the user's own scoped project key. A Studio
// session never persists a key or sends it to a user-supplied URL.
const paths = /^\/v1\/(models|health|agents|skills|templates|chat\/completions|audio\/transcriptions|templates\/[a-zA-Z0-9_%.-]+\/run)$/;
export async function studioRequest(key, path, { body, signal } = {}) {
  if (!paths.test(path)) throw new Error('Unsupported Studio endpoint');
  const project = typeof key === 'object' ? key?.project : '';
  const secret = typeof key === 'string' ? key.trim() : '';
  if (!project && !secret) throw new Error('A project API key is required');
  const headers = project ? { 'X-Nabu-Studio-Project': encodeURIComponent(project) } : { Authorization: 'Bearer ' + secret };
  const target = project ? '/api/studio/gateway' + path : path;
  const form = body instanceof FormData;
  if (body != null && !form) headers['Content-Type'] = 'application/json';
  const start = performance.now();
  const res = await fetch(target, {
    method: body == null ? 'GET' : 'POST', credentials: project ? 'same-origin' : 'omit',
    redirect: 'error', cache: 'no-store', headers, signal,
    ...(body != null ? { body: form ? body : JSON.stringify(body) } : {}),
  });
  let data;
  try { data = await res.json(); } catch (error) { if (error.name === 'AbortError') throw error; throw new Error('Invalid gateway response (' + res.status + ')'); }
  if (!res.ok) throw new Error(String(data?.error?.message || data?.error || res.statusText || res.status).slice(0, 400));
  const cost = res.headers.get('X-Nabu-Cost-USD');
  return {
    data, ms: Math.round(performance.now() - start),
    billing: res.headers.get('X-Nabu-Billing') || '',
    cost: cost !== null && cost.trim() !== '' && Number.isFinite(Number(cost)) ? Number(cost) : null,
    provider: res.headers.get('X-Nabu-Provider') || data?.provider || '',
    model: res.headers.get('X-Nabu-Model') || data?.upstream_model || '',
    tokens: data?.usage?.total_tokens ?? null,
  };
}
export const answer = r => {
  const text = r?.data?.choices?.[0]?.message?.content ?? r?.data?.text ?? r?.data?.content;
  return typeof text === 'string' ? text : JSON.stringify(text ?? r?.data ?? null, null, 2);
};
export function estimateRange(alias, input, output) {
  const coords = (alias?.rungs || []).flatMap(r => r.coordinates || []);
  if (!coords.length || coords.some(c => !c.priced)) return null;
  const n = [Number(input), Number(output)];
  if (n.some(x => !Number.isFinite(x) || x < 0)) return null;
  if (coords.some(c => c.price?.per_minute || c.price?.per_image || c.price?.per_credit || c.price?.per_million_chars)) return null;
  const values = coords.map(c => (n[0] * (c.price?.input || 0) + n[1] * (c.price?.output || 0)) / 1e6);
  return { min: Math.min(...values), max: Math.max(...values) };
}
export function validateFlow(steps) {
  return Array.isArray(steps) && steps.length >= 1 && steps.length <= 5 && steps.every(s =>
    typeof s.model === 'string' && s.model.trim() && s.model.length <= 240 &&
    typeof s.instruction === 'string' && s.instruction.trim() && s.instruction.length <= 4000);
}
export function safeFlow(raw) {
  if (!validateFlow(raw?.steps)) throw new Error('Invalid workflow (1–5 steps required)');
  return { name: String(raw.name || 'Workflow').slice(0, 80), steps: raw.steps.map(s => ({ model: s.model, instruction: s.instruction })) };
}
export async function fileDataURL(file) {
  if (!file || !/^image\/(png|jpeg|webp)$/.test(file.type) || file.size > 5 * 1024 * 1024) throw new Error('Choose a PNG, JPEG or WebP under 5 MB');
  return await new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(reader.result);
    reader.onerror = () => reject(new Error('Could not read image'));
    reader.readAsDataURL(file);
  });
}

// Independent mode gives both selections exactly the same system instructions
// and user prompt, never the preceding per-model conversation.
export function chatMessages(system, prompt, history, independent = false) {
  return [...(system.trim() ? [{ role:'system', content:system.trim() }] : []),
    ...(independent ? [] : (history || []).slice(-12)),
    { role:'user', content:prompt.trim() }];
}

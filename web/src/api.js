/*
 * Live console API.
 */

const BASE = '/api';

async function reqPublic(path) {
  const res = await fetch(path);
  if (!res.ok) return [];
  return res.json();
}

async function req(path, options = {}) {
  // Prevent aggressive browser caching for GET requests
  const url = (options.method && options.method !== 'GET') ? BASE + path : BASE + path + (path.includes('?') ? '&' : '?') + '_t=' + Date.now();
  
  const res = await fetch(url, {
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json', ...(options.headers || {}) },
    ...options,
  });

  if (res.status === 401) {
    const err = new Error('unauthenticated');
    err.unauthenticated = true;
    // Nothing read this flag, so an expired session left every card on the
    // page showing the word "unauthenticated" and no way back to the sign-in
    // form short of reloading by hand. The app listens for this and re-checks
    // the session, which renders the sign-in screen.
    window.dispatchEvent(new CustomEvent('nabu:unauthenticated'));
    throw err;
  }
  if (!res.ok) {
    let message = res.statusText;
    let extra = {};
    try {
      const body = await res.json();
      const e = body?.error;
      if (e && typeof e === 'object') {
        message = e.message || message;
        extra = e;
      } else {
        message = e || message;
      }
    } catch {
      /* non-JSON error body */
    }
    // The message is the server's English fallback. Screens translate by
    // `code` and keep the message only as a detail; the extra fields
    // (min_usd, shortfall_usd, days_left …) ride along on `details`.
    const err = new Error(typeof message === 'string' ? message : String(message));
    err.status = res.status;
    err.code = typeof extra.code === 'string' ? extra.code : undefined;
    err.details = extra;
    throw err;
  }
  return res.status === 204 ? null : res.json();
}

// ---- session ----------------------------------------------------------------

export const status = () => req('/status');
export const statusNabu = () => req("/nabu/status");
export const publicModels = () => reqPublic("/api/public/models");
// What a new account pays per million tokens, by model (internal/server/publicprices.go).
export const publicPrices = () => reqPublic("/api/public/prices");



export const setup = (username, password) =>
  req('/setup', { method: 'POST', body: JSON.stringify({ username, password }) });

export const signup = (username, password) =>
  req("/signup", { method: "POST", body: JSON.stringify({ username, password }) });

export const login = (username, password) =>
  req('/login', { method: 'POST', body: JSON.stringify({ username, password }) });

// Sign-in and sign-up in one step; see consoleContinue on the server.
export const continueAuth = (username, password, create = false) =>
  req('/auth/continue', { method: 'POST', body: JSON.stringify({ username, password, create }) });

// Email-first sign-in: step one asks what an address can do ("none",
// "password" or "sso"); a new address then registers with its details.
export const checkEmail = (email) =>
  req('/auth/check', { method: 'POST', body: JSON.stringify({ email }) });

export const register = ({ email, firstName, lastName, mobile, password }) =>
  req('/auth/register', {
    method: 'POST',
    body: JSON.stringify({ email, first_name: firstName, last_name: lastName, mobile, password }),
  });

export const logout = () => req('/logout', { method: 'POST' });

// ---- tokens -----------------------------------------------------------------

export const listTokens = () => req('/tokens');

export const createToken = ({ name, allow, rateLimit, allowedOrigins, providers, routingProfile }) =>
  req('/tokens', {
    method: 'POST',
    body: JSON.stringify({
      name,
      allow,
      rate_limit: rateLimit,
      allowed_origins: allowedOrigins,
      providers,
      routing_profile: routingProfile,
    }),
  });

export const deleteToken = (name) =>
  req(`/tokens/${encodeURIComponent(name)}`, { method: 'DELETE' });

export const setTokenDisabled = (name, disabled) =>
  req(`/tokens/${encodeURIComponent(name)}`, {
    method: 'PATCH',
    body: JSON.stringify({ disabled }),
  });

export const setTokenOrigins = (name, allowedOrigins) =>
  req(`/tokens/${encodeURIComponent(name)}`, {
    method: 'PATCH',
    body: JSON.stringify({ allowed_origins: allowedOrigins }),
  });

export const overview = () => req('/overview');

// ---- usage ------------------------------------------------------------------

export const usage = () => req('/usage');

// Every alias with the models that serve it, their prices, and its voice; an
// administrator can choose which configured model answers first and the voice.
export const aliases = () => req('/aliases');
export const saveAlias = (alias, setting) =>
  req(`/aliases/${encodeURIComponent(alias)}`, { method: 'PUT', body: JSON.stringify(setting) });

export const resetUsage = (project) =>
  req(`/usage/reset${project ? `?project=${encodeURIComponent(project)}` : ''}`, {
    method: 'POST',
  });

// ---- admin accounts ---------------------------------------------------------

export const listAdmins = () => req('/admins');

export const createAdmin = (username, password) =>
  req('/admins', { method: 'POST', body: JSON.stringify({ username, password }) });

// ---- sub-agents & flows ----------------------------------------------------

export const listAgents = () => req('/agents');

export const saveAgent = (agent) =>
  req('/agents', {
    method: 'POST',
    body: JSON.stringify(agent),
  });

export const deleteAgent = (name) =>
  req(`/agents/${encodeURIComponent(name)}`, { method: 'DELETE' });

export const testAgent = (name, message) =>
  req(`/agents/${encodeURIComponent(name)}/test`, {
    method: 'POST',
    body: JSON.stringify({ message }),
  });

export const listFlows = () => req('/flows');

export const saveFlow = (flow) =>
  req('/flows', {
    method: 'POST',
    body: JSON.stringify(flow),
  });

export const deleteFlow = (name) =>
  req(`/flows/${encodeURIComponent(name)}`, { method: 'DELETE' });

export const testFlow = (name, message) =>
  req(`/flows/${encodeURIComponent(name)}/test`, {
    method: 'POST',
    body: JSON.stringify({ message }),
  });

export const patchToken = (name, allowedOrigins, providers, routingProfile) =>
  req(`/tokens/${encodeURIComponent(name)}`, {
    method: 'PATCH',
    body: JSON.stringify({ allowed_origins: allowedOrigins, providers, routing_profile: routingProfile }),
  });

export const getMe = () => req('/me');
// Starts a real payment: answers with an invoice number and the gateway's
// checkout URL, not with a new balance. Nothing is credited until the payer
// comes back and settleMyPayment confirms with the gateway.
//
// With `plan` the server ignores `amount`, charges exactly what the plan still
// needs over the current balance, and buys the plan once the payment lands.
// An empty `gateway` means NabuPay's own page, where the payer picks one.
export const rechargeMe = ({ amount, gateway, plan } = {}) => {
  const body = {};
  if (plan) body.plan = plan;
  else body.amount = Number(amount);
  if (gateway) body.gateway = gateway;
  return req('/me/recharge', { method: 'POST', body: JSON.stringify(body) });
};

// Finishes whatever this account left pending at the gateway. Takes no
// invoice number: the server knows which invoices this caller started, and
// nothing the gateway put in the return URL is worth reading.
export const settleMyPayments = () => req('/me/payments/settle', { method: 'POST' });

// Both of these called get()/post(), which this module has never defined, and
// doubled the /api prefix that req() already adds. Every admin user screen
// threw a ReferenceError before it could render a row.
export const listUsers = () => req('/users');

export const adminRechargeUser = (email, amount) =>
  req('/users/recharge', {
    method: 'POST',
    body: JSON.stringify({ email, amount: Number(amount) }),
  });

// ---- the signed-in account -------------------------------------------------

export const myUsage = () => req('/me/usage');

export const changeMyPassword = (current, next) =>
  req('/me/password', {
    method: 'POST',
    body: JSON.stringify({ current, new: next }),
  });

export const recentRequests = () => req('/requests');

// ---- providers: whose key pays -------------------------------------------

// The catalogue: every upstream this gateway knows of, whether it is wired up
// here, and where the caller stands on using it.
export const listProviders = () => req('/providers');

// Adds a key rather than replacing one: several keys per provider are tried in
// turn, so a key that dies costs a fallback and not the request.
export const saveProviderKey = (name, key, label) =>
  req(`/providers/${encodeURIComponent(name)}/key`, {
    method: 'PUT',
    body: JSON.stringify({ key, label: label || '' }),
  });

// No id removes every key for the provider, which is what "remove my key"
// means when there is one.
export const deleteProviderKey = (name, id) =>
  req(
    `/providers/${encodeURIComponent(name)}/key` + (id ? `?id=${encodeURIComponent(id)}` : ''),
    { method: 'DELETE' },
  );

export const requestProvider = (name, note) =>
  req(`/providers/${encodeURIComponent(name)}/request`, {
    method: 'POST',
    body: JSON.stringify({ note: note || '' }),
  });

// ---- subscriptions: paying to spend the gateway's own keys ----------------

export const listPlans = () => req('/plans');

// idempotencyKey is fresh per click, so a double click charges once;
// confirmSwitch answers the server's 409 about losing the current plan's days.
export const subscribe = (id, { confirmSwitch, idempotencyKey } = {}) =>
  req(`/plans/${encodeURIComponent(id)}/subscribe`, {
    method: 'POST',
    body: JSON.stringify({
      ...(confirmSwitch ? { confirm_switch: true } : {}),
      ...(idempotencyKey ? { idempotency_key: idempotencyKey } : {}),
    }),
  });

export const cancelSubscription = () => req('/subscription', { method: 'DELETE' });

export const listProviderRequests = () => req('/provider-requests');

export const decideProviderRequest = (id, approve, creditUsd, decision) =>
  req('/provider-requests/decide', {
    method: 'POST',
    body: JSON.stringify({ id, approve, credit_usd: Number(creditUsd || 0), decision: decision || '' }),
  });

// ---- skills & templates -------------------------------------------------------

export const listPresets = () => req('/presets');

export const testTemplate = (name, body) =>
  req(`/templates/${encodeURIComponent(name)}/test`, { method: 'POST', body: JSON.stringify(body) });

export const qwenMonitor = (signal) => req("/qwen/monitor", { signal, cache: "no-store" });

export const qwenRequests = (signal) => req("/qwen/requests", { signal, cache: "no-store" });

export const qwenRequestDetail = (id, signal) => req("/qwen/requests/" + encodeURIComponent(id), { signal, cache: "no-store" });

// The server applies requireAdmin to these routes. Public visitors can only read
// the published static overrides for their selected language.
export const localizationCatalog = () => req('/admin/localization/catalog');
export const localizationOverrides = lang => req('/admin/localization/'+encodeURIComponent(lang));
export const saveLocalization = (lang,updates) => req('/admin/localization/'+encodeURIComponent(lang), {method:'PUT',body:JSON.stringify({updates})});

export const studioProjects = () => req("/studio/projects");
export const saveStudioProject = (name, settings) => req("/studio/projects/"+encodeURIComponent(name), {method:"PUT",body:JSON.stringify(settings)});
export const studioTeams = () => req('/studio/teams');
export const createStudioTeam = name => req('/studio/teams',{method:'POST',body:JSON.stringify({name})});
export const inviteStudioTeam = (id,email,role) => req('/studio/teams/'+encodeURIComponent(id)+'/invite',{method:'POST',body:JSON.stringify({email,role})});
export const acceptStudioTeam = id => req('/studio/teams/'+encodeURIComponent(id)+'/accept',{method:'POST'});
export const removeStudioTeamMember = (id,email) => req('/studio/teams/'+encodeURIComponent(id)+'/remove',{method:'POST',body:JSON.stringify({email})});
export const deleteStudioTeam = id => req('/studio/teams/'+encodeURIComponent(id),{method:'DELETE'});
export const assignStudioProjectTeam = (name,team_id) => req('/studio/projects/'+encodeURIComponent(name)+'/team',{method:'PUT',body:JSON.stringify({team_id})});
export const studioCatalog = () => req('/studio/catalog');
export const submitStudioListing = settings => req('/studio/catalog',{method:'POST',body:JSON.stringify(settings)});
export const reviewStudioListing = (id,decision) => req('/studio/catalog/'+encodeURIComponent(id)+'/review',{method:'POST',body:JSON.stringify({decision})});
export const withdrawStudioListing = id => req('/studio/catalog/'+encodeURIComponent(id),{method:'DELETE'});

# NabuGate AI Studio

Open `/panel/studio` or `/admin/studio` while signed in. The Studio uses the
existing OpenAI-compatible API, normal metering, owner-scoped console
sessions and project-key authorization. It does not introduce an unrestricted
console inference endpoint.

## Playground and routing

Select an existing active project directly in Studio, create a new scoped
key and connect immediately, or enter a bearer key manually. Existing keys
use the authenticated owner session, never recover or transmit the stored
key secret, and share the regular API's origin, balance, budget, provider,
model and rate limits. New secrets are shown once for external use. Manually
entered secrets stay in component memory, not local/session storage.
All Studio calls use fixed same-origin endpoints and refuse redirects. Chat and comparison
runs are deliberate, use separate histories and report measured latency,
returned tokens and the gateway cost header. List-price estimates cover
configured priced routes; they do not guarantee final billed amounts.
Routing preferences choose a model suggestion for Playground, not a change
to global routing. Personal quality ratings and latency measurements are
session-local. Health is the existing configuration/availability report,
not a live upstream load test. Recent request counts report recorded calls
and policy denials, not a complete provider failure rate.

## Project budgets and workspaces

Set optional daily and monthly USD thresholds per owned project. Zero
disables a threshold. New POST requests are refused after recorded spend
reaches a threshold; already-running requests can cross it. Budgets are
not a prepaid hard ceiling, and provider charges outside NabuGate are not
included. Recording starts at rollout, uses UTC calendar periods and is
keyed to the individual token identity rather than its reusable display
name. A threshold crossing is flushed with the ledger.

Shared workspaces support owner, contributor and viewer roles. Invitations
appear in the invited account's Studio and require acceptance; email delivery
is not implemented. Contributors can attach only their own keys. Joining
and attaching a key shares its recorded month-to-date spend, including before
the attachment. Owners see member-level totals; viewers see aggregate totals;
contributors see aggregate and their own contribution. No key or balance is
shared, and revocation detaches the removed member's projects. API access
and billing are still owned by each project account.

## Workflow and documents

A workflow runs up to five model calls sequentially with the same scoped key;
each call is normally metered. Import/export contains only step instructions
and model names. No imported workflow runs automatically. Existing managed
agent and flow aliases can be selected; the administrative editor remains
under Agents. This is a sequential editor, not a background scheduler or a
branching graph executor.

Document Studio extracts text from local PDFs in the browser or renders up
to five selected pages for explicit OCR/table extraction requests. It can
also send PNG/JPEG/WebP and audio to permitted model/transcription aliases.
PDFs are capped at 20 MB, images at 5 MB and audio at 15 MB. AI-extracted
text and tables require review. No server-side bulk document job API is
added by this release.

## Catalog

Existing templates and skills are fetched with the caller's scoped key.
Community submissions start pending; only an administrator can approve or
reject publication. Approved entries are visible to signed-in users. A user
can withdraw their own entry and explicitly load another approved prompt
into Playground. This is a free reviewed catalog, not a commercial seller
ledger: paid listings, marketplace commissions and external payouts are
not enabled.

## Verification

Run `go test ./...`, `node --test web/tests/studio.test.mjs`, and
`cd web && npm run build`. The optional local browser QA uses Python
Playwright, a built frontend and mocked APIs; it makes no model purchases
or production writes. Run `python3 web/tests/studio_browser_qa.py` from the
repository root after installing Playwright and Chromium. Set
`CHROME_EXECUTABLE` if using an existing Chrome binary.

# Adaptive routing (staged)

This branch adds per-key speed, balanced (default), and quality preferences
and per-request overrides to the chat API. Explicit provider/model pins remain
pinned. Automatic selection is for generic aliases. Request preferences never
grant access to a provider. Paid text/vision backup requires an explicit
`nabu_allow_paid_fallback: true` in the request and remains subject to the
existing policy and credit checks.

Example: POST /v1/chat/completions
```json
{"model":"nabu-auto","nabu_routing":"balanced","nabu_importance":"normal",
"nabu_allow_paid_fallback":false,
"messages":[{"role":"user","content":"Translate this paragraph into Arabic."}]}
```

### Attempt timeout
A target that hangs without refusing keeps the request to itself until the
caller gives up, and the next target is never tried. A caller that knows how
long it will wait can say so with `"nabu_attempt_timeout_ms": 15000` in the chat
body, or the `X-Nabu-Attempt-Timeout-Ms` header (1000 to 120000; the header
wins). A target that has not answered by then is dropped and the next one is
tried. For a stream the limit ends at the first token. The last target that can
serve is never cut short, and without the field nothing changes.

It needs somewhere to go: `nabu-smart` usually resolves to `nabu-quality`, which
has one target, so a caller that wants a backup must also send
`nabu_allow_paid_fallback: true`. Set the limit above the model's normal time
and below your own: Ling answers in 5 to 20 seconds when healthy.

Configured model catalogue is not a guarantee of upstream availability or
quality. Exact ParsPack prices in this change use the operator-provided free
catalogue; confirm actual billing before commercial release. Local compute
tariffs are unchanged.

## December 7, 2026 live synthetic benchmark (UTC)

| Candidate | Task | Outcome | Seconds |
|---|---|---|---:|
| Ling 3.1 Flash | Availability | READY | 1.82 |
| Ling 3.1 Flash | Persian legal translation | Correct currency and conditions | 21.37 |
| Ling 3.1 Flash | Arabic legal translation | Correct currency and conditions | 31.13 |
| Ling 3.1 Flash | Recommendation with hard constraints | Correct | 6.21 |
| Ling 3.1 Flash | 24-order analysis + strict JSON | No usable output | 37.64 |
| Qwen 3.5 4B | Persian translation | Incorrect currency | 11.57 |
| Qwen 3.5 4B | Arabic translation | Incorrect currency | 2.31 |
| Qwen 3.5 4B | 24-order analysis + strict JSON | Incorrect | 3.13 |
| Qwen 3.5 4B | Recommendation | Incorrect | 1.45 |
| Qwen 3.5 4B | Visual count | Correct content; fenced JSON | 1.33 |
| ParsPack whisper-1 | English synthetic voice | Correct invoice, amount, date | 31.81 |
| ParsPack gpt-transcribe | Batch STT | HTTP 400 | 31.34 |
| ParsPack gpt-live-transcribe | Batch STT | HTTP 424; realtime untested | 8.95 |
| Nemotron Omni exact ID | Chat probe | Empty completion | 35.42 |

Other availability probes: Abrha empty completion; Laguna M.1,
Space Bunny, Gemma 3n, Nemotron 12B VL HTTP 404; Laguna XS.2,
Crouton, Nemotron 9B HTTP 424. These are availability observations,
not model quality rankings. Realtime, music, embeddings, moderation
and TTS require capability-specific tests. No model is certified for
critical financial or numerical decisions from these tests.

## Remote MCP
`GET /v1/mcp/telegram/tools` and `POST /v1/mcp/telegram/call` use the
caller's own MCP bearer credential (X-Nabu-MCP-Token) and an authorized gateway
key. Only allowlisted read-only tools are exposed; history requires an explicit
chat reference. Do not send the MCP token in Telegram messages. The connector
registry is extensible; OAuth linking, agent automatic tool selection, and
Telegram inline history are not yet integrated. Inline queries do not provide
the destination chat ID. Never implicitly read history from another chat.

## Release gate
Keep the old deployment serving. The existing volume holds mutable state and
must not be shared by two uncoordinated writers. A safe production cutover
requires a tested state migration/coordination plan and proxy readiness/drain
checks. The routing-only overlay is /data/routing-overrides.yaml; do not
replace the current full config with a stale /data/config.yaml.

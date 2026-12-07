# NabuGate Telegram

This optional, isolated adapter uses Telegram's official Bot API and NabuGate's
existing OpenAI-compatible endpoint. No gateway router changes, MTProto login,
or business-account session is needed.

- Inline: type @<your_bot_username> followed by a query, then select the answer.
  Inline is a preview only: it never performs side effects. Slow or superseded
  requests return no result; send an actual mention for longer requests.
- Guest: send a message tagging the bot (or reply to a previous guest response)
  in a supported private/group chat. Telegram delivers guest_message and the
  bot responds once using answerGuestQuery, without joining or reading history.
- Group/private bot chat: messages explicitly mentioning the bot, /ask, or
  replies to the bot are answered. Reply context is the selected text/caption
  only; document/audio/image content is not fetched in this version.
- This is text assistance (Q&A, translation, drafting, summarization, code
  explanation). Arbitrary MCP tools, external mutations and private account
  access are intentionally not exposed. The model is nabu-fast by default.

## Setup

1. Create a dedicated bot in BotFather. Do not reuse a bot whose updates are
   handled by another app. Enable Inline Mode and Guest Mode in its settings
   (or run the explicit --configure command). Leave group privacy enabled.
2. Create a dedicated NabuGate project key, restrict it to the intended chat
   alias and assign a spending/request limit. Never reuse a general admin key.
3. Put the values in /etc/nabugate-telegram/bot.env, readable only by root:
   NABUGATE_TELEGRAM_BOT_TOKEN, NABUGATE_TELEGRAM_GATEWAY_KEY,
   NABUGATE_TELEGRAM_ALLOWED_USERS (comma-separated verified numeric Telegram
   user IDs), optionally NABUGATE_TELEGRAM_MODEL=nabu-fast.
   Do not put secrets in Git or paste them into chats.
4. Install telegram_bot.py at /opt/nabugate-telegram/telegram_bot.py and
   nabugate-telegram.service under /etc/systemd/system. Verify with
   systemd-analyze verify. Load the environment through a root-owned admin
   shell or a transient unit, then run the script with --check or --configure.
   Confirm both capabilities via getMe. Never override another webhook.
5. systemctl daemon-reload; systemctl enable --now nabugate-telegram
   Only start after configuring all three required settings.
   Test first in a private chat using a permitted ID, then inline and guest mode.
6. To stop: systemctl disable --now nabugate-telegram. This does not revoke a
   token or change other bots.

## Privacy and delivery

Only allowlisted human IDs can initiate work. Replies are scoped to Telegram's
guest query ID or original chat/message/topic. Inline results are personal and
uncached by Telegram; an in-memory short-lived cache is scoped to the caller.
There is a finite concurrency and per-user rate limit, no chat history storage,
no prompt logs, and no tool execution. Messages explicitly quoted by callers
are sent to NabuGate and may be processed by its configured upstream providers.
Results posted in a shared chat are visible to other members. Polling persists
only the update offset. Crash recovery is at-most-once: a reply can be lost
but is not blindly re-sent after a restart. One polling instance per bot.

## Public local-only mode
Set NABUGATE_TELEGRAM_PUBLIC_LOCAL=1 on Nabux with a dedicated bot token. This explicitly permits all human users and uses the fixed private Windows Ollama tunnel, not the shared NabuGate paid model aliases. The durable public worker described below uses Redis Streams for pending direct requests. Inline previews remain short-lived and lower priority. No account data, tools, or cloud fallback are available. The upstream Ollama GPU is shared with other authorized local workloads.

## Durable public queue (supersedes earlier RAM-only direct queue)
Dedicated Redis 7 Streams, single consumer, appendonly yes / appendfsync always,
noeviction; Unix socket only. Up to 512 accepted direct jobs. Pending direct
requests and Telegram update-ID deduplication survive ordinary bot/Redis
restarts. Telegram polling cursor is committed only after durable acceptance.
Direct jobs expire after 30 minutes, Guest after 3 minutes; inline previews
remain ephemeral and are skipped during a direct backlog. Up to eight
outstanding direct jobs per user, bounded by a durable per-minute rate limit. Local jobs interrupted before sending can
resume; ambiguous account-billed work or Telegram delivery is recorded as
needs_review instead of replayed. Completed entries are removed; only aggregate
status counts remain (AOF may retain prior data until rewritten). Protect the
data directory and do not expose the Unix socket to other services.
Single GPU worker does not imply high inference throughput or high availability
against loss of the entire host/volume.

## Guest reply chains
Enable Guest Mode in the official BotFather Mini App for @NabuGateBot.
The subscription is ready even while getMe's feature flag is stale, but
Telegram itself must authorize and deliver guest queries. Reply to any
message and send an explicit mention; with no question, the bot offers a
short opinion in the quoted text's language. Reply to a previous guest
answer and tag the bot again to summarize, translate, rewrite or continue.
An explicitly selected quote takes precedence over the whole reply. No
surrounding conversation is fetched, and no private account history or
external tool action is used in guest chats. The only destination for a
guest answer is its guest_query_id. Media without accessible text is not
silently interpreted. Direct messages and persistent Redis remain intact.

## Private NabuDesk relay (optional)
The existing Redis consumer accepts text-only tasks through a dedicated Unix
socket. No chat credentials, destination or account history reach the model.
The relay is off unless NABUGATE_DESK_RELAY_SOCKET points to
/var/lib/nabugate-desk-relay/queue.sock. Provision a private directory owned
by root with group nabugate-desk-relay, add the service to that supplementary
group and grant a systemd ReadWritePaths entry for that directory. Mount only
the socket directory into the authorized Desk worker; never mount the Redis
socket or bot credentials. A caller uses a random 64-hex key, submit/status/ack.
Up to eight outstanding jobs per Desk owner, same single GPU consumer, same durable AOF.
Result is atomically stored with XACK, expires after 30 minutes, removed on ack.

## Multiple requests and queue estimates
The durable stream accepts up to eight outstanding requests per caller (12 new requests per minute), bounded globally by capacity and the reply deadline. Normal bot messages receive an immediate queue position and estimated time to completion. The estimate uses the last measured service-time exponential average (initial 20 seconds); it is not a guarantee. Guest queries only get their final answer, because they cannot be answered twice. Inline behavior is unchanged. The Desk relay submit/status responses expose the same position and estimated_seconds; old status-only callers remain compatible. Existing stream entries survive the upgrade without conversion or deletion.

## Native Telegram rich responses
Local Qwen retains the tested 4096-token context and generates up to 1536
output tokens for queued text jobs (384 for latency-sensitive inline previews).
Text is bounded to 16000 characters and 30000 UTF-8 bytes, with an explicit
limit marker if exceeded. Native Rich HTML is constructed from text-only
Markdown; never pass through arbitrary HTML or remote media. Normal, guest,
inline and Desk responses share the renderer. A definitive 400/404 rich
rejection falls back to ordinary Telegram HTML; normal and Desk replies can
span multiple messages. An ambiguous send is never blindly repeated.
Rich reply context uses visible text only.

## Opt-in direct-chat personal assistant
/memory on explicitly enables private personal state; /memory off deletes it
from the active SQLite database. /settings shows commands and retention.
/remember TEXT, /memories, /forget ID or all manage explicit notes.
/history displays bounded excerpts of saved recent turns; /new clears only recent conversation. /todo TEXT, /tasks, /done ID and
/delete_task ID manage a private task list. Explicit reminders are supported; no external tool actions.
Only authenticated human direct chats where chat ID equals sender ID may use
this state. Inline, guest, groups and NabuDesk use no personal context.
History is bounded to six successful delivered turns, retained seven days;
notes and tasks are limited and expire after 30 days, as do inactive profiles.
No automatic memory activation. No third-party/cloud inference. Data is stored
with mode 0600 in the service's private StateDirectory, not end-to-end encrypted.
Do not store secrets. Known credential patterns are rejected, but this is not a
general secret detector. Redis queue/AOF and Telegram messages are separate
from the personal database. Commands are serialized in the existing FIFO.
No new remote access, account linking, or paid model.

## Scheduled private reminders
Requires explicit /memory on. /timezone Asia/Muscat sets the timezone for
new schedules (default UTC). /remind 30m TEXT or /remind 2h TEXT, /remind
YYYY-MM-DD HH:MM TEXT and /remind daily HH:MM TEXT create reminders.
One-minute minimum, 29-day horizon; daily recurrence expires after 29 days.
DST gaps are rejected for exact times, skipped for daily; repeated clock
times use the first occurrence. /reminders shows active and recent status;
 /cancel_reminder ID or all cancels pending reminders. Existing schedules keep
their original timezone. /memory off deletes reminder data, settings and
personal context. The independent scheduler reads the private durable SQLite
database and sends only to the authenticated creator's direct bot chat; no GPU
or cloud inference is used. A claimed send is never replayed after an ambiguous
failure or crash; status becomes uncertain, daily series stops on delivery
failure. Due reminders up to 24 hours late may be sent after downtime; older
ones are marked missed (daily resumes at the next valid time). No guarantee
of delivery if the server is down or Telegram blocks the bot. Max 10 active
and 100 retained per user. No credentials in reminder text.

## Private photo analysis
Direct private bot messages can include a Telegram compressed photo, or a
reply to a photo in that direct chat. The durable job contains only its
opaque Telegram file reference and text, never image bytes. Download only
from the official Telegram file API, no redirects, max 2 MB and selected
Telegram dimensions at most 1280 pixels. Qwen receives the image via the
existing private local tunnel; no cloud model or arbitrary URL is used.
Media and its answer are not recorded in personal history. Telegram and
the temporary Redis queue/AOF have separate retention. No group, Guest,
Inline or Desk media processing; no video/documents yet.

## Private voice transcription
When NABUGATE_WHISPER_URL is configured, compressed Telegram voice notes
(Ogg Opus, up to 120 seconds and 2 MB) sent to the private bot or explicitly
replied to there are transcribed in their original language by local Whisper.
The queue stores only the opaque Telegram file ID, not voice bytes. Download
from the fixed Telegram file API; validate a bounded Ogg stream and submit
only to the configured private IPv4 ASR endpoint on port 9000. If the ASR
uses an API key, provide a systemd LoadCredential named whisper-api-key.
No arbitrary URLs, redirects, proxy, cloud provider or model-generated
transcript. Transcripts are plain text, may contain recognition errors,
and are not recorded in private memory or executed as instructions.
No group, guest, inline or Desk audio access. A user can reply to the
returned transcript to request a summary or translation. If the ASR
container address changes, update the private service configuration.

### Windows CPU transcription and explicit Desk voice replies
The production adapter uses only the signed loopback Windows STT route at
127.0.0.1:18437, with a systemd LoadCredential named windows-stt-signing-key.
No server-side Whisper fallback. For Desk owner-authored mentions, the CRM
fetches only the selected voice with its own Telegram bot credentials and
sends bounded Opus bytes over the existing private Unix socket. A private
0600 spool retains at most 24 clips / 24 MB; Redis stores references only.
The worker defers unavailable Windows voice jobs for 15 seconds, while
unrelated jobs can proceed. The existing 30-minute expiry still applies.
Completed audio is deleted; abandoned files are cleaned after one hour.
Transcript is returned as plain text without Qwen rewriting. No media
in Inline, guest or group chats. No changes to CRM bot credentials.

import { useSourceT } from '../../i18n/index.jsx';
import CodeBlock from '../../components/CodeBlock.jsx';
import { Callout, EnvTabs, Faq, GuideVideo, H1, H2, Lead, Steps } from './parts.jsx';

/*
 * The English documentation. It mirrors content.fa.jsx section for section
 * and element for element; a section added there needs its counterpart here,
 * or English readers get the Persian one (see Docs.jsx).
 */
export default function DocsEn({ active, go, BASE, ORIGIN, KEY }) {
  const lt = useSourceT();
  return (
    <>
      {active === 'intro' && (
        <section>
          <H1>{"" + lt("Quickstart") + ""}</H1>
          <Lead>{"" + lt("NabuGate is an OpenAI-compatible gateway: one URL, one key, and access to models from OpenAI, Anthropic, Google, and more, with automatic fallback. Any tool or library that works with OpenAI works with NabuGate once you change the base URL.") + ""}</Lead>
          <Steps items={[
            <>{"" + lt("Sign up in the") + " "}<a href="/panel/">{"" + lt("console") + ""}</a>{"" + lt(". Accounts are created with an email address; you can also sign in with Google or Nabu.") + ""}</>,
            <>{"" + lt("Top up your account from “Plans & top-up”. You pay for what you use, and your balance never expires.") + " "}<button className="linklike" onClick={() => go('billing')}>{"" + lt("Details") + ""}</button></>,
            <>{"" + lt("Create a key in “API keys”. It starts with") + " "}<code>ng-</code>{" " + lt("and is shown in full only once.") + ""}</>,
            <>{"" + lt("Set the base URL to") + " "}<code dir="ltr">{BASE}</code>{" " + lt("and the model to one of the names from") + " "}<code dir="ltr">GET {BASE}/models</code>{" " + lt("(for example") + " "}<code>nabu-fast</code>).</>,
          ]} />
          <H2>{"" + lt("The three values you need everywhere") + ""}</H2>
          <div className="card card-flat" style={{ padding: 18 }}>
            <div className="kv">
              <div className="line"><span>{"" + lt("Base URL") + ""}</span><strong className="mono" dir="ltr">{BASE}</strong></div>
              <div className="line"><span>{"" + lt("API Key") + ""}</span><strong className="mono" dir="ltr">ng-…</strong></div>
              <div className="line"><span>{"" + lt("Model") + ""}</span><strong className="mono" dir="ltr">nabu-fast · nabu-smart · openai/gpt-… · anthropic/claude-…</strong></div>
            </div>
          </div>
          <H2>{"" + lt("Environment variables") + ""}</H2>
          <EnvTabs BASE={BASE} KEY={KEY} />
          <Callout icon="💡"><strong>{"" + lt("Claude Code uses a different base URL:") + ""}</strong>{" " + lt("no") + " "}<code>/v1</code>{"" + lt(", and") + " "}<code>ANTHROPIC_*</code>{" " + lt("variables instead.") + " "}<button className="linklike" onClick={() => go('claude-code')}>{"" + lt("Claude Code guide") + ""}</button></Callout>
        </section>
      )}

      {active === 'billing' && (
        <section>
          <H1>{"" + lt("Billing & top-ups") + ""}</H1>
          <Lead>{"" + lt("NabuGate has no monthly subscription. You have a USD wallet, and each request deducts exactly the model’s real price from it. Top up whenever you like; your balance never expires.") + ""}</Lead>
          <H2>{"" + lt("How payment works") + ""}</H2>
          <Steps items={[
            "" + lt("In the console, go to “Plans & top-up” and choose a package or a custom amount ($1 to $5,000).") + "",
            "" + lt("You’re redirected to the bank gateway, which shows the amount in Toman at the day’s rate. You enter your card details there; this console never sees or stores any card information.") + "",
            "" + lt("After paying, you land back on “Balance & usage”. The console asks the gateway itself whether the payment arrived, and credits your balance only once it’s confirmed.") + "",
            "" + lt("Your keys work with the new balance immediately. There’s no need to create a new key.") + "",
          ]} />
          <H2>{"" + lt("Why USD?") + ""}</H2>
          <p>{"" + lt("The gateway prices every model in US dollars (the same unit providers publish their prices in), and your balance is kept in that unit too, so a number never means two different things in two places. The bank gateway shows the Toman equivalent at the moment you pay, and it appears on your bank receipt.") + ""}</p>
          <H2>{"" + lt("How much does a request cost?") + ""}</H2>
          <p>{"" + lt("Each model is priced per million input and output tokens; you can see the rates in “Models”. Every response carries two headers, so you’re never caught off guard:") + ""}</p>
          <CodeBlock code={`X-Nabu-Balance-USD: 4.1837       # remaining balance after this request
X-Nabu-Balance-Warning: low       # only when the balance is below $1`} label="response headers" />
          <p style={{ marginTop: 12 }}>{"" + lt("Usage is tracked separately for each key; create one key per app so you know where the money went.") + ""}</p>
          <H2>{"" + lt("When your balance runs out") + ""}</H2>
          <p>{"" + lt("Requests are rejected with") + " "}<code>402 Payment Required</code>{" " + lt("and logged in “Recent requests” with the reason “insufficient balance”. Top up any amount and the key works again immediately.") + ""}</p>
          <Callout kind="ok" icon="✓">{"" + lt("Your balance can’t be transferred between accounts or withdrawn as cash, but it never expires either.") + ""}</Callout>
        </section>
      )}

      {active === 'payment-issues' && (
        <section>
          <H1>{"" + lt("Payment issues") + ""}</H1>
          <Lead>{"" + lt("The general rule: the console doesn’t trust anything written in the URL the bank sends you back to. Every time you open “Balance & usage” or “Payments”, the status of your pending invoices is fetched directly from the gateway itself, and as soon as one is confirmed, your balance is credited exactly once. So the first step for any problem is to reload the page or click “Check status”.") + ""}</Lead>
          <Faq q={"" + lt("Money left my account but my balance didn’t go up") + ""}>{"" + lt("Go to “Payments” and click “Check status”. If the bank has confirmed the transaction, your balance is credited on the spot. Some gateways (crypto payments, for example) take a few minutes to confirm. If it’s still “Pending” after 30 minutes, send the invoice ID to support. A payment that is never confirmed is returned to your card by the bank within 72 hours.") + ""}</Faq>
          <Faq q={"" + lt("I saw an error page after paying, or my browser closed") + ""}>{"" + lt("That’s fine. The invoice is registered to your account before you’re sent to the bank, and confirming it doesn’t depend on your browser. Sign in to the console and open “Payments”.") + ""}</Faq>
          <Faq q={"" + lt("Error: “The payment gateway did not return a checkout URL”") + ""}>{"" + lt("The payment bridge couldn’t get an invoice from the bank; this is usually a temporary gateway outage. Try again in a few minutes. If it keeps happening, an admin should check the gateway logs for") + " "}<code>payment bridge refused</code>{" " + lt("(see the gateway setup section).") + ""}</Faq>
          <Faq q={"" + lt("The message “no payment gateway is configured on this deployment”") + ""}>{"" + lt("This deployment has no payment gateway; the payment buttons won’t work until an admin sets") + " "}<code>NABUPAY_URL</code>{" " + lt("and") + " "}<code>NABUPAY_SECRET</code>{"" + lt(". Contact support for a manual top-up.") + ""}</Faq>
          <Faq q={"" + lt("The payment shows “Underpaid”") + ""}>{"" + lt("The bank or crypto gateway reported collecting less than the invoice asked for, so nothing was credited automatically. Send the invoice ID to support; they will credit what actually arrived or arrange the rest.") + ""}</Faq>
          <Faq q={"" + lt("The payment shows “Expired”") + ""}>{"" + lt("The invoice was never confirmed within seven days, so it is no longer checked. Nothing was charged to your balance. If money did leave your card, the bank returns it; if not, send the invoice ID to support.") + ""}</Faq>
          <Faq q={"" + lt("My balance is less than the plan’s price") + ""}>{"" + lt("Press “Pay the difference and activate”: you pay only the shortfall (at least $1), and the plan is activated as soon as the payment is confirmed — no second step.") + ""}</Faq>
          <Faq q={"" + lt("I paid twice") + ""}>{"" + lt("Each invoice is credited to your balance only once, and refreshing the page never counts anything twice. If you really do have two successful transactions at the bank, both appear in “Payments” with separate IDs, and both have been credited to your balance. To get one of them refunded, give the invoice ID to support.") + ""}</Faq>
          <Faq q={"" + lt("The amount on the bank page is different from what I chose") + ""}>{"" + lt("You choose an amount in dollars and the bank charges in Toman; the conversion uses the gateway’s live rate. What’s added to your balance is exactly the dollar amount you chose, regardless of that day’s rate.") + ""}</Faq>
          <Faq q={"" + lt("My key still returns 402 after topping up") + ""}>{"" + lt("Check your balance in “Balance & usage”. If it’s still zero, the payment hasn’t been confirmed; click “Check again”. If your balance is positive but you still get 402, the key belongs to a different account; in “API keys”, make sure you’re using a key that was created in this account.") + ""}</Faq>
          <H2>{"" + lt("What support needs to follow up") + ""}</H2>
          <p>{"" + lt("The invoice ID from the “Payments” table, the date and amount, and your account email. Your card number and the full bank receipt aren’t needed.") + ""}</p>
        </section>
      )}

      {active === 'models' && (
        <section>
          <H1>{"" + lt("Models & aliases") + ""}</H1>
          <Lead>{"" + lt("Instead of naming a specific model, you usually call an") + " "}<strong>{"" + lt("alias") + ""}</strong>{"" + lt(": a name like") + " "}<code>nabu-fast</code>{" " + lt("that the gateway backs with a chain of models from several providers. If the first one is down or returns an empty response, the next one is tried, and you only ever see the answer.") + ""}</Lead>
          <H2>{"" + lt("Live list") + ""}</H2>
          <CodeBlock code={`curl ${BASE}/models -H "Authorization: Bearer ${KEY}"`} />
          <p style={{ marginTop: 12 }}>{"" + lt("The output includes every alias, sub-agent, flow, and direct model. Put any of these names in the") + " "}<code>model</code>{" " + lt("field.") + ""}</p>
          <H2>{"" + lt("Three kinds of names") + ""}</H2>
          <ul style={{ paddingInlineStart: 20, display: 'flex', flexDirection: 'column', gap: 8 }}>
            <li><strong>{"" + lt("Aliases") + ""}</strong>{" " + lt("such as") + " "}<code>nabu-fast</code>, <code>nabu-smart</code>, <code>nabu-embed</code>, <code>nabu-vision</code>{"" + lt(": a chain across several providers, with fallback. Choose these for everyday work.") + " "}<code>nabu-vision</code>{" " + lt("reads screenshots:") + " "}<code>gpt-4o</code>{" " + lt("first, then Gemini 2.5 Flash on Google’s OpenAI-compatible endpoint (and a second Google project), then Qwen3-VL, then Claude. Send images as") + " "}<code>image_url</code>{" " + lt("parts, either a") + " "}<code>data:</code>{" " + lt("URL or") + " "}<code>https</code>.</li>
            <li><strong>{"" + lt("Direct models") + ""}</strong>{" " + lt("such as") + " "}<code dir="ltr">openai/gpt-…</code>, <code dir="ltr">openrouter/…</code>{" " + lt("(the whole OpenRouter catalogue) or") + " "}<code dir="ltr">huggingface/…</code>{" " + lt("(Hugging Face Inference Providers): no fallback, exactly that model. Use these when you need reproducible results.") + ""}</li>
            <li><strong>{"" + lt("Agents / flows") + ""}</strong>{" " + lt("such as") + " "}<code>cine-motion-designer</code>{"" + lt(": an assistant with a ready-made system prompt, called just like a model.") + ""}</li>
          </ul>
          <Callout kind="warn" icon="⚠️">{"" + lt("Don’t use an alias with fallback to") + " "}<strong>{"" + lt("build a vector index") + ""}</strong>{"" + lt(": vector width differs between providers. Use an alias without fallback, such as") + " "}<code>write-embed</code>.</Callout>
        </section>
      )}

      {active === 'env' && (
        <section>
          <H1>{"" + lt("Environment variables") + ""}</H1>
          <Lead>{"" + lt("Most tools and libraries read these two variables, so you don’t have to touch your code.") + ""}</Lead>
          <EnvTabs BASE={BASE} KEY={KEY} />
          <H2>{"" + lt("Making them permanent") + ""}</H2>
          <p>{"" + lt("On macOS/Linux, add the two lines to") + " "}<code dir="ltr">~/.zshrc</code>{" " + lt("or") + " "}<code dir="ltr">~/.bashrc</code>{"" + lt(". On Windows, use “Edit environment variables for your account”, or") + " "}<code dir="ltr">[Environment]::SetEnvironmentVariable(...)</code>{" " + lt("in PowerShell.") + ""}</p>
          <Callout icon="💡">{"" + lt("The official OpenAI SDKs (Python, Node, Go, and others) pick up these two variables without any arguments.") + ""}</Callout>
        </section>
      )}

      {active === 'cursor' && (
        <section>
          <H1>{"" + lt("Connect Cursor") + ""}</H1>
          <Lead>{"" + lt("Cursor lets you override the OpenAI base URL. Once you do, every model NabuGate offers can be selected in Cursor.") + ""}</Lead>
          <Steps items={[
            <>{"" + lt("Open Settings → Models.") + ""}</>,
            <>{"" + lt("Under OpenAI API Key, enter your") + " "}<code>ng-…</code>{" " + lt("key.") + ""}</>,
            <>{"" + lt("Turn on") + " "}<strong>{"" + lt("Override OpenAI Base URL") + ""}</strong>{" " + lt("and enter") + " "}<code dir="ltr">{BASE}</code>.</>,
            <>{"" + lt("Add an alias name with “+ Add model” (for example") + " "}<code>nabu-smart</code>{"" + lt(") and click Verify.") + ""}</>,
          ]} />
          <Callout kind="warn" icon="⚠️">{"" + lt("Cursor sends a small request to verify the setup; if your balance is zero, it fails with 402. Top up first.") + ""}</Callout>
        </section>
      )}

      {active === 'cline' && (
        <section>
          <H1>{"" + lt("Cline, Roo Code, and Continue") + ""}</H1>
          <Lead>{"" + lt("All three accept an “OpenAI Compatible” provider and take three values.") + ""}</Lead>
          <CodeBlock code={`API Provider : OpenAI Compatible
Base URL     : ${BASE}
API Key      : ${KEY}
Model ID     : nabu-smart`} label="settings" />
          <H2>{"" + lt("Continue") + ""}</H2>
          <CodeBlock code={`{
  "models": [{
    "title": "NabuGate",
    "provider": "openai",
    "apiBase": "${BASE}",
    "apiKey": "${KEY}",
    "model": "nabu-smart"
  }]
}`} label="~/.continue/config.json" />
          <Callout icon="💡">{"" + lt("Use") + " "}<code>nabu-smart</code>{" " + lt("for coding and") + " "}<code>nabu-fast</code>{" " + lt("for quick, cheap tasks. Tool calling is fully supported.") + ""}</Callout>
        </section>
      )}


      {active === 'claude-code' && (
        <section>
          <H1>{"" + lt("Connecting Claude Code through NabuGate") + ""}</H1>
          <Lead>{"" + lt("Claude Code uses the Anthropic Messages protocol at") + " "}<code>/v1/messages</code>{"" + lt(", not the OpenAI chat endpoint. Direct connection requires a deployment of NabuGate with this endpoint enabled. It does not sign you into Claude.ai or confer a Claude subscription.") + ""}</Lead>
          <Callout kind="warn" icon="⚠️">{"" + lt("Anthropic's terms restrict reselling or intermediating Claude Code usage for end users without an appropriate agreement. Use credentials and billing owned by the end user (BYOK), a supported provider or an authorized agreement. Never share Claude.ai cookies or OAuth session tokens.") + ""}</Callout>
          <Steps items={[
            <>{"" + lt("Sign in to the") + " "}<a href="/panel/login">{"" + lt("NabuGate console") + ""}</a>{" " + lt("and create an API key for this client.") + ""}</>,
            <>{"" + lt("Check that") + " "}<code dir="ltr">{ORIGIN}/v1/messages</code>{" " + lt("is available, using the") + " "}<button className="linklike" onClick={() => go('claude-desktop')}>{"" + lt("gateway test") + ""}</button>.</>,
            <>{"" + lt("Set the environment variables and run") + " "}<code>claude</code>.</>,
          ]} />
          <H2>{"" + lt("macOS / Linux") + ""}</H2>
          <CodeBlock code={`export ANTHROPIC_BASE_URL="${ORIGIN}"
export ANTHROPIC_API_KEY="${KEY}"
export ANTHROPIC_AUTH_TOKEN="${KEY}"
export ANTHROPIC_MODEL="nabu-smart"
export ANTHROPIC_SMALL_FAST_MODEL="nabu-fast"
claude`} label="bash · zsh" />
          <H2>{"" + lt("Windows PowerShell") + ""}</H2>
          <CodeBlock code={`$env:ANTHROPIC_BASE_URL="${ORIGIN}"
$env:ANTHROPIC_API_KEY="${KEY}"
$env:ANTHROPIC_AUTH_TOKEN="${KEY}"
$env:ANTHROPIC_MODEL="nabu-smart"
$env:ANTHROPIC_SMALL_FAST_MODEL="nabu-fast"
claude`} label="PowerShell" />
          <H2>{"" + lt("Persistent per-user configuration") + ""}</H2>
          <CodeBlock code={`{
  "env": {
    "ANTHROPIC_BASE_URL": "${ORIGIN}",
    "ANTHROPIC_API_KEY": "${KEY}",
    "ANTHROPIC_AUTH_TOKEN": "${KEY}",
    "ANTHROPIC_MODEL": "nabu-smart",
    "ANTHROPIC_SMALL_FAST_MODEL": "nabu-fast"
  }
}`} label="~/.claude/settings.json" />
          <Callout icon="💡">{"" + lt("Claude Code's base URL does not end in") + " "}<code>/v1</code>{"" + lt(". OpenAI-compatible clients such as Cursor use a URL with") + " "}<code>/v1</code>{"" + lt(". Never commit personal credentials to a project settings file.") + ""}</Callout>
        </section>
      )}

      {active === 'claude-desktop' && (
        <section>
          <H1>{"" + lt("Claude Desktop on a NabuGate key") + ""}</H1>
          <Lead>{"" + lt("Claude Desktop has a Gateway mode: instead of an Anthropic account, it sends requests to a gateway you choose. With this guide, chat, Cowork and Code in the desktop app are billed to your NabuGate wallet, and you do not sign in to Claude.ai.") + ""}</Lead>
          <GuideVideo name="claude-desktop" />
          <H2>{"" + lt("Steps") + ""}</H2>
          <Steps items={[
            <>{"" + lt("In the") + " "}<a href="/panel/">{"" + lt("NabuGate panel") + ""}</a>{"" + lt(", open “API keys” and create a key. It starts with") + " "}<code>ng-</code>{" " + lt("and is shown in full only once.") + ""}</>,
            <>{"" + lt("Open Claude Desktop but") + " "}<strong>{"" + lt("do not sign in") + ""}</strong>{"" + lt(". On Windows use the") + " "}<code>☰</code>{" " + lt("menu at the top left, on macOS the menu bar:") + " "}<code>Help → Troubleshooting → Enable Developer Mode</code>.</>,
            <>{"" + lt("From the new Developer menu, open") + " "}<code>Configure Third-Party Inference…</code>.</>,
            <>{"" + lt("Under") + " "}<strong>{"" + lt("Connection") + ""}</strong>{"" + lt(", enter the values below. From inside Iran, use") + " "}<code>https://gate.nabuxai.ir</code>{"" + lt(". The base URL has no") + " "}<code>/v1</code>.</>,
            <>{"" + lt("Under") + " "}<strong>{"" + lt("Models") + ""}</strong>{"" + lt(", add") + " "}<code>claude-sonnet-5-5</code>, <code>claude-opus-5-5</code>{" " + lt("and") + " "}<code>claude-haiku-5-5</code>{"" + lt(", exactly as written.") + ""}</>,
            <>{"" + lt("Click") + " "}<code>Apply Changes</code>{"" + lt(", then") + " "}<code>Save &amp; Restart</code>{"" + lt(". When the app reopens, choose to continue in third-party mode on the sign-in screen.") + ""}</>,
          ]} />
          <CodeBlock code={`Inference provider : Gateway
Gateway base URL   : ${ORIGIN}
Credential kind    : Static API key
Gateway auth scheme: Bearer
API key            : ${KEY}
Models             : claude-sonnet-5-5, claude-opus-5-5, claude-haiku-5-5`} label="Claude Desktop · Configure Third-Party Inference" />
          <Callout icon="💡"><strong>{"" + lt("Why a Claude ID and not") + " "}<code>nabu-claude</code>?</strong>{" " + lt("Claude Desktop only lists a model it recognises as Claude, and it sets the context window and features from the ID. NabuGate answers each of these IDs with that model first and falls back to another Claude model, never to another vendor’s model under a Claude name.") + " "}<code>claude-fable-5-1</code>{" " + lt("works too.") + ""}</Callout>
          <H2>{"" + lt("Test the API directly") + ""}</H2>
          <p>{"" + lt("If the app does not connect, test the gateway itself with the same key:") + ""}</p>
          <CodeBlock code={`curl "${ORIGIN}/v1/messages" \\
  -H "Authorization: Bearer ${KEY}" \\
  -H "anthropic-version: 2023-06-01" \\
  -H "Content-Type: application/json" \\
  -d '{"model":"claude-sonnet-5-5","max_tokens":128,"messages":[{"role":"user","content":"Hello!"}]}'`} label="bash · zsh" />
          <H2>{"" + lt("What is different in this mode") + ""}</H2>
          <ul style={{ paddingInlineStart: 20, display: 'flex', flexDirection: 'column', gap: 8 }}>
            <li>{"" + lt("This is not a Claude.ai sign-in: Claude.ai projects, memory and history are not available.") + ""}</li>
            <li>{"" + lt("Per Anthropic’s docs, Remote Control and Anthropic-hosted cloud environments are unavailable in Gateway mode.") + ""}</li>
            <li>{"" + lt("Every message is logged in the NabuGate panel with its model and cost. Earlier turns’ thinking is not forwarded, because its signature is only valid for the model that produced it.") + ""}</li>
          </ul>
          <H2>{"" + lt("Troubleshooting and security") + ""}</H2>
          <Faq q={"" + lt("401 or 402 error?") + ""}>{"" + lt("401 means the key is wrong or revoked. 402 means the NabuGate wallet balance is too low. Check both in the panel. These errors come from NabuGate, not from an Anthropic account.") + ""}</Faq>
          <Faq q={"" + lt("The model is missing in Claude Desktop") + ""}>{"" + lt("Type the ID exactly as above. Claude Desktop does not recognise or list names like") + " "}<code>nabu-claude</code>{" " + lt("or") + " "}<code>nabu-smart</code>{"" + lt(". If your key has an allow-list, these IDs must be on it.") + ""}</Faq>
          <Faq q={"" + lt("It does not connect from Iran") + ""}>{"" + lt("Set the base URL to") + " "}<code>https://gate.nabuxai.ir</code>{"" + lt(". The same key works on both addresses.") + ""}</Faq>
          <Faq q={"" + lt("My key leaked") + ""}>{"" + lt("Revoke it in the panel and create a new one. Do not put keys in screenshots, chats or the Custom headers field.") + ""}</Faq>
          <p>{"" + lt("Official reference:") + " "}<a href="https://claude.com/docs/third-party/claude-desktop/gateway" target="_blank" rel="noreferrer">{"" + lt("Claude Desktop Gateway guide") + ""}</a>.</p>
        </section>
      )}

      {active === 'codex' && (
        <section>
          <H1>{"" + lt("Codex CLI") + ""}</H1>
          <Lead>{"" + lt("Codex uses the Responses API, which the gateway supports; you need to define a custom provider with") + " "}<code dir="ltr">wire_api = "responses"</code>.</Lead>
          <CodeBlock code={`model = "nabu-smart"
model_provider = "nabugate"

[model_providers.nabugate]
name = "NabuGate"
base_url = "${BASE}"
env_key = "OPENAI_API_KEY"
wire_api = "responses"`} label="~/.codex/config.toml" />
          <p style={{ marginTop: 12 }}>{"" + lt("Then put the key in an environment variable:") + ""}</p>
          <CodeBlock code={`export OPENAI_API_KEY="${KEY}"`} />
        </section>
      )}

      {active === 'vscode' && (
        <section>
          <H1>{"" + lt("VS Code") + ""}</H1>
          <Lead>{"" + lt("Three options: the Claude Code extension, the Codex extension, or an OpenAI-compatible extension (Cline, Roo Code, Continue).") + ""}</Lead>
          <H2>{"" + lt("Claude Code extension") + ""}</H2>
          <p>{"" + lt("It reads the same") + " "}<code dir="ltr">~/.claude/settings.json</code>{" " + lt("as in the") + " "}<button className="linklike" onClick={() => go('claude-code')}>{"" + lt("Claude Code") + ""}</button>{" " + lt("section; nothing else is needed.") + ""}</p>
          <H2>{"" + lt("Codex extension") + ""}</H2>
          <p>{"" + lt("It uses the same") + " "}<code dir="ltr">~/.codex/config.toml</code>{" " + lt("as in the") + " "}<button className="linklike" onClick={() => go('codex')}>{"" + lt("Codex") + ""}</button>{" " + lt("section.") + ""}</p>
          <H2>{"" + lt("Cline / Roo / Continue") + ""}</H2>
          <p>{"" + lt("See the") + " "}<button className="linklike" onClick={() => go('cline')}>{"" + lt("OpenAI Compatible") + ""}</button>{" " + lt("guide.") + ""}</p>
          <H2>{"" + lt("VS Code integrated terminal") + ""}</H2>
          <CodeBlock code={`{
  "terminal.integrated.env.osx": {
    "OPENAI_BASE_URL": "${BASE}",
    "OPENAI_API_KEY": "${KEY}"
  }
}`} label="settings.json" />
        </section>
      )}

      {active === 'sdk' && (
        <section>
          <H1>{"" + lt("Python & Node SDKs") + ""}</H1>
          <Lead>{"" + lt("The official OpenAI libraries work unchanged; just pass the base URL and your key.") + ""}</Lead>
          <H2>{"" + lt("Python") + ""}</H2>
          <CodeBlock code={`from openai import OpenAI

client = OpenAI(base_url="${BASE}", api_key="${KEY}")

r = client.chat.completions.create(
    model="nabu-fast",
    messages=[{"role": "user", "content": "Hello!"}],
)
print(r.choices[0].message.content)`} label="python" />
          <H2>{"" + lt("Node.js / TypeScript") + ""}</H2>
          <CodeBlock code={`import OpenAI from "openai";

const client = new OpenAI({ baseURL: "${BASE}", apiKey: "${KEY}" });

const r = await client.chat.completions.create({
  model: "nabu-fast",
  messages: [{ role: "user", content: "Hello!" }],
});
console.log(r.choices[0].message.content);`} label="node" />
          <H2>{"" + lt("Streaming") + ""}</H2>
          <CodeBlock code={`stream = client.chat.completions.create(model="nabu-fast", messages=msgs, stream=True)
for chunk in stream:
    print(chunk.choices[0].delta.content or "", end="", flush=True)`} label="python" />
          <H2>{"" + lt("Fixed-width embeddings") + ""}</H2>
          <CodeBlock code={`client.embeddings.create(model="write-embed", input=["text"], dimensions=1536)`} label="python" />
          <Callout icon="💡">{"" + lt("Dedicated SDKs are available too:") + " "}<code>@nabugate/sdk</code>{" " + lt("on npm,") + " "}<code>nabugate</code>{" " + lt("on PyPI, plus Go, Rust, Dart, and Laravel. They all take the same URL and key.") + ""}</Callout>
        </section>
      )}

      {active === 'frameworks' && (
        <section>
          <H1>{"" + lt("LangChain and AI frameworks") + ""}</H1>
          <Lead>{"" + lt("NabuGate speaks the OpenAI wire format, so any framework that can talk to OpenAI talks to it: set the base URL to") + " "}<code dir="ltr">{BASE}</code>{"" + lt(", use your key, and put an alias in the model name. Chat, streaming, tool calling (streamed too), structured output, agents and embeddings were tested with each library below.") + ""}</Lead>
          <H2>{"" + lt("LangChain (Python) and LangGraph") + ""}</H2>
          <CodeBlock code={`from langchain_openai import ChatOpenAI, OpenAIEmbeddings

llm = ChatOpenAI(base_url="${BASE}", api_key="${KEY}", model="nabu-smart")
print(llm.invoke("Hello!").content)

# Tools, structured output and agents work as with OpenAI
llm_with_tools = llm.bind_tools([get_weather])
person = llm.with_structured_output(Person).invoke("…")

# Embeddings: send text, not token ids
emb = OpenAIEmbeddings(base_url="${BASE}", api_key="${KEY}",
                       model="nabu-embed", check_embedding_ctx_length=False)`} label="python" />
          <H2>{"" + lt("LangChain.js") + ""}</H2>
          <CodeBlock code={`import { ChatOpenAI } from "@langchain/openai";

const llm = new ChatOpenAI({
  model: "nabu-smart",
  apiKey: "${KEY}",
  configuration: { baseURL: "${BASE}" },
});
const r = await llm.invoke("Hello!");`} label="node" />
          <H2>{"" + lt("OpenAI Agents SDK") + ""}</H2>
          <CodeBlock code={`from openai import AsyncOpenAI
from agents import Agent, Runner, OpenAIChatCompletionsModel, set_tracing_disabled

set_tracing_disabled(True)  # traces go to OpenAI otherwise
client = AsyncOpenAI(base_url="${BASE}", api_key="${KEY}")
agent = Agent(
    name="assistant",
    instructions="You are helpful.",
    model=OpenAIChatCompletionsModel(model="nabu-smart", openai_client=client),
    tools=[get_weather],
)
result = await Runner.run(agent, "Weather in Tehran?")`} label="python" />
          <H2>{"" + lt("Vercel AI SDK") + ""}</H2>
          <CodeBlock code={`import { createOpenAICompatible } from "@ai-sdk/openai-compatible";
import { streamText } from "ai";

const nabu = createOpenAICompatible({
  name: "nabugate",
  baseURL: "${BASE}",
  apiKey: "${KEY}",
  includeUsage: true,
});

const result = streamText({ model: nabu("nabu-smart"), prompt: "Hello!", tools: { weather } });`} label="node" />
          <H2>{"" + lt("Pydantic AI, LiteLLM, CrewAI, LlamaIndex") + ""}</H2>
          <CodeBlock code={`# Pydantic AI
from pydantic_ai import Agent
from pydantic_ai.models.openai import OpenAIChatModel
from pydantic_ai.providers.openai import OpenAIProvider
agent = Agent(OpenAIChatModel("nabu-smart",
    provider=OpenAIProvider(base_url="${BASE}", api_key="${KEY}")))

# LiteLLM (and CrewAI, which uses it)
import litellm
litellm.completion(model="openai/nabu-smart", api_base="${BASE}",
                   api_key="${KEY}", messages=[{"role": "user", "content": "Hi"}])

# LlamaIndex
from llama_index.llms.openai_like import OpenAILike
llm = OpenAILike(model="nabu-smart", api_base="${BASE}", api_key="${KEY}",
                 is_chat_model=True, is_function_calling_model=True)`} label="python" />
          <H2>{"" + lt("No-code tools: n8n, Dify, Flowise") + ""}</H2>
          <p>{"" + lt("Choose the OpenAI (or “OpenAI-compatible”) credential, set the base URL to") + " "}<code dir="ltr">{BASE}</code>{"" + lt(", paste your key, and type the alias as the model name.") + ""}</p>
          <H2>{"" + lt("Good to know") + ""}</H2>
          <ul style={{ paddingInlineStart: 20, display: 'flex', flexDirection: 'column', gap: 8 }}>
            <li><strong>{"" + lt("Tools, agents and images") + ""}</strong>{" " + lt("work on every chat alias, the") + " "}<code>nabu-claude*</code>{" " + lt("ones included: the gateway translates OpenAI tools, tool results and images to Claude’s format and back. The current Claude models choose for themselves whether to call a tool, so") + " "}<code>tool_choice: "required"</code>{" " + lt("is treated as") + " "}<code>"auto"</code>{" " + lt("there; ask for the tool in the prompt.") + ""}</li>
            <li><strong>{"" + lt("Embeddings in LangChain:") + ""}</strong>{" " + lt("set") + " "}<code>check_embedding_ctx_length=False</code>{"" + lt(". Otherwise LangChain sends token ids, which are only valid for one vendor’s tokenizer, and the gateway refuses them with the") + " "}<code>tokenized_input</code>{" " + lt("error.") + ""}</li>
            <li><strong>{"" + lt("OpenAI Agents SDK:") + ""}</strong>{" " + lt("use") + " "}<code>OpenAIChatCompletionsModel</code>{" " + lt("as above. Its default, the Responses API, is passed through as-is and needs a model whose vendor supports") + " "}<code dir="ltr">/v1/responses</code>.</li>
            <li><strong>{"" + lt("Flows") + ""}</strong>{" " + lt("(several agents in a chain) answer in one piece, not as a stream.") + ""}</li>
            <li>{"" + lt("Every call is metered against your balance exactly as a direct call is; a call made with your own vendor key (") + ""}<code dir="ltr">X-Nabu-Key-&lt;provider&gt;</code>{"" + lt(") costs nothing.") + ""}</li>
          </ul>
        </section>
      )}

      {active === 'curl' && (
        <section>
          <H1>{"" + lt("cURL") + ""}</H1>
          <Lead>{"" + lt("Quick tests from the terminal. Copy any example and substitute your own key.") + ""}</Lead>
          <H2>{"" + lt("Chat") + ""}</H2>
          <CodeBlock code={`curl ${BASE}/chat/completions \\
  -H "Authorization: Bearer ${KEY}" \\
  -H "Content-Type: application/json" \\
  -d '{"model":"nabu-fast","messages":[{"role":"user","content":"Hi, who are you?"}]}'`} />
          <H2>{"" + lt("List models") + ""}</H2>
          <CodeBlock code={`curl ${BASE}/models -H "Authorization: Bearer ${KEY}"`} />
          <H2>{"" + lt("Usage for this key") + ""}</H2>
          <CodeBlock code={`curl ${BASE}/usage -H "Authorization: Bearer ${KEY}"`} />
          <H2>{"" + lt("Read your balance from the response headers") + ""}</H2>
          <CodeBlock code={`curl -si ${BASE}/chat/completions -H "Authorization: Bearer ${KEY}" \\
  -H "Content-Type: application/json" -d '{"model":"nabu-fast","messages":[{"role":"user","content":"hi"}]}' \\
  | grep -i x-nabu-balance`} />
        </section>
      )}

      {active === 'live-voice' && (
        <section>
          <H1>{"" + lt("Live voice") + ""}</H1>
          <Lead>{"" + lt("A duplex call is signalled here and billed by the minute. With the relay off, the audio still goes to the vendor. With the relay on, the browser talks only to this gateway.") + ""}</Lead>
          <H2>GPT-Live</H2>
          <p><code>POST /v1/live/sessions</code>{" " + lt("with") + " "}<code>model: &quot;nabu-live&quot;</code>{" " + lt("and the browser’s SDP offer.") + " "}<code>session.tools</code>{" " + lt("is forwarded unchanged. Report time with") + " "}<code>POST /v1/live/sessions/&#123;id&#125;/usage</code>{" " + lt("and") + " "}<code>&#123;&quot;seconds&quot;: 90, &quot;final&quot;: true&#125;</code>{"" + lt(". Seconds are a cumulative snapshot. The first minute is prepaid. The charge shows up on") + " "}<code>GET /v1/usage</code>.</p>
          <H2>{"" + lt("Gemini Live") + ""}</H2>
          <p><code>POST /v1/live/gemini/token</code>{" " + lt("takes the same bearer key as every other route, so the rate limit and the balance check apply. The body is") + " "}<code>&#123;&quot;setup&quot;: &#123;…&#125;&#125;</code>. <code>setup.tools[].functionDeclarations</code>{" " + lt("is locked into the ephemeral token. The reply is") + " "}<code>token</code>, <code>expireTime</code>, <code>url</code>{" " + lt("and") + " "}<code>session_id</code>{"" + lt(". Bill that id with the usage route above.") + ""}</p>
          <CodeBlock code={`curl -X POST ${BASE}/live/gemini/token \\
  -H "Authorization: Bearer ${KEY}" \\
  -H "Content-Type: application/json" \\
  -d '{"setup":{"model":"models/gemini-2.5-flash-native-audio-preview-12-2025","generationConfig":{"responseModalities":["AUDIO"]},"tools":[{"functionDeclarations":[{"name":"search_products","description":"Find products","parameters":{"type":"object","properties":{"q":{"type":"string"}}}}]}]}}'`} />
          <H2>{"" + lt("Relay") + ""}</H2>
          <p>{"" + lt("Set") + " "}<code>live_relay.enabled</code>{" " + lt("in the gateway config. The Gemini reply’s") + " "}<code>url</code>{" " + lt("is then") + " "}<code>wss://&lt;this host&gt;/v1/live/ws?ticket=…</code>. <code>POST /v1/live/ws/session</code>{" " + lt("with") + " "}<code>&#123;&quot;provider&quot;:&quot;openai&quot;,&quot;model&quot;:&quot;nabu-live&quot;&#125;</code>{" " + lt("does the same for OpenAI Realtime. Tool-call frames pass through unchanged. One call is capped at") + " "}<code>max_minutes</code>{" " + lt("(30) and a key at") + " "}<code>max_sessions_per_key</code>{" " + lt("(10). The relay needs") + " "}<code>GEMINI_API_KEY</code>{" " + lt("and") + " "}<code>OPENAI_API_KEY</code>{" " + lt("on the gateway, and it stays off until an operator turns it on.") + ""}</p>
        </section>
      )}

      {active === 'api-reference' && (
        <section>
          <H1>{"" + lt("API reference") + ""}</H1>
          <Lead>{"" + lt("Every endpoint follows the OpenAI standard. The request body reaches the provider untouched; only") + " "}<code>model</code>{" " + lt("and the stream flags are rewritten. So") + " "}<code>tools</code>, <code>response_format</code>, <code>seed</code>, <code>top_p</code>{"" + lt(", and the rest all work.") + ""}</Lead>
          <div className="stagger">
            {[
              ['POST', '/v1/chat/completions', 'Chat and vision, with full streaming and tool calling.'],
              ['POST', '/v1/responses', 'The Responses API, for Codex and clients that expect this shape.'],
              ['POST', '/v1/embeddings', 'Vectors for RAG. The dimensions parameter is passed through to the provider.'],
              ['POST', '/v1/images/generations', 'Image generation; with the photo alias, a stock image search.'],
              ['POST', '/v1/audio/speech', 'Text to speech.'],
              ['POST', '/v1/audio/transcriptions', 'Speech to text.'],
              ['POST', '/v1/live/sessions', 'Open a GPT-Live WebRTC session. The alias is nabu-live. session.tools is forwarded.'],
              ['POST', '/v1/live/sessions/{id}/usage', 'Report cumulative seconds for a live session. The key is billed in GET /v1/usage.'],
              ['POST', '/v1/live/gemini/token', 'Mint a Gemini Live ephemeral token with the gateway key. Returns token, expiry, websocket URL and session_id.'],
              ['POST', '/v1/live/ws/session', 'When the live relay is enabled, a ticket for an OpenAI Realtime or Gemini Live websocket on this host.'],
              ['GET', '/v1/live/ws', 'The relay socket. Upgrade with the ticket from the call above. Frames, including tool calls, are copied through.'],
              ['GET', '/v1/models', 'Live list of aliases, agents, flows, and direct models.'],
              ['GET', '/v1/agents', 'Sub-agents with their models and tools.'],
              ['GET', '/v1/usage', 'Usage for this key: tokens and cost, broken down by model.'],
              ['GET', '/v1/photos/search', 'Stock photo search, without generating an image.'],
              ['GET', '/v1/health', 'Gateway health.'],
            ].map(([m, p, d]) => (
              <div key={p} className="card card-flat" style={{ padding: '14px 18px', marginBottom: 10, display: 'flex', gap: 14, alignItems: 'flex-start', flexWrap: 'wrap' }}>
                <span className={'badge ' + (m === 'GET' ? 'badge-info' : 'badge-ok')} style={{ fontFamily: 'var(--ng-mono)' }}>{m}</span>
                <code style={{ fontSize: 14, fontWeight: 700, minWidth: 220 }} dir="ltr">{p}</code>
                <span style={{ color: 'var(--ng-muted)', fontSize: 13, flex: 1 }}>{d}</span>
              </div>
            ))}
          </div>
          <H2>{"" + lt("Response headers") + ""}</H2>
          <ul style={{ paddingInlineStart: 20 }}>
            <li><code>X-Nabu-Balance-USD</code>{"" + lt(": your balance after this request.") + ""}</li>
            <li><code>X-Nabu-Balance-Warning: low</code>{"" + lt(": your balance is below $1.") + ""}</li>
            <li><code>X-Nabu-Agent</code>{"" + lt(": the sub-agent’s name, when the model was a sub-agent.") + ""}</li>
          </ul>
        </section>
      )}

      {active === 'errors' && (
        <section>
          <H1>{"" + lt("Errors & troubleshooting") + ""}</H1>
          <Lead>{"" + lt("Every error is logged in “Recent requests” along with its reason; start there.") + ""}</Lead>
          {[
            ['401 Unauthorized', 'The key is wrong, deleted, or disabled, or the request has no Authorization: Bearer header. Claude Code needs both ANTHROPIC_API_KEY and ANTHROPIC_AUTH_TOKEN.'],
            ['402 Payment Required', 'The balance of the account that owns the key is zero. Top up from “Plans & top-up”; you don’t need a new key.'],
            ['403 Forbidden', 'The key isn’t allowed from this origin, or the model isn’t on the key’s allow-list. Check the origin and access settings in “API keys”.'],
            ['404 model not found', 'The model name isn’t one of the names returned by GET /v1/models. Check that it’s lowercase and includes the provider prefix (openai/…).'],
            ['429 Too Many Requests', 'You’ve hit the key’s rate limit. For high-volume apps, create a separate key with a higher limit.'],
            ['502 all targets failed', 'Every provider in the alias chain failed. This is usually temporary; retry in a few seconds or try a different direct model.'],
            ['Empty response', 'If a stream closes without any content, the gateway moves on to the next target on its own. If the response is still empty, try a direct model with the same message and let support know.'],
            ['Vector width changed', 'An embedding alias with fallback passes through models of different widths. For a stored index, use an alias without fallback (write-embed) and a fixed dimensions value.'],
          ].map(([t, d]) => (
            <details key={t} className="faq"><summary dir="auto"><code dir="ltr">{t}</code></summary><div className="faq-body">{d}</div></details>
          ))}
          <H2>{"" + lt("Payment problem?") + ""}</H2>
          <p>{"" + lt("It has its own section:") + " "}<button className="linklike" onClick={() => go('payment-issues')}>{"" + lt("Payment issues") + ""}</button>.</p>
        </section>
      )}

      {active === 'keys' && (
        <section>
          <H1>{"" + lt("Keys & security") + ""}</H1>
          <Lead>{"" + lt("One key per app. Usage is recorded separately, access is restricted separately, and a leaked key doesn’t compromise the others.") + ""}</Lead>
          <H2>{"" + lt("What you can set on each key") + ""}</H2>
          <ul style={{ paddingInlineStart: 20, display: 'flex', flexDirection: 'column', gap: 8 }}>
            <li><strong>{"" + lt("Model allow-list") + ""}</strong>{" " + lt("with globs, for example") + " "}<code dir="ltr">nabu-*</code>{" " + lt("or") + " "}<code dir="ltr">cine-*</code>.</li>
            <li><strong>{"" + lt("Allowed origin") + ""}</strong>{" " + lt("(Origin/Referer) for keys used from a browser.") + ""}</li>
            <li><strong>{"" + lt("Allowed provider") + ""}</strong>{"" + lt(", if you want an app to go through a single vendor only.") + ""}</li>
            <li><strong>{"" + lt("Rate limit") + ""}</strong>{" " + lt("in requests per minute.") + ""}</li>
          </ul>
          <H2>{"" + lt("Good to know") + ""}</H2>
          <Callout icon="🔒">{"" + lt("The full key is shown only once, when it’s created, and only its hash is stored. If you lose it, create a new key and delete the old one.") + ""}</Callout>
          <Callout kind="warn" icon="⚠️">{"" + lt("Don’t put a key in frontend code unless it has a restricted origin and a small allow-list. On servers, use an environment variable.") + ""}</Callout>
        </section>
      )}

      {active === 'gateway-setup' && (
        <section>
          <H1>{"" + lt("Payment gateway setup (for deployment admins)") + ""}</H1>
          <Lead>{"" + lt("NabuGate never talks to a bank directly. Payments go through") + " "}<strong>{"" + lt("NabuPay") + ""}</strong>{"" + lt(", the payment bridge provided by NabuDesk. The gateways (Zarinpal, Aqaye Pardakht, Larapay, Stripe, PayPal, Polar, NowPayments) are configured there, and this service holds no merchant keys.") + ""}</Lead>
          <H2>{"" + lt("Environment variables") + ""}</H2>
          <CodeBlock code={`NABUPAY_URL=https://desk.nabuxai.com   # payment bridge URL
NABUPAY_SECRET=...                      # shared secret; requests are signed with HMAC-SHA256
NABUPAY_APP_ID=gate                     # this service's ID at the bridge (default: gate)
NABUPAY_GATEWAY=zarinpal                # default gateway (the bridge's slug)
NABU_PUBLIC_URL=https://gate.example.com # fallback when the proxy sends no X-Forwarded-Host`} label=".env" />
          <p style={{ marginTop: 12 }}>{"" + lt("If") + " "}<code>NABUPAY_URL</code>{" " + lt("or") + " "}<code>NABUPAY_SECRET</code>{" " + lt("is empty, the gateway still starts, but the console reports that top-ups are unavailable and") + " "}<code>/api/status</code>{" " + lt("returns") + " "}<code dir="ltr">payments_enabled: false</code>{"" + lt(". The startup log states this explicitly.") + ""}</p>
          <H2>{"" + lt("Payment flow") + ""}</H2>
          <Steps items={[
            <><code dir="ltr">POST /api/me/recharge</code>{" " + lt("creates an invoice through the bridge’s") + " "}<code dir="ltr">/api/v1/pay/checkout</code>{"" + lt(", records it as pending against the account") + " "}<em>{"" + lt("before") + ""}</em>{" " + lt("the user leaves, and returns") + " "}<code>checkout_url</code>.</>,
            <>{"" + lt("The user goes to the bank and returns to") + " "}<code dir="ltr">{'{public base}'}/panel/account</code>{" " + lt("— the host they started on.") + ""}</>,
            <>{"" + lt("The console calls") + " "}<code dir="ltr">POST /api/me/payments/settle</code>{"" + lt(". The server checks only") + " "}<em>{"" + lt("this account’s") + ""}</em>{" " + lt("pending invoices with the bridge (") + ""}<code dir="ltr">/api/v1/pay/verify/{'{invoice}'}</code>{"" + lt(") and credits each one that is") + " "}<code>paid</code>{" " + lt("exactly once. Nothing is read from the return query string.") + ""}</>,
          ]} />
          <H2>{"" + lt("Troubleshooting from the logs") + ""}</H2>
          <ul style={{ paddingInlineStart: 20, display: 'flex', flexDirection: 'column', gap: 8 }}>
            <li><code>payment bridge refused the request (401)</code>{"" + lt(": the secret or app ID doesn’t match the bridge, or the server clock is too far off (signatures include a timestamp).") + ""}</li>
            <li><code>payment bridge refused the request (422)</code>{"" + lt(": the bank gateway itself rejected the invoice; the bridge’s message follows on the same line.") + ""}</li>
            <li><code>could not confirm a payment</code>{"" + lt(": the bridge didn’t respond for a moment. The invoice stays pending and is checked again the next time the page is opened; the payment isn’t lost.") + ""}</li>
            <li><code>wallet credited</code>{"" + lt(": the credit was added, with the invoice number and the new balance.") + ""}</li>
          </ul>
          <Callout kind="warn" icon="⚠️">
            <strong>{"" + lt("Wrong return URL:") + ""}</strong>{" " + lt("a proxy must send") + " "}<code>X-Forwarded-Host</code>{" " + lt("and") + " "}<code>X-Forwarded-Proto</code>{"" + lt(". The return URL follows those, so the Iran mirror (") + ""}<code dir="ltr">gate.nabuxai.ir</code>{"" + lt(") sends the payer back to the mirror even when") + " "}<code>NABU_PUBLIC_URL</code>{" " + lt("names the canonical host. A forwarded host that matches neither the pin nor those public names is ignored. If the proxy sends no forwarded host, set") + " "}<code>NABU_PUBLIC_URL</code>{" " + lt("or the URL is built from") + " "}<code>Host</code>{"" + lt(", which may be internal.") + ""}</Callout>
          <Callout icon="💡">{"" + lt("Manual top-ups from the admin console (“Users” → top-up) need no gateway and are recorded as") + " "}<code>admin-recharge</code>.</Callout>
          <p>{"" + lt("A fuller guide lives in the repo:") + " "}<code dir="ltr">docs/payments.md</code>.</p>
        </section>
      )}
    </>
  );
}

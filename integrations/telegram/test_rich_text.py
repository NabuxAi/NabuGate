import unittest
from unittest.mock import Mock,patch
from html.parser import HTMLParser
from rich_text import rich_and_legacy,bounded_text,visible_rich
from telegram_bot import ApiError,message_prompt
from public_queue import LocalGateway,PublicQueuedBot

class Collector(HTMLParser):
    def __init__(self):
        super().__init__();self.text="";self.tags=[]
    def handle_data(self,d):self.text+=d
    def handle_starttag(self,t,a):self.tags.append(t)

class NativeRich(unittest.TestCase):
    def test_farsi_bold_heading_list_table_and_code(self):
        text="# عنوان\n\n۱. **نکته مهم**: متن\n۲. *ادامه*\n\n| نام | مقدار |\n| --- | --- |\n| الف | 2 |\n\n```python\nprint('<hello>')\n```"
        rich,parts=rich_and_legacy(text)
        self.assertTrue(rich["is_rtl"])
        for tag in ("<h1>","<b>نکته مهم</b>","<ol>","<table>","<pre><code"):
            self.assertIn(tag,rich["html"])
        self.assertIn("&lt;hello&gt;",rich["html"])
        self.assertIn("<b>نکته مهم</b>",parts[0])
    def test_untrusted_markup_has_no_media_or_hidden_actions(self):
        text='**bold** <img src="https://example.test/a"> ![image](https://example.test/b) [link](tg://user?id=1)\n<script>alert(1)</script>'
        rich,parts=rich_and_legacy(text)
        for body in [rich["html"],*parts]:
            self.assertNotIn("<img",body);self.assertNotIn("<script",body)
            self.assertNotIn("<a ",body)
            self.assertIn("&lt;img",body)
        self.assertTrue(rich["skip_entity_detection"])
    def test_long_reply_no_silent_truncation_and_legacy_utf16(self):
        text="\n".join("**row "+str(i)+"** "+"🙂"*450 for i in range(15))+"\nFINAL"
        rich,parts=rich_and_legacy(text)
        self.assertIn("FINAL",rich["html"])
        self.assertGreater(len(parts),1)
        for p in parts:
            collector=Collector();collector.feed(p)
            self.assertLessEqual(len(collector.text.encode("utf-16-le"))//2,4096)
        self.assertIn("FINAL",parts[-1])
    def test_limit_is_explicit(self):
        self.assertIn("Output limit reached",bounded_text("x"*30000))
    def test_native_reply_and_definitive_fallback(self):
        tg=Mock();bot=PublicQueuedBot(tg,Mock(),"NabuGateBot",999,False)
        target={"kind":"message","chat":123,"id":99}
        bot.rich_reply(target,"**bold**")
        self.assertEqual(tg.call.call_args.args[0],"sendRichMessage")
        self.assertEqual(tg.call.call_args.args[1]["rich_message"]["html"],"<p><b>bold</b></p>")
        tg.reset_mock();tg.call.side_effect=[ApiError("HTTP 400"),{"message_id":100}]
        bot.rich_reply(target,"**bold**")
        self.assertEqual(tg.call.call_args.args[0],"sendMessage")
        self.assertEqual(tg.call.call_args.args[1]["parse_mode"],"HTML")
        self.assertEqual(tg.call.call_args.args[1]["text"],"<b>bold</b>")
    def test_ambiguous_send_not_retried(self):
        tg=Mock();tg.call.side_effect=ApiError("API unavailable")
        bot=PublicQueuedBot(tg,Mock(),"NabuGateBot",999,False)
        with self.assertRaises(ApiError):bot.rich_reply({"kind":"message","chat":123,"id":99},"answer")
        tg.call.assert_called_once()
    def test_rich_quote_only_visible_fields(self):
        obj={"blocks":[{"type":"paragraph","text":["visible ",{"type":"bold","text":"answer"}]},{"type":"photo","photo":{"file_id":"DO_NOT_LEAK"},"caption":{"text":"caption"}}]}
        self.assertEqual(visible_rich(obj),"visible answer\ncaption")
        m={"text":"@NabuGateBot summarize","from":{"id":123},"chat":{"id":456,"type":"private"},
           "reply_to_message":{"via_bot":{"id":999},"rich_message":obj}}
        p=message_prompt(m,"NabuGateBot",True,999)
        self.assertIn("visible answer",p);self.assertNotIn("DO_NOT_LEAK",p)
    def test_token_budget_and_output_length(self):
        with patch("public_queue.http_json",return_value={"done":True,"done_reason":"stop","message":{"content":"x"*5000}}) as req:
            self.assertEqual(len(LocalGateway().answer("test",60)),5000)
            self.assertEqual(req.call_args.args[1]["options"]["num_predict"],1536)
            self.assertEqual(req.call_args.args[1]["options"]["num_ctx"],4096)
            LocalGateway().answer("test",4.5)
            self.assertEqual(req.call_args.args[1]["options"]["num_predict"],384)

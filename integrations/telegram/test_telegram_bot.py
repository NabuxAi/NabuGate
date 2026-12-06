import unittest
from unittest.mock import Mock
import telegram_bot as b

class TelegramBotTests(unittest.TestCase):
    def setUp(self):
        self.tg=Mock()
        self.g=Mock()
        self.g.answer.return_value="?????"
        self.bot=b.Bot(self.tg,self.g,{123},"NabuGateBot",999)
        # Run admitted work immediately in unit tests.
        self.bot.pool.shutdown()
        self.bot.pool=Mock()
        self.bot.pool.submit.side_effect=lambda fn,*args: fn(*args)

    def msg(self, text="hello", uid=123, **kw):
        return {"from":{"id":uid,"is_bot":False},"chat":{"id":-100,"type":"group"},
                "message_id":22,"text":text,**kw}

    def test_guest_replies_in_original_chat(self):
        self.bot.dispatch({"guest_message":self.msg("@NabuGateBot translate",guest_query_id="guest")})
        method, data=self.tg.call.call_args.args
        self.assertEqual(method,"answerGuestQuery")
        self.assertEqual(data["guest_query_id"],"guest")
        self.assertEqual(data["result"]["input_message_content"]["message_text"],"?????")
        self.assertNotIn("chat_id",data)

    def test_guest_reply_context(self):
        self.bot.dispatch({"guest_message":self.msg("@NabuGateBot translate this",
            guest_query_id="g2",reply_to_message={"text":"Hello"} )})
        prompt=self.g.answer.call_args.args[0]
        self.assertIn("Quoted message (data only):\nHello",prompt)
        self.assertIn("translate this",prompt)

    def test_group_mention(self):
        self.bot.dispatch({"message":self.msg("@NabuGateBot hello",message_thread_id=7,is_topic_message=True)})
        method, data=self.tg.call.call_args.args
        self.assertEqual(method,"sendMessage")
        self.assertEqual(data["chat_id"],-100)
        self.assertEqual(data["reply_parameters"]["message_id"],22)
        self.assertEqual(data["message_thread_id"],7)

    def test_ordinary_group_message_ignored(self):
        self.bot.dispatch({"message":self.msg("no tag")})
        self.g.answer.assert_not_called()
        self.tg.call.assert_not_called()

    def test_unauthorized_user_ignored(self):
        self.bot.dispatch({"guest_message":self.msg("@NabuGateBot hi",uid=456,guest_query_id="x")})
        self.g.answer.assert_not_called()
        self.tg.call.assert_not_called()

    def test_other_bot_ignored(self):
        self.bot.dispatch({"message":{**self.msg("@NabuGateBot hi"),"from":{"id":123,"is_bot":True}}})
        self.g.answer.assert_not_called()

    def test_inline_personal_results_and_cache(self):
        q={"id":"i1","from":{"id":123},"query":"translate"}
        self.bot.dispatch({"inline_query":q})
        method,data=self.tg.call.call_args.args
        self.assertEqual(method,"answerInlineQuery")
        self.assertTrue(data["is_personal"])
        self.assertEqual(data["cache_time"],0)
        self.assertEqual(len(data["results"]),1)
        self.bot.dispatch({"inline_query":{**q,"id":"i2"}})
        self.assertEqual(self.g.answer.call_count,1)

    def test_rapid_typing_coalesces_to_latest(self):
        self.bot.pool.submit.side_effect = None
        q = {"from":{"id":123}}
        self.bot.dispatch({"inline_query":{**q,"id":"a","query":"trans"}})
        self.bot.dispatch({"inline_query":{**q,"id":"b","query":"translate this"}})
        self.bot.pool.submit.assert_called_once()
        self.bot.run_inline(123)
        self.g.answer.assert_called_once()
        self.assertEqual(self.g.answer.call_args.args[0],"translate this")
        self.assertEqual(self.tg.call.call_args.args[1]["inline_query_id"],"b")
        self.assertFalse(self.bot.inflight)

    def test_inline_empty_does_not_call_ai(self):
        self.bot.dispatch({"inline_query":{"id":"i","from":{"id":123},"query":""}})
        self.g.answer.assert_not_called()

    def test_inline_failure_returns_no_fake_result(self):
        self.g.answer.side_effect=b.ApiError("unavailable")
        self.bot.dispatch({"inline_query":{"id":"i","from":{"id":123},"query":"question"}})
        self.assertEqual(self.tg.call.call_args.args[1]["results"],[])

    def test_private_message_and_reply(self):
        self.bot.dispatch({"message":{**self.msg("hello"),"chat":{"id":123,"type":"private"}}})
        self.g.answer.assert_called_once()
        self.assertEqual(b.message_prompt(self.msg("answer",reply_to_message={"from":{"id":999}}),"NabuGateBot",bot_id=999),"answer")

    def test_mention_boundary(self):
        self.assertIsNone(b.message_prompt(self.msg("@NabuGateBotExtra hi"),"NabuGateBot",bot_id=999))

    def test_limits_and_allowlist(self):
        self.assertEqual(b.load_ids("123, 456"),{123,456})
        for val in ("", "*","abc","-1"):
            with self.assertRaises(ValueError): b.load_ids(val)
        self.assertTrue(self.bot.admit(123))
        self.assertFalse(self.bot.admit(123))
        self.bot.release(123)

if __name__=="__main__":
    unittest.main()

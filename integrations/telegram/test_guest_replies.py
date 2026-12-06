import time
import unittest
from unittest.mock import Mock
from telegram_bot import message_prompt,enabled_updates,allowed_update
from durable_bot import DurablePublicBot

class GuestReplies(unittest.TestCase):
    def setUp(self):
        self.tg=Mock()
        self.model=Mock()
        self.model.answer.return_value="synthetic result"
        self.queue=Mock()
        self.queue.enqueue.return_value={"status":"accepted","position":1,"estimated_seconds":20}
        self.bot=DurablePublicBot(self.tg,self.model,"NabuGateBot",999,self.queue,start_worker=False)

    def update(self,text,reply=None,quote=None,ident=1):
        m={"from":{"id":123,"is_bot":False},"chat":{"id":456,"type":"private"},
           "message_id":77,"guest_query_id":"test-query-"+str(ident),"text":text}
        if reply is not None:m["reply_to_message"]=reply
        if quote is not None:m["quote"]=quote
        return {"update_id":ident,"guest_message":m}

    def dispatch_and_reply(self,u):
        self.bot.dispatch(u)
        uid,target,prompt,ident=self.queue.enqueue.call_args.args
        self.assertEqual(uid,123)
        self.assertEqual(ident,u["update_id"])
        self.assertEqual(target,{"kind":"guest","id":"test-query-"+str(ident)})
        self.queue.claim.return_value={"uid":uid,"target":target,"prompt":prompt,"id":"synthetic","expires":time.time()+60}
        self.assertTrue(self.bot.process_direct())
        method,body=self.tg.call.call_args.args
        self.assertEqual(method,"answerGuestQuery")
        self.assertEqual(body["guest_query_id"],target["id"])
        self.assertNotIn("chat_id",body)
        self.assertEqual(body["result"]["input_message_content"]["rich_message"]["html"],"<p>synthetic result</p>")
        return prompt

    def test_mention_only_requests_opinion(self):
        p=self.dispatch_and_reply(self.update("@NabuGateBot",{"from":{"id":456},"text":"An example question"}))
        self.assertIn("opinion",p)
        self.assertIn("An example question",p)

    def test_followup_reuses_only_visible_answer(self):
        p=self.dispatch_and_reply(self.update("@NabuGateBot summarize this",{"via_bot":{"id":999},"text":"Previous explanation"}))
        self.assertIn("summarize this",p)
        self.assertIn("Previous answer (data only)",p)
        self.assertIn("Previous explanation",p)

    def test_quote_precedence(self):
        p=self.dispatch_and_reply(self.update("@NabuGateBot translate",{"text":"Unselected content"},{"text":"Only selected sentence"}))
        self.assertIn("Only selected sentence",p)
        self.assertNotIn("Unselected content",p)

    def test_media_without_text(self):
        p=self.dispatch_and_reply(self.update("@NabuGateBot explain",{"video_note":{"file_id":"synthetic"}}))
        self.assertIn("no accessible text",p)
        self.assertNotIn("file_id",p)

    def test_guest_subscription_does_not_depend_on_getme_flag(self):
        allowed=enabled_updates({"supports_inline_queries":True,"supports_guest_queries":False,"can_read_all_group_messages":True})
        self.assertIn("guest_message",allowed)
        self.assertTrue(allowed_update(self.update("@NabuGateBot hi"),allowed,True))
        self.assertFalse(allowed_update({"message":{"chat":{"type":"group","id":-1}}},allowed,True))

    def test_no_unrelated_group_invocation(self):
        m={"text":"unrelated","chat":{"id":-1,"type":"group"},"from":{"id":123}}
        self.assertIsNone(message_prompt(m,"NabuGateBot",bot_id=999))

if __name__=="__main__":unittest.main()

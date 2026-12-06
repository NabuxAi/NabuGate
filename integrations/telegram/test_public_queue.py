import unittest
import time
from unittest.mock import Mock, patch
from public_queue import PublicQueuedBot, LocalGateway, MAX_WAITING

class PublicQueueTests(unittest.TestCase):
    def setUp(self):
        self.tg = Mock()
        self.model = Mock()
        self.model.answer.return_value = "answer"
        self.bot = PublicQueuedBot(self.tg, self.model, "ExampleBot", 999, False)
    def msg(self, uid, mid, text="@ExampleBot hello"):
        return {"message":{"from":{"id":uid},"chat":{"id":-100,"type":"group"},"message_id":mid,"text":text}}
    def test_public_fifo(self):
        for i in range(1,4):
            self.bot.dispatch(self.msg(i,i))
        self.model.answer.assert_not_called()
        for i in range(1,4):
            self.assertTrue(self.bot.process_one(False))
            self.assertEqual(self.tg.call.call_args.args[1]["reply_parameters"]["message_id"],i)
        self.assertFalse(self.bot.process_one(False))
    def test_capacity_and_one_request_per_user(self):
        for i in range(1,MAX_WAITING+5):
            self.bot.dispatch(self.msg(i,i))
        self.assertEqual(len(self.bot.direct),MAX_WAITING)
        self.bot.dispatch(self.msg(1,100))
        self.assertEqual(len(self.bot.direct),MAX_WAITING)
    def test_ignores_uninvoked_and_bot(self):
        self.bot.dispatch(self.msg(1,1,"hello"))
        x=self.msg(2,2); x["message"]["from"]["is_bot"]=True
        self.bot.dispatch(x)
        self.assertFalse(self.bot.direct)
    def test_guest_isolated_destination(self):
        m=self.msg(7,2)["message"]
        m["guest_query_id"]="g"
        self.bot.dispatch({"guest_message":m})
        self.bot.process_one(False)
        method, data=self.tg.call.call_args.args
        self.assertEqual(method,"answerGuestQuery")
        self.assertEqual(data["guest_query_id"],"g")
        self.assertNotIn("chat_id",data)
    def test_inline_coalescing_and_personal_result(self):
        for n,q in enumerate(("hi","hello")):
            self.bot.dispatch({"inline_query":{"from":{"id":1},"id":str(n),"query":q}})
        self.assertEqual(len(self.bot.inline),1)
        uid,target,prompt,received,key=self.bot.inline[1]
        self.bot.inline[1]=(uid,target,prompt,received-1,key)
        self.bot.process_one(False)
        self.model.answer.assert_called_once()
        self.assertEqual(self.model.answer.call_args.args[0],"hello")
        self.assertTrue(self.tg.call.call_args.args[1]["is_personal"])
    def test_expired_no_inference(self):
        self.bot.dispatch(self.msg(1,1))
        u,t,p,ts,k=self.bot.direct.popleft()
        self.bot.direct.append((u,t,p,ts-200,k))
        self.bot.process_one(False)
        self.model.answer.assert_not_called()
    def test_local_only(self):
        with patch("public_queue.http_json", return_value={"done":True,"message":{"content":"ok"}}) as req:
            self.assertEqual(LocalGateway().answer("hi",5),"ok")
            url, body, headers, timeout=req.call_args.args
            self.assertEqual(url,"http://127.0.0.1:18434/api/chat")
            self.assertEqual(body["model"],"qwen3.5:4b")
            self.assertEqual(headers,{})
            self.assertFalse(body["think"])
if __name__=="__main__": unittest.main()

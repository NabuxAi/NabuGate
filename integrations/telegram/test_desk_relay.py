import unittest
from unittest.mock import Mock
import time
from durable_bot import DurablePublicBot

class DeskQueue(unittest.TestCase):
    def test_private_text_job_uses_same_worker_and_never_sends_telegram(self):
        tg,model,q=Mock(),Mock(),Mock()
        model.answer.return_value="synthetic answer"
        job={"uid":"desk:123","target":{"kind":"business_text","key":"a"*64},"prompt":"synthetic question","expires":time.time()+60,"id":"1-0"}
        q.claim.return_value=job
        bot=DurablePublicBot(tg,model,"NabuGateBot",999,q,start_worker=False)
        self.assertTrue(bot.process_direct())
        model.answer.assert_called_once()
        q.finish_business.assert_called_once_with(job,"ready","synthetic answer")
        tg.call.assert_not_called()
    def test_expired_job_returns_status_without_inference(self):
        tg,model,q=Mock(),Mock(),Mock()
        job={"uid":"desk:123","target":{"kind":"business_text","key":"b"*64},"prompt":"expired","expires":time.time()-1,"id":"2-0"}
        q.claim.return_value=job
        bot=DurablePublicBot(tg,model,"NabuGateBot",999,q,start_worker=False)
        self.assertTrue(bot.process_direct())
        q.finish_business.assert_called_once_with(job,"expired","")
        model.answer.assert_not_called()
        tg.call.assert_not_called()

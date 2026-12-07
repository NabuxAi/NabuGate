"""Regression tests with an isolated, persistent Redis process and synthetic jobs."""
import shutil
import subprocess
import tempfile
import time
import unittest
from pathlib import Path
from unittest.mock import Mock
from durable_bot import DurablePublicBot,queue_notice
from redis_queue import RedisQueue,USER_CAPACITY,REQUESTS_PER_MINUTE

class Notices(unittest.TestCase):
    def test_direct_messages_acknowledged_and_then_answered(self):
        q,tg,model=Mock(),Mock(),Mock()
        model.answer.return_value="answer"
        bot=DurablePublicBot(tg,model,"NabuGateBot",999,q,start_worker=False)
        jobs=[]
        for i in (1,2,3):
            q.enqueue.return_value={"status":"accepted","position":i,"estimated_seconds":i*25}
            bot.dispatch({"update_id":i,"message":{"from":{"id":123,"language_code":"fa"},
                "chat":{"id":123,"type":"private"},"message_id":i,"text":"سوال"}})
            self.assertIn("در صف ثبت شد",tg.call.call_args.args[1]["text"])
            self.assertIn(f"نوبت: {i}",tg.call.call_args.args[1]["text"])
            uid,target,prompt,_=q.enqueue.call_args.args
            jobs.append({"uid":uid,"target":target,"prompt":prompt,"id":str(i),"expires":time.time()+60})
        self.assertEqual(tg.call.call_count,3)
        q.enqueue.return_value={"status":"duplicate","position":0,"estimated_seconds":0}
        bot.dispatch({"update_id":3,"message":{"from":{"id":123},"chat":{"id":123,"type":"private"},"message_id":3,"text":"same"}})
        self.assertEqual(tg.call.call_count,3)
        for i,job in enumerate(jobs,1):
            q.claim.return_value=job
            self.assertTrue(bot.process_direct())
            self.assertEqual(tg.call.call_args.args[1]["reply_parameters"]["message_id"],i)
            self.assertEqual(tg.call.call_args.args[1]["rich_message"]["html"],"<p>answer</p>")
        self.assertEqual(model.answer.call_count,3)
    def test_expired_message_gets_notice(self):
        q,tg,model=Mock(),Mock(),Mock()
        q.claim.return_value={"uid":123,"target":{"kind":"message","chat":123,"id":1,"notice_lang":"fa"},"prompt":"expired","id":"1","expires":time.time()-1}
        bot=DurablePublicBot(tg,model,"NabuGateBot",999,q,start_worker=False)
        self.assertTrue(bot.process_direct())
        model.answer.assert_not_called()
        self.assertIn("مهلت",tg.call.call_args.args[1]["text"])
        q.finish.assert_called_once_with(q.claim.return_value,"expired")
    def test_minutes_and_rejection_are_honest(self):
        self.assertIn("2 min",queue_notice({"status":"accepted","position":3,"estimated_seconds":75},"en"))
        self.assertIn("not queued",queue_notice({"status":"full"},"en"))

@unittest.skipUnless(shutil.which("redis-server"),"redis-server required for integration tests")
class PersistentFIFO(unittest.TestCase):
    def setUp(self):
        self.tmp=tempfile.TemporaryDirectory(prefix="ngq-")
        self.addCleanup(self.tmp.cleanup)
        self.path=str(Path(self.tmp.name)/"q.sock")
        self.proc=None
        self.addCleanup(self.stop)
        self.start()

    def start(self):
        self.proc=subprocess.Popen(["redis-server","--port","0","--unixsocket",self.path,
            "--unixsocketperm","700","--dir",self.tmp.name,"--appendonly","yes",
            "--appendfsync","always","--save","","--loglevel","warning"],
            stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
        for _ in range(100):
            try:
                self.q=RedisQueue(self.path)
                return
            except Exception:
                if self.proc.poll() is not None:break
                time.sleep(.05)
        self.fail("Isolated Redis did not start")

    def stop(self):
        if self.proc is not None and self.proc.poll() is None:
            self.proc.terminate()
            self.proc.wait(timeout=10)

    def submit(self,i,uid=123,kind="message"):
        return self.q.enqueue(uid,{"kind":kind,"id":i,"chat":uid},"synthetic",i)

    def test_multi_request_fifo_limit_and_aof_restart(self):
        for i in range(1,USER_CAPACITY+1):
            r=self.submit(i)
            self.assertEqual(r["status"],"accepted")
            self.assertEqual(r["position"],i)
            self.assertEqual(r["estimated_seconds"],20*i)
        self.assertEqual(self.submit(1)["status"],"duplicate")
        self.assertEqual(self.submit(20)["status"],"limit")
        self.assertEqual(self.submit(21,456)["position"],USER_CAPACITY+1)
        first=self.q.claim()
        self.assertEqual(first["update_id"],1)
        self.q.mark(first,"local-running")
        self.stop()
        self.start()
        first=self.q.claim()
        self.assertEqual(first["update_id"],1)
        for i in list(range(1,USER_CAPACITY+1))+[21]:
            job=first if i==1 else self.q.claim()
            self.assertEqual(job["update_id"],i)
            self.q.mark(job,"local-running")
            job["_started"]=time.monotonic()-12
            self.q.finish(job,"delivered")
        self.assertEqual(self.q.depth(),0)
        self.assertEqual(self.q.claim(),None)
        self.assertEqual(int(self.q.r.call("HGET","tg:timing","samples")),USER_CAPACITY+1)
        r=self.submit(22)
        self.assertEqual(r["status"],"accepted")
        self.assertLess(r["estimated_seconds"],20)
        self.assertEqual(self.submit(1)["status"],"duplicate")

    def test_legacy_lock_does_not_block_new_jobs(self):
        self.q.r.call("SET","tg:user:123","legacy")
        self.assertEqual(self.submit(1)["status"],"accepted")
        self.assertEqual(self.submit(2)["status"],"accepted")

    def test_desk_position_and_completion(self):
        a,b="a"*64,"b"*64
        self.assertEqual(self.submit(1)["position"],1)
        self.assertEqual(self.q.enqueue_business("123",a,"a")["position"],2)
        self.assertEqual(self.q.enqueue_business("123",b,"b")["position"],3)
        self.assertEqual(self.q.enqueue_business("123",a,"duplicate")["status"],"duplicate")
        self.assertEqual(self.q.business_status(b)["position"],3)
        self.q.finish(self.q.claim(),"delivered")
        self.assertEqual(self.q.business_status(a)["position"],1)
        job=self.q.claim()
        self.q.mark(job,"local-running")
        self.q.finish_business(job,"ready","ok")
        self.assertEqual(self.q.business_status(a),{"status":"ready","text":"ok"})
        self.assertEqual(self.q.business_status(b)["position"],1)
        self.assertEqual(self.q.r.call("HGET","tg:timing","samples"),"1")

    def test_voice_retry_survives_restart_without_blocking_text(self):
        key="c"*64
        self.assertEqual(self.q.enqueue_business_voice("123",key,"fa")["status"],"accepted")
        voice=self.q.claim()
        self.q.mark(voice,"local-running")
        self.q.defer(voice)
        self.assertEqual(self.submit(99,456)["status"],"accepted")
        self.stop();self.start()
        other=self.q.claim()
        self.assertEqual(other["update_id"],99)
        self.q.finish(other,"delivered")
        self.assertIsNone(self.q.claim())
        self.q.r.call("ZADD","tg:retry",time.time()-1,voice["id"])
        retried=self.q.claim()
        self.assertEqual(retried["id"],voice["id"])
        self.q.finish_business(retried,"ready","**literal**")
        self.assertEqual(self.q.business_status(key),{"status":"ready","text":"**literal**","plain":True})
        self.assertEqual(self.q.r.call("ZCARD","tg:retry"),0)
        self.assertEqual(self.q.depth(),0)

    def test_guest_deadline_and_per_minute_limit(self):
        self.q.r.call("HSET","tg:timing","service_ms",90000)
        self.assertEqual(self.submit(1,123,"guest")["status"],"accepted")
        self.assertEqual(self.submit(2,456,"guest")["status"],"deadline")
        self.q.finish(self.q.claim(),"delivered")
        for i in range(2,REQUESTS_PER_MINUTE+1):
            self.assertEqual(self.submit(i)["status"],"accepted")
            self.q.finish(self.q.claim(),"delivered")
        self.assertEqual(self.submit(99)["status"],"rate")

if __name__=="__main__":unittest.main()

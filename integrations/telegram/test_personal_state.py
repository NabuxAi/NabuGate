import os
import tempfile
import time
import unittest
from pathlib import Path
from unittest.mock import Mock
from personal_state import PersonalState, DAY, MAX_TURNS, parse_command
from durable_bot import DurablePublicBot

class StateTests(unittest.TestCase):
    def setUp(self):
        self.tmp=tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.path=Path(self.tmp.name)/"state.sqlite3"
        self.now=100*DAY
        self.store=PersonalState(self.path,clock=lambda:self.now)
    def cmd(self,cmd,arg="",uid=123,ident=1):
        return self.store.command(uid,cmd,arg,ident,"en")
    def test_default_off_and_explicit_consent(self):
        self.assertIn("OFF",self.cmd("/settings"))
        self.store.record(123,1,"old question","old answer")
        self.assertEqual(self.store.context(123,"new"),("new",False))
        self.assertIn("off",self.cmd("/remember","note").lower())
        self.cmd("/memory","on")
        self.assertEqual(self.store.context(123,"new"),("new",True))
        self.assertEqual(os.stat(self.path).st_mode&0o777,0o600)
    def test_restart_isolation_and_erasure(self):
        self.cmd("/memory","on")
        self.cmd("/remember","synthetic preference",ident=2)
        self.cmd("/todo","synthetic task",ident=3)
        self.store.record(123,4,"synthetic question","synthetic answer")
        self.store=PersonalState(self.path,clock=lambda:self.now)
        text,enabled=self.store.context(123,"current")
        self.assertTrue(enabled)
        self.assertIn("synthetic preference",text)
        self.assertIn("synthetic answer",text)
        self.assertTrue(text.endswith("current"))
        self.assertNotIn("synthetic task",text)
        self.cmd("/memory","on",uid=456)
        self.assertNotIn("synthetic",self.store.context(456,"current")[0])
        self.assertIn("not found",self.cmd("/forget","2",uid=456).lower())
        self.assertIn("synthetic preference",self.cmd("/memories"))
        self.assertIn("synthetic answer",self.cmd("/history"))
        self.assertIn("No saved conversation",self.cmd("/history",uid=456))
        self.cmd("/memory","off")
        self.assertEqual(self.store.context(123,"current"),("current",False))
        with self.store.db() as db:
            for table in ("profile","items","turns"):
                self.assertEqual(db.execute(f"SELECT count(*) FROM {table} WHERE uid=123").fetchone()[0],0)
    def test_idempotent_tasks_and_scoped_clear(self):
        self.cmd("/memory","on")
        for _ in range(2): self.cmd("/todo","synthetic task",ident=10)
        self.cmd("/remember","note",ident=11)
        self.store.record(123,12,"question","answer")
        self.cmd("/done","10")
        self.assertEqual(self.cmd("/tasks").count("#10:"),1)
        self.assertIn("✓ #10:",self.cmd("/tasks"))
        self.cmd("/new")
        self.assertNotIn("answer",self.store.context(123,"next")[0])
        self.assertIn("note",self.cmd("/memories"))
        self.cmd("/forget","all")
        self.assertIn("Nothing saved",self.cmd("/memories"))
        self.assertIn("synthetic task",self.cmd("/tasks"))
        self.cmd("/delete_task","10")
        self.assertIn("Nothing saved",self.cmd("/tasks"))
    def test_bounds_and_retention(self):
        self.cmd("/memory","on")
        self.cmd("/remember","x"*201,ident=2)
        self.cmd("/remember","password: synthetic",ident=3)
        self.assertIn("Nothing saved",self.cmd("/memories"))
        self.cmd("/remember","remembered",ident=4)
        for i in range(20):self.store.record(123,100+i,"question "+str(i),"answer "+str(i))
        with self.store.db() as db:
            self.assertEqual(db.execute("SELECT count(*) FROM turns").fetchone()[0],MAX_TURNS)
        prompt="x"*3980
        self.assertEqual(self.store.context(123,prompt)[0],prompt)
        self.assertLessEqual(len(self.store.context(123,"x"*2000)[0]),4000)
        self.now+=8*DAY
        self.store.cleanup(force=True)
        self.assertNotIn("recent_turns\":[{",self.store.context(123,"current")[0])
        self.assertIn("remembered",self.cmd("/memories"))
        self.now+=23*DAY
        self.store.cleanup(force=True)
        self.assertIn("Nothing saved",self.cmd("/memories"))
    def test_raw_command_parser(self):
        self.assertEqual(parse_command("/remember@NabuGateBot hello","NabuGateBot"),("/remember","hello"))
        self.assertIsNone(parse_command("/memory@OtherBot on","NabuGateBot"))
        self.assertIsNone(parse_command("quoted /memory on","NabuGateBot"))

class PrivateBotTests(unittest.TestCase):
    def setUp(self):
        self.tmp=tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.store=PersonalState(Path(self.tmp.name)/"state.sqlite3")
        self.tg,self.q,self.model=Mock(),Mock(),Mock()
        self.q.enqueue.return_value={"status":"accepted","position":1,"estimated_seconds":20}
        self.model.answer.return_value="synthetic answer"
        self.bot=DurablePublicBot(self.tg,self.model,"NabuGateBot",999,self.q,start_worker=False,personal=self.store)
    def dispatch(self,text,ident,uid=123,chat=None,kind="private",reply=None):
        chat=uid if chat is None else chat
        m={"from":{"id":uid,"language_code":"en"},"chat":{"id":chat,"type":kind},"message_id":ident,"text":text}
        if reply is not None:m["reply_to_message"]=reply
        self.bot.dispatch({"update_id":ident,"message":m})
        uid,target,prompt,update=self.q.enqueue.call_args.args
        self.q.claim.return_value={"uid":uid,"target":target,"prompt":prompt,"update_id":update,"id":str(ident),"expires":time.time()+60}
        self.bot.process_direct()
        return self.q.claim.return_value
    def test_commands_are_deterministic_and_context_only_private(self):
        self.dispatch("/memory on",1)
        self.dispatch("/remember synthetic private note",2)
        self.model.answer.assert_not_called()
        self.dispatch("question",3)
        self.assertIn("synthetic private note",self.model.answer.call_args.args[0])
        self.dispatch("followup",4)
        self.assertIn("synthetic answer",self.model.answer.call_args.args[0])
        self.dispatch("@NabuGateBot question",5,chat=-100,kind="group")
        self.assertNotIn("synthetic private note",self.model.answer.call_args.args[0])
        self.dispatch("other user",6,uid=456)
        self.assertNotIn("synthetic private note",self.model.answer.call_args.args[0])
        self.dispatch("/memory off",7)
        self.dispatch("after opt-out",8)
        self.assertEqual(self.model.answer.call_args.args[0],"after opt-out")
    def test_quoted_control_is_not_executed(self):
        self.dispatch("/memory on",1)
        self.dispatch("explain this",2,reply={"text":"/memory off"})
        self.assertTrue(self.store.context(123,"current")[1])
        self.assertIn("/memory off",self.model.answer.call_args.args[0])
    def test_public_command_and_inline_are_not_queued(self):
        self.bot.dispatch({"update_id":1,"message":{"from":{"id":123},"chat":{"id":-100,"type":"group"},"message_id":1,"text":"/memory@NabuGateBot on"}})
        self.bot.dispatch({"update_id":2,"inline_query":{"id":"x","from":{"id":123},"query":"/memories"}})
        self.q.enqueue.assert_not_called()
        self.model.answer.assert_not_called()
        self.assertFalse(self.store.context(123,"current")[1])
    def test_desk_job_does_not_use_direct_memory(self):
        self.store.command(123,"/memory","on",1,"en")
        self.store.command(123,"/remember","private synthetic note",2,"en")
        self.q.claim.return_value={"uid":"desk:123","target":{"kind":"business_text","key":"a"*64},"prompt":"selected quote","id":"1-0","expires":time.time()+60}
        self.bot.process_direct()
        self.assertEqual(self.model.answer.call_args.args[0],"selected quote")
        self.q.finish_business.assert_called_once_with(self.q.claim.return_value,"ready","synthetic answer")
    def test_undelivered_answer_is_not_saved(self):
        self.dispatch("/memory on",1)
        self.tg.call.side_effect=RuntimeError("ambiguous")
        self.dispatch("not delivered",2)
        self.assertNotIn("not delivered",self.store.context(123,"current")[0])

if __name__=="__main__":unittest.main()

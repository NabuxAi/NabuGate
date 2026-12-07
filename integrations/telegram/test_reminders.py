import datetime as dt
import tempfile
import unittest
from pathlib import Path
from unittest.mock import Mock
from personal_state import PersonalState
from reminders import deliver_due,parse_schedule,next_daily,DAY,HORIZON
from telegram_bot import ApiError
from durable_bot import DurablePublicBot

class ReminderTests(unittest.TestCase):
    def setUp(self):
        self.tmp=tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.path=Path(self.tmp.name)/"personal.sqlite3"
        self.now=int(dt.datetime(2026,12,7,8,0,tzinfo=dt.timezone.utc).timestamp())
        self.store=PersonalState(self.path,clock=lambda:self.now)
        self.tg=Mock()
    def cmd(self,cmd,arg="",uid=123,ident=1):
        return self.store.command(uid,cmd,arg,ident,"en")
    def state(self,uid=123,ident=2):
        with self.store.db() as db:
            return db.execute("SELECT state,last_status,due FROM reminders WHERE uid=? AND id=?",(uid,ident)).fetchone()
    def enable(self,uid=123):
        self.cmd("/memory","on",uid=uid)
    def test_opt_in_and_owner_isolation(self):
        self.assertIn("Enable private memory",self.cmd("/remind","1m synthetic",ident=2))
        self.enable()
        self.cmd("/remind","1m synthetic",ident=2)
        self.enable(456)
        self.assertIn("No reminders",self.cmd("/reminders",uid=456))
        self.assertIn("Cancelled 0",self.cmd("/cancel_reminder","2",uid=456))
        self.assertEqual(self.state()[0],"pending")
        self.now+=60
        self.assertTrue(deliver_due(self.store,self.tg))
        self.assertEqual(self.tg.call.call_args.args[0],"sendMessage")
        self.assertEqual(self.tg.call.call_args.args[1]["chat_id"],123)
        self.assertIn("synthetic",self.tg.call.call_args.args[1]["text"])
    def test_persistence_dedupe_and_exact_once(self):
        self.enable()
        self.cmd("/remind","1m synthetic",ident=2)
        self.cmd("/remind","2m another",ident=2)
        self.store=PersonalState(self.path,clock=lambda:self.now)
        self.assertFalse(deliver_due(self.store,self.tg))
        self.now+=60
        self.assertTrue(deliver_due(self.store,self.tg))
        self.assertFalse(deliver_due(self.store,self.tg))
        self.tg.call.assert_called_once()
        self.assertEqual(self.state()[0],"sent")
        self.store=PersonalState(self.path,clock=lambda:self.now)
        self.assertFalse(deliver_due(self.store,self.tg))
    def test_cancel_and_opt_out(self):
        self.enable()
        self.cmd("/remind","1m cancel me",ident=2)
        self.cmd("/cancel_reminder","2")
        self.now+=120
        self.assertFalse(deliver_due(self.store,self.tg))
        self.assertEqual(self.state()[0],"cancelled")
        self.cmd("/remind","1m delete me",ident=3)
        self.cmd("/timezone","Asia/Muscat")
        self.cmd("/memory","off")
        self.assertIsNone(self.state(ident=3))
        with self.store.db() as db:
            self.assertEqual(db.execute("SELECT count(*) FROM reminder_zones").fetchone()[0],0)
        self.now+=60
        self.assertFalse(deliver_due(self.store,self.tg))
        self.tg.call.assert_not_called()
    def test_time_zone_and_daily_recurrence(self):
        self.enable()
        self.cmd("/timezone","Asia/Muscat")
        self.cmd("/remind","daily 13:00 synthetic",ident=2)
        self.assertEqual(self.state()[2],self.now+3600)
        self.cmd("/timezone","UTC")
        self.assertIn("13:00 +0400 (Asia/Muscat)",self.cmd("/reminders"))
        self.now+=3600
        self.assertTrue(deliver_due(self.store,self.tg))
        self.assertEqual(self.state(),("pending","sent",self.now+DAY))
        self.now+=DAY
        self.assertTrue(deliver_due(self.store,self.tg))
        self.assertEqual(self.tg.call.call_count,2)
    def test_ambiguous_delivery_and_restart_no_resend(self):
        self.enable()
        self.cmd("/remind","1m synthetic",ident=2)
        self.now+=60
        self.tg.call.side_effect=ApiError("API unavailable")
        self.assertTrue(deliver_due(self.store,self.tg))
        self.assertEqual(self.state()[0],"uncertain")
        self.cmd("/remind","1m synthetic",ident=3)
        with self.store.db() as db:
            db.execute("UPDATE reminders SET state='sending' WHERE uid=123 AND id=3")
        self.now+=60
        self.store=PersonalState(self.path,clock=lambda:self.now)
        self.assertFalse(deliver_due(self.store,self.tg))
        self.assertEqual(self.state(ident=3)[0],"uncertain")
        self.tg.call.assert_called_once()
    def test_missed_and_definitive_failure(self):
        self.enable()
        self.cmd("/remind","1m synthetic",ident=2)
        self.now+=DAY+61
        self.assertTrue(deliver_due(self.store,self.tg))
        self.assertEqual(self.state()[0],"missed")
        self.tg.call.assert_not_called()
        self.cmd("/remind","1m blocked",ident=3)
        self.now+=60
        self.tg.call.side_effect=ApiError("HTTP 403")
        self.assertTrue(deliver_due(self.store,self.tg))
        self.assertEqual(self.state(ident=3)[0],"failed")
    def test_bounds_and_retention(self):
        self.enable()
        for bad in ("0m invalid","30d invalid","1m password: synthetic","1m "+"x"*301):
            self.cmd("/remind",bad,ident=2)
        self.assertIsNone(self.state())
        for i in range(10):
            self.assertIn("scheduled",self.cmd("/remind","1h synthetic",ident=10+i))
        self.assertIn("capacity",self.cmd("/remind","1h other",ident=30))
        self.now+=31*DAY
        self.store.cleanup(force=True)
        with self.store.db() as db:self.assertEqual(db.execute("SELECT count(*) FROM reminders").fetchone()[0],0)
    def test_dst_and_persian_digits(self):
        base=int(dt.datetime(2026,3,7,12,0,tzinfo=dt.timezone.utc).timestamp())
        with self.assertRaises(ValueError):
            parse_schedule("2026-03-08 02:30 test","America/New_York",base)
        due,repeat,text=parse_schedule("۳۰m تست","Asia/Muscat",base)
        self.assertEqual((due,repeat,text),(base+1800,"","تست"))
        self.assertGreater(next_daily(base,"02:30","America/New_York"),base)
    def test_private_command_routing_and_no_group_or_inline(self):
        q,model,tg=Mock(),Mock(),Mock()
        q.enqueue.return_value={"status":"accepted","position":1,"estimated_seconds":20}
        bot=DurablePublicBot(tg,model,"NabuGateBot",999,q,start_worker=False,personal=self.store)
        self.enable()
        bot.dispatch({"update_id":1,"message":{"from":{"id":123},"chat":{"id":-100,"type":"group"},"message_id":1,"text":"/remind@NabuGateBot 1m synthetic"}})
        bot.dispatch({"update_id":2,"inline_query":{"id":"q","from":{"id":123},"query":"/remind 1m synthetic"}})
        q.enqueue.assert_not_called()
        bot.dispatch({"update_id":3,"message":{"from":{"id":123},"chat":{"id":123,"type":"private"},"message_id":3,"text":"/remind 1m synthetic"}})
        uid,target,prompt,ident=q.enqueue.call_args.args
        self.assertEqual(target["personal_command"],"/remind")
        q.claim.return_value={"uid":uid,"target":target,"prompt":prompt,"update_id":ident,"id":"3-0","expires":10**12}
        bot.process_direct()
        model.answer.assert_not_called()
        self.assertEqual(self.state(ident=3)[0],"pending")

if __name__=="__main__":unittest.main()

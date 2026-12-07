import base64
import json
import os
import socket
import socketserver
import tempfile
import threading
import time
import unittest
from pathlib import Path
from unittest.mock import Mock,patch
from durable_bot import DurablePublicBot
from desk_relay import Handler
from test_voice_transcript import AUDIO
from voice_spool import VoiceSpool
from windows_speech import WindowsUnavailable,WindowsSpeech
from telegram_bot import ApiError

class WindowsDeskVoice(unittest.TestCase):
    def setUp(self):
        self.tmp=tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.spool=VoiceSpool(Path(self.tmp.name)/"audio")
        self.q,self.tg,self.model,self.speech=Mock(),Mock(),Mock(),Mock()
        self.key="a"*64
        self.spool.put(self.key,AUDIO)
        self.job={"uid":"desk:123","target":{"kind":"business_voice","key":self.key,"notice_lang":"fa"},
                  "prompt":"Transcribe","id":"1-0","expires":time.time()+1800}
        self.q.claim.return_value=self.job
        self.bot=DurablePublicBot(self.tg,self.model,"NabuGateBot",999,self.q,start_worker=False,
                                  speech=self.speech,spool=self.spool)

    def test_spool_bounds_and_reuse(self):
        self.assertEqual(self.spool.read(self.key),AUDIO)
        self.assertEqual(self.spool.path(self.key).stat().st_mode&0o777,0o600)
        self.assertTrue(self.spool.put(self.key,AUDIO))
        with self.assertRaises(ValueError):self.spool.put("bad",AUDIO)
        with self.assertRaises(ValueError):self.spool.put("b"*64,b"not audio")
        with patch("voice_spool.MAX_FILES",1):
            self.assertFalse(self.spool.put("b"*64,AUDIO))
        self.spool.drop(self.key)
        with self.assertRaises(FileNotFoundError):self.spool.read(self.key)

    def test_unavailable_defers_then_transcribes_without_qwen(self):
        self.speech.require_ready.side_effect=WindowsUnavailable("offline")
        self.assertTrue(self.bot.process_direct())
        self.q.defer.assert_called_once_with(self.job)
        self.q.finish_business.assert_not_called()
        self.assertEqual(self.spool.read(self.key),AUDIO)
        self.speech.require_ready.side_effect=None
        self.speech.transcribe.return_value="متن **اصلی**"
        self.assertTrue(self.bot.process_direct())
        self.q.finish_business.assert_called_once()
        self.assertIn("متن **اصلی**",self.q.finish_business.call_args.args[2])
        self.speech.transcribe.assert_called_once()
        self.assertFalse(self.spool.path(self.key).exists())
        self.model.answer.assert_not_called()
        self.tg.call.assert_not_called()

    def test_expired_voice_removed_without_inference(self):
        self.job["expires"]=time.time()-1
        self.assertTrue(self.bot.process_direct())
        self.q.finish_business.assert_called_once_with(self.job,"expired","")
        self.assertFalse(self.spool.path(self.key).exists())
        self.speech.transcribe.assert_not_called()

    def test_voice_relay_is_plain_and_has_no_audio_in_result(self):
        sock=str(Path(self.tmp.name)/"r.sock")
        server=socketserver.UnixStreamServer(sock,Handler)
        server.queue=self.q;server.spool=self.spool
        self.q.r.call.return_value=0
        self.q.enqueue_business_voice.return_value={"status":"accepted"}
        self.q.business_status.return_value={"status":"ready","plain":True,"text":"**literal**"}
        th=threading.Thread(target=server.serve_forever,daemon=True)
        th.start()
        try:
            def call(o):
                with socket.socket(socket.AF_UNIX) as s:
                    s.settimeout(3);s.connect(sock);s.sendall(json.dumps(o).encode()+b"\n")
                    with s.makefile("rb") as f:return json.loads(f.readline())
            req={"action":"submit_voice","key":"b"*64,"owner":"123","lang":"fa","audio":base64.b64encode(AUDIO).decode()}
            self.assertEqual(call(req)["status"],"accepted")
            self.q.enqueue_business_voice.assert_called_once_with("123","b"*64,"fa")
            self.assertEqual(self.spool.read("b"*64),AUDIO)
            self.assertEqual(call({"action":"status","key":"b"*64}),{"status":"ready","plain":True,"text":"**literal**"})
            self.assertEqual(call({**req,"url":"https://example.test"})["status"],"invalid")
        finally:server.shutdown();server.server_close();th.join(3)

    def test_fixed_signed_client_and_transient_failures(self):
        key=Path(self.tmp.name)/"fake-key.pem";key.write_text("synthetic")
        client=WindowsSpeech(key)
        with patch("windows_speech.subprocess.check_output",return_value=b"sig") as sign,patch.object(client,"request",return_value={"text":"spoken **text**"}) as req:
            self.assertEqual(client.transcribe(AUDIO,60),"spoken **text**")
            self.assertEqual(req.call_args.args[0],"/v1/nabugate/telegram/transcribe")
            self.assertEqual(req.call_args.args[1],AUDIO)
            self.assertIn("X-Nabu-Signature",req.call_args.args[2])
            self.assertEqual(sign.call_args.args[0][0],"/usr/bin/openssl")
        with patch.object(client,"request",return_value={"ok":True,"device":"cuda"}):
            with self.assertRaises(WindowsUnavailable):client.require_ready()

if __name__=="__main__":unittest.main()

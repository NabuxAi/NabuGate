import json
import struct
import tempfile
import time
import unittest
from pathlib import Path
from unittest.mock import Mock,patch
from durable_bot import DurablePublicBot
from personal_state import PersonalState
from telegram_bot import Telegram,ApiError
from voice_transcript import WhisperClient,selected_voice,valid_voice_bytes,MAX_VOICE_BYTES

VOICE={"file_id":"SyntheticVoice_123","duration":2,"file_size":124,"mime_type":"audio/ogg"}
def page(payload,flags,seq,granule,serial=42):
    assert len(payload)<255
    return b"OggS\x00"+bytes([flags])+struct.pack("<QIII",granule,serial,seq,0)+bytes([1,len(payload)])+payload
def ogg(granule=96000):
    return page(b"OpusHead"+bytes([1,1])+b"\x00"*9,2,0,0)+page(b"OpusTags"+b"\x00"*8,0,1,0)+page(b"\x00",4,2,granule)
AUDIO=ogg()

class VoiceTests(unittest.TestCase):
    def test_selection_and_limits(self):
        self.assertEqual(selected_voice({"voice":VOICE}),VOICE["file_id"])
        self.assertEqual(selected_voice({"text":"transcribe","reply_to_message":{"voice":VOICE}}),VOICE["file_id"])
        self.assertIsNone(selected_voice({"photo":[],"reply_to_message":{"voice":VOICE}}))
        for invalid in ({**VOICE,"duration":121},{**VOICE,"duration":0},{**VOICE,"file_size":MAX_VOICE_BYTES+1},{**VOICE,"mime_type":"audio/mp3"},{**VOICE,"mime_type":123},{**VOICE,"file_id":"../bad"}):
            self.assertIs(selected_voice({"voice":invalid}),False)
        self.assertTrue(valid_voice_bytes(AUDIO))
        self.assertFalse(valid_voice_bytes(ogg(123*48000)))
        self.assertFalse(valid_voice_bytes(AUDIO+b"x"))
        self.assertFalse(valid_voice_bytes(AUDIO[:-1]))
        self.assertFalse(valid_voice_bytes(AUDIO+b"x"*MAX_VOICE_BYTES))
        self.assertFalse(valid_voice_bytes(b"not opus"))
    def test_download_telegram_only(self):
        tg=Telegram("123456:"+"x"*32)
        tg.call=Mock(return_value={"file_path":"voice/file_1.oga","file_size":len(AUDIO)})
        with patch("telegram_bot.urllib.request.build_opener") as factory:
            opener=factory.return_value
            r=opener.open.return_value.__enter__.return_value
            r.read.return_value=AUDIO
            self.assertEqual(tg.download_voice(VOICE["file_id"]),AUDIO)
            self.assertTrue(opener.open.call_args.args[0].startswith("https://api.telegram.org/file/bot123456:"))
            self.assertIsNone(factory.call_args.args[0].redirect_request())
            r.read.assert_called_once_with(MAX_VOICE_BYTES+1)
        for path in ("voice/../a.ogg","https://example.test/audio.ogg","photos/a.jpg"):
            tg.call.return_value={"file_path":path}
            with patch("telegram_bot.urllib.request.build_opener") as factory:
                with self.assertRaises(ApiError):tg.download_voice(VOICE["file_id"])
                factory.assert_not_called()
    def test_only_private_asr_and_original_text(self):
        for base in ("https://example.test:9000","http://8.8.8.8:9000","http://127.0.0.1:80","http://localhost:9000","http://10.0.7.2:9000/asr","http://user:pass@10.0.7.2:9000","http://10.0.7.2:9000?x=1"):
            with self.assertRaises(ValueError):WhisperClient(base)
        client=WhisperClient("http://10.0.7.2:9000","synthetic-key")
        with patch("voice_transcript.urllib.request.build_opener") as factory:
            opener=factory.return_value
            response=opener.open.return_value.__enter__.return_value
            response.read.return_value=json.dumps({"text":"متن فارسی **اصل** /memory off"}).encode()
            self.assertEqual(client.transcribe(AUDIO,90),"متن فارسی **اصل** /memory off")
            req=opener.open.call_args.args[0]
            self.assertTrue(req.full_url.startswith("http://10.0.7.2:9000/asr?task=transcribe"))
            self.assertIn(AUDIO,req.data)
            self.assertEqual(req.get_header("X-api-key"),"synthetic-key")
            self.assertNotIn("language=",req.full_url)
            self.assertIsNone(factory.call_args.args[0].redirect_request())
            response.read.return_value=b'{"text":""}'
            with self.assertRaises(ApiError):client.transcribe(AUDIO,90)
            response.read.return_value=b"x"*262145
            with self.assertRaises(ApiError):client.transcribe(AUDIO,90)
    def test_private_voice_routes_plain_and_never_memorizes(self):
        with tempfile.TemporaryDirectory() as td:
            personal=PersonalState(Path(td)/"state.sqlite3")
            personal.command(123,"/memory","on",1,"en")
            tg,q,model,speech=Mock(),Mock(),Mock(),Mock()
            q.enqueue.return_value={"status":"accepted","position":1,"estimated_seconds":20}
            tg.download_voice.return_value=AUDIO
            speech.transcribe.return_value="/memory off **spoken**"
            bot=DurablePublicBot(tg,model,"NabuGateBot",999,q,personal=personal,speech=speech,start_worker=False)
            m={"from":{"id":123,"language_code":"en"},"chat":{"id":123,"type":"private"},"message_id":2,"voice":VOICE}
            bot.dispatch({"update_id":2,"message":m})
            uid,target,prompt,ident=q.enqueue.call_args.args
            self.assertEqual(target["voice_id"],VOICE["file_id"])
            self.assertNotIn("voice",target.keys())
            q.claim.return_value={"uid":uid,"target":target,"prompt":prompt,"update_id":ident,"id":"2-0","expires":time.time()+120}
            self.assertTrue(bot.process_direct())
            tg.download_voice.assert_called_once_with(VOICE["file_id"])
            speech.transcribe.assert_called_once()
            model.answer.assert_not_called()
            model.answer_image.assert_not_called()
            method,body=tg.call.call_args.args
            self.assertEqual(method,"sendMessage")
            self.assertNotIn("parse_mode",body)
            self.assertIn("/memory off **spoken**",body["text"])
            self.assertTrue(personal.context(123,"next")[1])
            self.assertNotIn("spoken",personal.context(123,"next")[0])
            bot.dispatch({"update_id":3,"message":{**m,"chat":{"id":-100,"type":"group"},"caption":"@NabuGateBot transcribe"}})
            self.assertNotIn("voice_id",q.enqueue.call_args.args[1])
            bot.dispatch({"update_id":4,"message":{"from":{"id":123},"chat":{"id":123,"type":"private"},"message_id":4,"text":"transcribe","reply_to_message":{"voice":VOICE}}})
            self.assertEqual(q.enqueue.call_args.args[1]["voice_id"],VOICE["file_id"])
            bot.dispatch({"update_id":5,"message":{**m,"voice":{**VOICE,"duration":121}}})
            self.assertEqual(q.enqueue.call_args.args[-1],4)
            self.assertIn("2 minutes",tg.call.call_args.args[1]["text"])
    def test_asr_failure_has_explicit_plain_message(self):
        tg,q,model,speech=Mock(),Mock(),Mock(),Mock()
        bot=DurablePublicBot(tg,model,"NabuGateBot",999,q,speech=speech,start_worker=False)
        tg.download_voice.return_value=AUDIO
        speech.transcribe.side_effect=ApiError("Local speech recognition unavailable")
        q.claim.return_value={"uid":123,"target":{"kind":"message","id":1,"chat":123,"private":True,"voice_id":VOICE["file_id"]},"prompt":"Transcribe","update_id":1,"id":"1-0","expires":time.time()+120}
        self.assertTrue(bot.process_direct())
        self.assertIn("transcription failed",tg.call.call_args.args[1]["text"])
        model.answer.assert_not_called()

if __name__=="__main__":unittest.main()

import base64
import tempfile
import time
import unittest
from pathlib import Path
from unittest.mock import Mock,patch
from durable_bot import DurablePublicBot
from personal_state import PersonalState
from private_media import selected_photo,valid_photo_bytes,MAX_PHOTO_BYTES
from public_queue import LocalGateway
from telegram_bot import Telegram,ApiError

JPEG=b"\xff\xd8\xffsynthetic"
PHOTO={"file_id":"SyntheticPhoto_123","width":800,"height":600,"file_size":1234}

class MediaTests(unittest.TestCase):
    def test_selection_and_limits(self):
        big={**PHOTO,"file_id":"oversize","width":4096}
        small={**PHOTO,"file_id":"small","width":100,"height":100}
        self.assertEqual(selected_photo({"photo":[big,small,PHOTO]}),PHOTO["file_id"])
        self.assertEqual(selected_photo({"reply_to_message":{"photo":[PHOTO]}}),PHOTO["file_id"])
        self.assertIs(selected_photo({"photo":[big]}),False)
        self.assertIsNone(selected_photo({"text":"hello"}))
        self.assertFalse(valid_photo_bytes(b"not an image"))
        self.assertFalse(valid_photo_bytes(JPEG+b"x"*MAX_PHOTO_BYTES))
        self.assertTrue(valid_photo_bytes(JPEG))
    def test_download_fixed_telegram_host_and_no_redirect(self):
        tg=Telegram("123456:"+"x"*32)
        tg.call=Mock(return_value={"file_path":"photos/file_1.jpg","file_size":len(JPEG)})
        with patch("telegram_bot.urllib.request.build_opener") as factory:
            opener=factory.return_value
            response=opener.open.return_value.__enter__.return_value
            response.read.return_value=JPEG
            self.assertEqual(tg.download_photo(PHOTO["file_id"]),JPEG)
            self.assertTrue(opener.open.call_args.args[0].startswith("https://api.telegram.org/file/bot123456:"))
            self.assertIsNone(factory.call_args.args[0].redirect_request())
            response.read.assert_called_once_with(MAX_PHOTO_BYTES+1)
        tg.call.return_value={"file_path":"photos/../secret.jpg"}
        with patch("telegram_bot.urllib.request.build_opener") as factory:
            with self.assertRaises(ApiError):tg.download_photo(PHOTO["file_id"])
            factory.assert_not_called()
        tg.call.return_value={"file_path":"https://example.test/file"}
        with self.assertRaises(ApiError):tg.download_photo(PHOTO["file_id"])
    def test_vision_payload_only_local(self):
        with patch("public_queue.http_json",return_value={"done":True,"message":{"content":"synthetic image"}}) as http:
            self.assertEqual(LocalGateway().answer_image("describe",JPEG,90),"synthetic image")
            url,body,headers,timeout=http.call_args.args
            self.assertEqual(url,"http://127.0.0.1:18434/api/chat")
            self.assertEqual(body["model"],"qwen3.5:4b")
            self.assertEqual(body["messages"][-1]["images"],[base64.b64encode(JPEG).decode()])
            self.assertEqual(headers,{})
    def test_private_only_and_no_history(self):
        with tempfile.TemporaryDirectory() as td:
            personal=PersonalState(Path(td)/"personal.sqlite3")
            personal.command(123,"/memory","on",1,"en")
            tg,q,model=Mock(),Mock(),Mock()
            q.enqueue.return_value={"status":"accepted","position":1,"estimated_seconds":20}
            tg.download_photo.return_value=JPEG
            model.answer_image.return_value="synthetic image result"
            bot=DurablePublicBot(tg,model,"NabuGateBot",999,q,personal=personal,start_worker=False)
            m={"from":{"id":123,"language_code":"en"},"chat":{"id":123,"type":"private"},"message_id":2,"photo":[PHOTO],"caption":"Describe this photo"}
            bot.dispatch({"update_id":2,"message":m})
            uid,target,prompt,ident=q.enqueue.call_args.args
            self.assertEqual(target["photo_id"],PHOTO["file_id"])
            self.assertEqual(prompt,"Describe this photo")
            q.claim.return_value={"uid":uid,"target":target,"prompt":prompt,"update_id":ident,"id":"2-0","expires":time.time()+120}
            bot.process_direct()
            tg.download_photo.assert_called_once_with(PHOTO["file_id"])
            model.answer_image.assert_called_once()
            self.assertNotIn("synthetic image result",personal.context(123,"next")[0])
            model.answer.assert_not_called()
            tg.download_photo.reset_mock()
            bot.dispatch({"update_id":3,"message":{**m,"chat":{"id":-100,"type":"group"},"caption":"@NabuGateBot describe"}})
            self.assertNotIn("photo_id",q.enqueue.call_args.args[1])
            tg.download_photo.assert_not_called()
            bot.dispatch({"update_id":4,"message":{"from":{"id":123},"chat":{"id":123,"type":"private"},"message_id":4,"text":"What does it show?","reply_to_message":{"photo":[PHOTO]}}})
            self.assertEqual(q.enqueue.call_args.args[1]["photo_id"],PHOTO["file_id"])
    def test_unavailable_audio_explicit(self):
        tg,q,model=Mock(),Mock(),Mock()
        bot=DurablePublicBot(tg,model,"NabuGateBot",999,q,start_worker=False)
        bot.dispatch({"update_id":1,"message":{"from":{"id":123},"chat":{"id":123,"type":"private"},"message_id":1,"voice":{"file_id":"SyntheticVoice"}}})
        q.enqueue.assert_not_called()
        self.assertIn("not enabled",tg.call.call_args.args[1]["text"])

if __name__=="__main__":unittest.main()

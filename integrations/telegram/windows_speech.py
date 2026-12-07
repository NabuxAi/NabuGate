"""NabuGate's narrowly scoped signed Windows CPU transcription client."""
import base64
import hashlib
import json
import os
import subprocess
import time
import urllib.error
import urllib.request
import uuid
from pathlib import Path

from telegram_bot import ApiError
from voice_transcript import valid_voice_bytes, NoRedirect

BASE = "http://127.0.0.1:18437"
PATH = "/v1/nabugate/telegram/transcribe"

class WindowsUnavailable(ApiError):
    pass

class WindowsSpeech:
    def __init__(self,key):
        self.key=str(key)
        if not Path(self.key).is_file():raise ValueError("Missing Windows STT signing credential")

    @classmethod
    def from_env(cls):
        root=os.environ.get("CREDENTIALS_DIRECTORY","")
        key=Path(root)/"windows-stt-signing-key"
        return cls(key) if root and key.is_file() else None

    def request(self,path,data=None,headers=None,timeout=5):
        req=urllib.request.Request(BASE+path,data=data,headers=headers or {})
        try:
            with urllib.request.build_opener(NoRedirect(),urllib.request.ProxyHandler({})).open(req,timeout=timeout) as r:
                raw=r.read(262145)
            if len(raw)>262144:raise ApiError("Oversized speech response")
            out=json.loads(raw)
            if not isinstance(out,dict):raise ApiError("Invalid speech response")
            return out
        except urllib.error.HTTPError as e:
            if e.code in (401,403,404,409,429) or e.code>=500:
                raise WindowsUnavailable("Windows STT unavailable") from None
            raise ApiError("Voice could not be transcribed") from None
        except (OSError,ValueError):
            raise WindowsUnavailable("Windows STT unavailable") from None

    def require_ready(self):
        out=self.request("/v1/nabugate/telegram/health")
        if out.get("ok") is not True or out.get("device")!="cpu":
            raise WindowsUnavailable("Windows CPU STT unavailable")

    def transcribe(self,data,timeout):
        if not valid_voice_bytes(data):raise ApiError("Invalid or oversized Opus voice")
        ts=str(int(time.time()))
        nonce=uuid.uuid4().hex
        msg=(ts+"\n"+nonce+"\n"+PATH+"\n"+hashlib.sha256(data).hexdigest()).encode("ascii")
        try:
            sig=subprocess.check_output(["/usr/bin/openssl","dgst","-sha256","-sign",self.key],
                         input=msg,stderr=subprocess.DEVNULL,timeout=5)
        except (OSError,subprocess.SubprocessError):
            raise WindowsUnavailable("Windows STT signing unavailable") from None
        out=self.request(PATH,data,{"Content-Type":"audio/ogg","X-Nabu-Time":ts,"X-Nabu-Nonce":nonce,
                    "X-Nabu-Signature":base64.b64encode(sig).decode("ascii")},timeout)
        text=out.get("text")
        if not isinstance(text,str) or not text.strip() or len(text)>12000:raise ApiError("No bounded transcript")
        return "".join(c for c in text.strip() if c in "\n\t" or ord(c)>=32)

def transcript_heading(lang):
    return {"fa":"🎙 متن ویس (رونویسی خودکار)","ar":"🎙 تفريغ الرسالة الصوتية (آلي)"}.get(lang,"🎙 Voice transcript (automatic)")

def voice_failure(lang):
    return {"fa":"رونویسی ویس ناموفق بود یا گفتار واضح تشخیص داده نشد. یک ویس کوتاه‌تر دوباره بفرست.",
            "ar":"تعذر تفريغ الصوت أو لم يُكتشف كلام واضح. أرسل رسالة أقصر."}.get(lang,"Voice transcription failed or no clear speech was recognized. Try a shorter voice note.")

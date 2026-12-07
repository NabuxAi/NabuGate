"""Private Telegram Opus voice notes -> the configured local Whisper ASR.
Only opaque file references enter the durable queue. No audio is written by
the adapter to disk or passed to a cloud endpoint.
"""
import ipaddress
import json
import os
import struct
import urllib.parse
import urllib.request
import uuid

from private_media import valid_id
from telegram_bot import ApiError

MAX_VOICE_BYTES=2_000_000
MAX_VOICE_SECONDS=120
PRIVATE_NETS=tuple(ipaddress.ip_network(s) for s in ("10.0.0.0/8","172.16.0.0/12","192.168.0.0/16","127.0.0.0/8"))

def selected_voice(message):
    # Current media takes precedence over explicitly replied-to media.
    if any(k in message for k in ("voice","photo","audio","video","video_note","document","animation","sticker")):
        source=message
    else:
        source=message.get("reply_to_message") or {}
    voice=source.get("voice") if isinstance(source,dict) else None
    if voice is None:return None
    if not isinstance(voice,dict) or not valid_id(voice.get("file_id")):return False
    duration=voice.get("duration")
    size=voice.get("file_size")
    mime=voice.get("mime_type")
    if type(duration) is not int or not 0<duration<=MAX_VOICE_SECONDS:return False
    if size is not None and (type(size) is not int or not 0<size<=MAX_VOICE_BYTES):return False
    if mime is not None and (not isinstance(mime,str) or mime.lower() not in ("audio/ogg","audio/opus","application/ogg")):return False
    return voice["file_id"]

def valid_voice_bytes(data):
    # Validate a single bounded Ogg Opus logical stream before submitting it.
    # Granule positions are 48kHz sample counts (including the Opus preskip).
    if not isinstance(data,bytes) or not 27<len(data)<=MAX_VOICE_BYTES:return False
    pos=0;serial=None;previous=-1;pages=0;last_granule=-1;ended=False
    while pos<len(data):
        if ended or len(data)-pos<27 or data[pos:pos+5]!=b"OggS\x00":return False
        flags=data[pos+5]
        if flags & ~7:return False
        granule,ident,sequence=struct.unpack_from("<QII",data,pos+6)
        n=data[pos+26]
        start=pos+27+n
        if start>len(data):return False
        end=start+sum(data[pos+27:start])
        if end>len(data):return False
        if pages==0:
            if not flags&2 or flags&1 or data[start:start+8]!=b"OpusHead" or end-start<19:return False
            if data[start+8]!=1 or data[start+9] not in (1,2):return False
            serial=ident
        elif ident!=serial or flags&2 or sequence!=previous+1:return False
        if granule!=0xffffffffffffffff:
            if granule>(MAX_VOICE_SECONDS+2)*48000 or granule<last_granule:return False
            last_granule=granule
        previous=sequence;pages+=1
        ended=bool(flags&4)
        pos=end
    return pages>=2 and ended and last_granule>0

class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self,*args,**kwargs):return None

class WhisperClient:
    def __init__(self,base,key=""):
        u=urllib.parse.urlsplit(base)
        try:ip=ipaddress.ip_address(u.hostname or "")
        except ValueError:raise ValueError("Whisper requires a private IPv4 address") from None
        if (u.scheme!="http" or u.path not in ("","/") or u.username or u.password or
            u.query or u.fragment or not isinstance(ip,ipaddress.IPv4Address) or
            not any(ip in n for n in PRIVATE_NETS) or u.port!=9000):
            raise ValueError("Whisper requires the configured private ASR endpoint")
        if len(key)>4096 or "\r" in key or "\n" in key:raise ValueError("Invalid ASR credential")
        self.url=base.rstrip("/")+"/asr?task=transcribe&output=json&encode=true&vad_filter=true"
        self.key=key

    @classmethod
    def from_env(cls):
        base=os.environ.get("NABUGATE_WHISPER_URL","")
        if not base:return None
        key=""
        creds=os.environ.get("CREDENTIALS_DIRECTORY","")
        if creds:
            path=os.path.join(creds,"whisper-api-key")
            if os.path.isfile(path):
                with open(path,encoding="utf8") as f:key=f.read(4097).strip()
        return cls(base,key)

    def transcribe(self,data,timeout):
        if not valid_voice_bytes(data):raise ApiError("Invalid or oversized Opus voice")
        boundary="NabuGate"+uuid.uuid4().hex
        prefix=(f"--{boundary}\r\nContent-Disposition: form-data; name=\"audio_file\"; filename=\"voice.ogg\"\r\nContent-Type: audio/ogg\r\n\r\n").encode()
        body=prefix+data+f"\r\n--{boundary}--\r\n".encode()
        headers={"Content-Type":"multipart/form-data; boundary="+boundary}
        if self.key:headers["X-API-Key"]=self.key
        req=urllib.request.Request(self.url,data=body,headers=headers,method="POST")
        try:
            with urllib.request.build_opener(NoRedirect(),urllib.request.ProxyHandler({})).open(req,timeout=timeout) as r:
                raw=r.read(262145)
            if len(raw)>262144:raise ApiError("Oversized transcription")
            result=json.loads(raw)
        except (OSError,ValueError) as e:
            raise ApiError("Local speech recognition unavailable") from None
        text=result.get("text") if isinstance(result,dict) else None
        if not isinstance(text,str) or not text.strip():raise ApiError("No speech recognized")
        # Never reinterpret spoken text as a command or as markup.
        text="".join(c for c in text.strip() if c in "\n\t" or ord(c)>=32)
        if len(text)>12000:raise ApiError("Transcription exceeds limit")
        if not text.strip():raise ApiError("No speech recognized")
        return text

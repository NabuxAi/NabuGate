"""Public, bounded, local-only inference queue for Telegram.
No privileged tools, shared CRM data, or cloud fallbacks. Pending prompts are
held in memory only, bounded by capacity and TTL. No Telegram bodies logged.
"""
import hashlib
import base64
import json
import threading
import time
from collections import OrderedDict, deque

from telegram_bot import ApiError, SYSTEM, article, rich_article, http_json, message_prompt, sender_id
from rich_text import bounded_text, rich_and_legacy

MAX_WAITING = 24
DIRECT_TTL = 180
INLINE_TTL = 8
MAX_USERS = 1024

class LocalGateway:
    """Fixed private SSH tunnel; no credentials or fallback to paid APIs."""
    def answer(self, prompt, timeout):
        return self._answer({"role":"user","content":prompt[:4000]},timeout)

    def answer_image(self,prompt,image,timeout):
        from private_media import valid_photo_bytes
        if not valid_photo_bytes(image):raise ApiError("Invalid image")
        return self._answer({"role":"user","content":prompt[:1800],
                             "images":[base64.b64encode(image).decode("ascii")]},timeout)

    def _answer(self,message,timeout):
        result = http_json("http://127.0.0.1:18434/api/chat", {
            "model": "qwen3.5:4b",
            "messages": [{"role": "system", "content": SYSTEM},message],
            "stream": False, "think": False, "keep_alive": "2m",
            "options": {"num_ctx": 4096, "num_predict": 384 if timeout <= 8 else 1536, "temperature": 0.3}
        }, {}, timeout)
        msg = result.get("message") or {}
        text = msg.get("content")
        if not result.get("done") or not isinstance(text, str) or not text.strip():
            raise ApiError("Local model returned no answer")
        if result.get("done_reason")=="length":
            text=text.rstrip()+"\n\n… [Output limit reached]"
        return bounded_text(text)

class PublicQueuedBot:
    def __init__(self, tg, gateway, username, bot_id, start_worker=True):
        self.tg, self.gateway = tg, gateway
        self.username, self.bot_id = username, bot_id
        self.cv = threading.Condition(threading.RLock())
        self.direct = deque()
        self.inline = OrderedDict()
        self.cache = OrderedDict()
        self.rates = OrderedDict()
        self.running_user = None
        self.next_notice = 0
        self.worker = None
        if start_worker:
            self.worker = threading.Thread(target=self.work, daemon=True)
            self.worker.start()

    def reply(self, target, text):
        kind = target["kind"]
        if kind == "inline":
            return self.tg.call("answerInlineQuery", {
                "inline_query_id": target["id"],
                "results": [article(text)] if text else [],
                "is_personal": True, "cache_time": 0
            }, timeout=4)
        if kind == "guest":
            return self.tg.call("answerGuestQuery", {
                "guest_query_id": target["id"], "result": article(text)
            }, timeout=8)
        body = {"chat_id": target["chat"], "text": text[:3800],
                "reply_parameters": {"message_id": target["id"]},
                "link_preview_options": {"is_disabled": True}}
        if target.get("topic") is not None:
            body["message_thread_id"] = target["topic"]
        return self.tg.call("sendMessage", body, timeout=8)

    def rich_reply(self, target, text):
        kind=target["kind"]
        if kind in ("inline","guest"):
            method="answerInlineQuery" if kind=="inline" else "answerGuestQuery"
            body=({"inline_query_id":target["id"],"results":[rich_article(text)],"is_personal":True,"cache_time":0}
                  if kind=="inline" else {"guest_query_id":target["id"],"result":rich_article(text)})
            try:
                return self.tg.call(method,body,timeout=4 if kind=="inline" else 8)
            except ApiError as e:
                if str(e) not in ("HTTP 400","HTTP 404"):raise
                # One final answer only. Explicitly disclose fallback truncation.
                _,parts=rich_and_legacy(text)
                legacy=parts[0]
                if len(parts)>1:legacy+="\n… [Compatibility limit reached. Ask for the next part.]"
                result=article(text)
                result["input_message_content"]={"message_text":legacy,"parse_mode":"HTML","link_preview_options":{"is_disabled":True}}
                if kind=="inline":body["results"]=[result]
                else:body["result"]=result
                return self.tg.call(method,body,timeout=4 if kind=="inline" else 8)
        rich,parts=rich_and_legacy(text)
        body={"chat_id":target["chat"],"reply_parameters":{"message_id":target["id"]}}
        if target.get("topic") is not None:body["message_thread_id"]=target["topic"]
        try:
            return self.tg.call("sendRichMessage",{**body,"rich_message":rich},timeout=8)
        except ApiError as e:
            # Only retry a definitive rejection, never an ambiguous send.
            if str(e) not in ("HTTP 400","HTTP 404"):raise
        result=None
        for part in parts:
            result=self.tg.call("sendMessage",{**body,"text":part,"parse_mode":"HTML",
                "link_preview_options":{"is_disabled":True}},timeout=8)
        return result

    def safe_reply(self, target, text):
        try:
            self.reply(target, text)
        except Exception:
            # In particular, expired inline/guest IDs must not be retried.
            pass

    def allowed_rate(self, uid, now, charge=True):
        rates = self.rates.get(uid, deque())
        while rates and rates[0] < now - 60:
            rates.popleft()
        self.rates[uid] = rates
        self.rates.move_to_end(uid)
        while len(self.rates) > MAX_USERS:
            self.rates.popitem(last=False)
        if len(rates) >= 4:
            return False
        if charge:
            rates.append(now)
        return True

    def dispatch(self, update):
        inline = "inline_query" in update
        guest = "guest_message" in update
        obj = update.get("inline_query" if inline else "guest_message" if guest else "message")
        if not isinstance(obj, dict) or obj.get("sender_chat"):
            return
        uid = sender_id(obj)
        if uid is None:
            return
        now = time.monotonic()
        if inline:
            qid = obj.get("id")
            if not isinstance(qid, str):
                return
            target = {"kind": "inline", "id": qid}
            prompt = str(obj.get("query") or "").strip()[:256]
            if not prompt:
                with self.cv:
                    self.inline.pop(uid, None)
                return
        else:
            prompt = message_prompt(obj, self.username, guest, self.bot_id)
            if prompt is None:
                return
            if guest:
                if not isinstance(obj.get("guest_query_id"), str):
                    return
                target = {"kind": "guest", "id": obj["guest_query_id"]}
            else:
                chat, mid = (obj.get("chat") or {}).get("id"), obj.get("message_id")
                if type(chat) is not int or type(mid) is not int or mid <= 0:
                    return
                target = {"kind": "message", "chat": chat, "id": mid}
                if obj.get("is_topic_message") and type(obj.get("message_thread_id")) is int:
                    target["topic"] = obj["message_thread_id"]
            prompt = (prompt or "Explain how to ask NabuGate a question.")[:4000]
        reply = None
        with self.cv:
            # Personal inline cache. Hash prompt to avoid retaining duplicate text.
            key = (uid, hashlib.sha256(prompt.encode("utf8")).hexdigest())
            item = self.cache.get(key) if inline else None
            if item and now - item[0] < 90:
                self.inline.pop(uid, None)
                reply = item[1]
            elif inline:
                if uid in self.inline:
                    self.inline[uid] = (uid, target, prompt, now, key)
                elif (len(self.direct) + len(self.inline) < MAX_WAITING
                      and self.allowed_rate(uid, now, charge=False)):
                    self.inline[uid] = (uid, target, prompt, now, key)
                else:
                    return
                self.cv.notify()
                return
            else:
                self.inline.pop(uid, None)
                if (len(self.direct) + len(self.inline) >= MAX_WAITING
                    or uid == self.running_user or any(j[0] == uid for j in self.direct)
                    or not self.allowed_rate(uid, now)):
                    # Bound overload notifications too: never turn a public
                    # endpoint into a flood of outgoing messages.
                    if now < self.next_notice:
                        return
                    self.next_notice = now + 2
                    reply = "NabuGate is busy. Please retry in a moment."
                else:
                    self.direct.append((uid, target, prompt, now, key))
                    self.cv.notify()
                    return
        if reply is not None:
            if inline and reply:
                try:self.rich_reply(target,reply)
                except Exception:pass
            else:self.safe_reply(target,reply)

    def take(self, block=True):
        with self.cv:
            while True:
                now = time.monotonic()
                # Superseded or expired inline requests are not replayed.
                for uid, job in list(self.inline.items()):
                    if now - job[3] > INLINE_TTL:
                        self.inline.pop(uid, None)
                if self.direct:
                    job = self.direct.popleft()
                else:
                    ready = next((u for u,j in self.inline.items() if now-j[3]>=0.65), None)
                    if ready is None:
                        if not block:
                            return None
                        self.cv.wait(0.65 if self.inline else None)
                        continue
                    job = self.inline.pop(ready)
                    if not self.allowed_rate(ready, now):
                        continue
                self.running_user = job[0]
                return job

    def process_one(self, block=True):
        job = self.take(block)
        if job is None:
            return False
        uid,target,prompt,received,key = job
        inline = target["kind"] == "inline"
        ttl = INLINE_TTL if inline else DIRECT_TTL
        try:
            remaining = ttl - (time.monotonic() - received)
            if remaining < 1:
                if not inline:
                    self.safe_reply(target, "The request expired in the queue. Please send it again.")
                return True
            try:
                text = self.gateway.answer(prompt, min(4.5 if inline else 60, remaining))
            except Exception:
                text = "" if inline else "The local AI is temporarily unavailable. Please retry."
            with self.cv:
                if inline and text:
                    self.cache[key] = (time.monotonic(), text)
                    self.cache.move_to_end(key)
                    while len(self.cache) > 64:
                        self.cache.popitem(last=False)
                newer = inline and uid in self.inline
            if not newer and time.monotonic()-received <= ttl:
                if inline and text:
                    try:self.rich_reply(target,text)
                    except Exception:pass
                else:self.safe_reply(target,text)
        finally:
            with self.cv:
                self.running_user = None
        return True

    def work(self):
        while True:
            try:
                self.process_one()
            except Exception:
                time.sleep(1)

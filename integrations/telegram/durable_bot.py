"""Redis-backed public bot. Direct jobs survive process and Redis restarts."""
import logging
import threading
import time

from public_queue import PublicQueuedBot
from telegram_bot import message_prompt, sender_id
from redis_queue import QueueError, RedisQueue

LOG=logging.getLogger("nabugate-telegram")

ACCOUNT_COMMANDS={"/link","/confirm","/unlink","/status","/models","/model","/chats","/chat","/new"}

class DurablePublicBot(PublicQueuedBot):
    durable=True

    def __init__(self,tg,gateway,username,bot_id,queue,accounts=None,start_worker=True):
        super().__init__(tg,gateway,username,bot_id,start_worker=False)
        self.queue=queue
        self.accounts=accounts
        if start_worker:
            self.worker=threading.Thread(target=self.work,daemon=True)
            self.worker.start()

    def dispatch(self,update):
        if "inline_query" in update:
            # Never consume account/history or paid models in typing previews.
            q=update["inline_query"]
            if not isinstance(q,dict):return
            if str(q.get("query","")).strip().startswith(("/use ","/link","/chats","/chat ","/model")):
                return
            if self.queue.depth()==0:
                super().dispatch(update)
            return
        guest="guest_message" in update
        msg=update.get("guest_message" if guest else "message")
        if not isinstance(msg,dict) or msg.get("sender_chat"):return
        uid=sender_id(msg)
        if uid is None:return
        prompt=message_prompt(msg,self.username,guest,self.bot_id)
        if prompt is None:return
        if guest:
            if not isinstance(msg.get("guest_query_id"),str):return
            target={"kind":"guest","id":msg["guest_query_id"]}
        else:
            chat=msg.get("chat") or {}
            mid=msg.get("message_id")
            if type(chat.get("id")) is not int or type(mid) is not int or mid<=0:return
            target={"kind":"message","id":mid,"chat":chat["id"],
                    "private":chat.get("type")=="private" and chat["id"]==uid}
            if msg.get("is_topic_message") and type(msg.get("message_thread_id")) is int:
                target["topic"]=msg["message_thread_id"]
        # Start/help are deterministic, never passed to an inference model.
        # In particular, /start deep-link data must not become a model prompt.
        raw = str(msg.get("text") or "").strip()
        first = raw.split(None, 1)[0].lower() if raw else ""
        if target.get("private") and first in (
                "/start", "/help", "/start@" + self.username.lower(),
                "/help@" + self.username.lower()):
            target["welcome"] = True
            lang = str((msg.get("from") or {}).get("language_code") or "en")
            target["lang"] = lang.split("-",1)[0].lower()[:8]
            prompt = "Welcome"
        if guest and not prompt.strip():
            prompt = "Ask what help is needed, in the caller's language."
        prompt=(prompt or "Explain how to ask NabuGate a question.")[:4000]
        with self.cv:
            self.inline.pop(uid,None)
            if not self.allowed_rate(uid,time.monotonic(),charge=False):
                result="rate"
            else:
                result=self.queue.enqueue(uid,target,prompt,update.get("update_id"))
                if result=="accepted":
                    self.allowed_rate(uid,time.monotonic())
                    if guest:
                        LOG.info("Guest request accepted")
        if result in ("busy","full","rate"):
            with self.cv:
                now=time.monotonic()
                if now<self.next_notice:return
                self.next_notice=now+2
            self.safe_reply(target,"NabuGate queue is busy. Please retry after your previous request completes.")
        elif result not in ("accepted","duplicate"):
            raise QueueError("unexpected enqueue result")

    def process_direct(self):
        job=self.queue.claim()
        if not job:return False
        uid=job["uid"]
        target,prompt=job["target"],job["prompt"]
        with self.cv:
            self.running_user=uid
        try:
            remaining=job["expires"]-time.time()
            if target["kind"]=="business_text":
                if remaining<1:
                    self.queue.finish_business(job,"expired","")
                    return True
                self.queue.mark(job,"local-running")
                try:
                    answer=self.gateway.answer(prompt,min(60,remaining))
                except Exception:
                    self.queue.finish_business(job,"failed","")
                    return True
                if time.time()>=job["expires"]:
                    self.queue.finish_business(job,"expired","")
                else:
                    self.queue.finish_business(job,"ready",answer)
                return True
            if remaining<1:
                self.queue.finish(job,"expired")
                return True
            private=bool(target.get("private"))
            command=prompt.split(None,1)[0].lower() if prompt.strip() else ""
            # Account turns may bill or save state. Do not replay those after
            # a crash. Local inference without a linked account is replayable.
            linked=self.accounts is not None and (private or prompt.startswith("/use "))
            self.queue.mark(job,"linked-running" if linked else "local-running")
            try:
                if target.get("welcome") and private:
                    answer = {
                        "fa": "به NabuGate خوش آمدید!\n\nسؤال خود را همین‌جا بفرستید. پاسخ‌ها با مدل Qwen محلی و صف پایدار پردازش می‌شوند.\nدر گفتگوهای دیگر نیز @"+self.username+" و درخواست خود را بنویسید.\nاتصال حساب NabuGate هنوز فعال نشده است.",
                        "ar": "مرحباً بك في NabuGate!\n\nأرسل سؤالك هنا. يستخدم البوت نموذج Qwen المحلي وقائمة انتظار دائمة.\nيمكنك أيضاً كتابة @"+self.username+" في محادثات أخرى.\nربط حساب NabuGate غير متاح حالياً."
                    }.get(target.get("lang"), "Welcome to NabuGate!\n\nSend your question here to use local Qwen through the persistent queue. Type @"+self.username+" followed by your request in another chat for inline results.\nNabuGate account linking is not available yet.")
                elif command in ACCOUNT_COMMANDS:
                    if not private:
                        answer="Manage your account in the private bot chat."
                    elif self.accounts:
                        answer=self.accounts.command(uid,prompt)
                    else:
                        answer="Account linking is not available yet. Local Qwen is available."
                elif self.accounts and (private or prompt.startswith("/use ")):
                    answer=self.accounts.answer(uid,prompt,self.gateway,min(60,remaining),private)
                else:
                    answer=self.gateway.answer(prompt,min(60,remaining))
            except Exception:
                # A timed-out paid/account operation is ambiguous, not safe to
                # repeat. For local work, a failure response is explicit.
                if linked:
                    self.queue.finish(job,"needs_review")
                    return True
                answer="Local AI temporarily unavailable. Please retry."
            if time.time()>=job["expires"]:
                self.queue.finish(job,"expired")
                return True
            self.queue.mark(job,"sending")
            try:
                self.reply(target,answer)
            except Exception:
                if target["kind"]=="guest":
                    LOG.warning("Guest reply delivery not confirmed")
                self.queue.finish(job,"needs_review")
                return True
            self.queue.finish(job,"delivered")
            if target["kind"]=="guest":
                LOG.info("Guest reply delivered")
            return True
        finally:
            with self.cv:self.running_user=None

    def work(self):
        while True:
            try:
                if self.process_direct():continue
                if self.process_one(False):continue
                time.sleep(.2)
            except Exception:
                # Recheck pending claims after transient queue disconnect.
                self.queue.recovering=True
                time.sleep(2)

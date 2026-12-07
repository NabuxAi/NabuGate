"""Redis-backed public bot. Direct jobs survive process and Redis restarts."""
import logging
import math
import re
import threading
import time

from public_queue import PublicQueuedBot
from telegram_bot import message_prompt, sender_id
from redis_queue import QueueError, RedisQueue
from personal_state import parse_command, is_private, COMMANDS
from private_media import selected_photo, photo_prompt, valid_id

LOG=logging.getLogger("nabugate-telegram")

ACCOUNT_COMMANDS={"/link","/confirm","/unlink","/status","/models","/model","/chats","/chat","/new"}

def queue_notice(info,lang):
    status=info["status"]
    seconds=max(1,info.get("estimated_seconds",20))
    pos=info.get("position",1)
    mins=math.ceil(seconds/60)
    if lang=="fa":
        eta=f"{seconds} ثانیه" if seconds<60 else f"{mins} دقیقه"
        if status=="accepted":
            return f"✅ درخواستت در صف ثبت شد. نوبت: {pos} | زمان تقریبی پاسخ: {eta}. نیازی به ارسال مجدد نیست."
        return {
            "limit":"حداکثر ۸ درخواست هم‌زمان ثبت شده است. پس از تکمیل یکی از آن‌ها دوباره درخواست بده.",
            "full":"صف به ظرفیت نهایی رسیده؛ درخواست جدید ثبت نشد. کمی بعد دوباره امتحان کن.",
            "rate":"تعداد درخواست‌ها در یک دقیقه بیش از حد مجاز است؛ درخواست جدید ثبت نشد.",
            "deadline":"زمان تخمینی از مهلت پاسخ بیشتر است؛ درخواست ثبت نشد. کمی بعد دوباره امتحان کن.",
            "expired":"مهلت این درخواست در صف تمام شد. لطفاً آن را دوباره ارسال کن."
        }[status]
    if lang=="ar":
        eta=f"{seconds} ثانية" if seconds<60 else f"{mins} دقيقة"
        if status=="accepted":
            return f"✅ تم تسجيل طلبك في قائمة الانتظار. الترتيب: {pos} | الوقت التقريبي للرد: {eta}. لا حاجة لإعادة الإرسال."
        return {
            "limit":"لديك ٨ طلبات قيد الانتظار. حاول مجدداً بعد اكتمال أحدها.",
            "full":"قائمة الانتظار ممتلئة؛ لم يسجل الطلب. حاول لاحقاً.",
            "rate":"تجاوزت الحد المسموح للطلبات في الدقيقة؛ لم يسجل الطلب.",
            "deadline":"الوقت المتوقع يتجاوز مهلة الرد؛ لم يسجل الطلب. حاول لاحقاً.",
            "expired":"انتهت مهلة هذا الطلب في قائمة الانتظار. يرجى إرساله مجدداً."
        }[status]
    eta=f"{seconds} seconds" if seconds<60 else f"{mins} min"
    if status=="accepted":
        return f"✅ Request queued. Position: {pos} | Estimated response: {eta}. No need to resend."
    return {
        "limit":"You have 8 outstanding requests. Submit another after one completes.",
        "full":"The queue is at capacity; this request was not queued. Try again shortly.",
        "rate":"The per-minute request limit was reached; this request was not queued.",
        "deadline":"Estimated processing would exceed the response deadline; this request was not queued. Try again shortly.",
        "expired":"This request expired in the queue. Please send it again."
    }[status]

class DurablePublicBot(PublicQueuedBot):
    durable=True

    def __init__(self,tg,gateway,username,bot_id,queue,accounts=None,start_worker=True,personal=None):
        super().__init__(tg,gateway,username,bot_id,start_worker=False)
        self.queue=queue
        self.accounts=accounts
        self.personal=personal
        if start_worker:
            self.worker=threading.Thread(target=self.work,daemon=True)
            self.worker.start()

    def dispatch(self,update):
        if "inline_query" in update:
            # Never consume account/history or paid models in typing previews.
            q=update["inline_query"]
            if not isinstance(q,dict):return
            raw_query=str(q.get("query","")).strip()
            if parse_command(raw_query,self.username) or raw_query.startswith(("/use ","/link","/chats","/chat ","/model")):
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
        local_command=parse_command(raw,self.username)
        if local_command and self.personal is not None and not (local_command[0]=="/new" and self.accounts is not None):
            if not is_private(uid,target):
                # Never expose or modify personal state in public/Desk/guest chats.
                if guest or "@"+self.username.lower() in raw.lower():
                    self.safe_reply(target,"Personal commands are available only in the private NabuGate bot chat.")
                return
            target["personal_command"]=local_command[0]
            prompt=local_command[1] or " "

        if target.get("private") and first in (
                "/start", "/help", "/start@" + self.username.lower(),
                "/help@" + self.username.lower()):
            target["welcome"] = True
            lang = str((msg.get("from") or {}).get("language_code") or "en")
            target["lang"] = lang.split("-",1)[0].lower()[:8]
            prompt = "Welcome"
        if guest and not prompt.strip():
            prompt = "Ask what help is needed, in the caller's language."
        lang=str((msg.get("from") or {}).get("language_code") or "en").split("-",1)[0].lower()
        if is_private(uid,target) and not local_command and not target.get("welcome") and first not in ACCOUNT_COMMANDS:
            photo=selected_photo(msg)
            if photo is False:
                self.safe_reply(target,{"fa":"لطفاً عکس کوچک‌تر (حداکثر ۲ مگابایت) بفرست.",
                    "ar":"أرسل صورة أصغر (حتى ٢ ميغابايت)."}.get(lang,"Please send a smaller photo (up to 2 MB)."))
                return
            if photo:
                target["photo_id"]=photo
                prompt=photo_prompt(msg,lang)
            elif any(k in msg for k in ("voice","audio","video","video_note","document")):
                self.safe_reply(target,{"fa":"فعلاً متن و عکس در چت خصوصی قابل پردازش‌اند. صوت، ویدیو و فایل هنوز فعال نشده‌اند.",
                    "ar":"يدعم المساعد النص والصور حالياً. الصوت والفيديو والملفات غير مفعلة بعد."}.get(lang,"Private text and photos are supported. Audio, video and documents are not enabled yet."))
                return
        prompt=(prompt or "Explain how to ask NabuGate a question.")[:4000]
        if lang not in ("fa","ar") and re.search(r"[پچژگکی]",prompt):
            lang="fa"
        if target["kind"]=="message":
            target["notice_lang"]=lang
        with self.cv:
            self.inline.pop(uid,None)
            info=self.queue.enqueue(uid,target,prompt,update.get("update_id"))
            result=info["status"]
            if result=="accepted":
                if guest:
                    # Telegram guest queries allow only one final answer.
                    LOG.info("Guest request accepted")
                else:
                    self.safe_reply(target,queue_notice(info,lang))
                return
            if result=="duplicate":
                return
            if result not in ("limit","full","rate","deadline"):
                raise QueueError("unexpected enqueue result")
            now=time.monotonic()
            if now<self.next_notice:return
            self.next_notice=now+2
        self.safe_reply(target,queue_notice(info,lang))

    def expire(self,job):
        target=job["target"]
        if target["kind"]=="message":
            self.queue.mark(job,"sending")
            self.safe_reply(target,queue_notice({"status":"expired"},target.get("notice_lang","en")))
        self.queue.finish(job,"expired")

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
                    answer=self.gateway.answer(prompt,min(90,max(1,remaining-5)))
                except Exception:
                    self.queue.finish_business(job,"failed","")
                    return True
                if time.time()>=job["expires"]:
                    self.queue.finish_business(job,"expired","")
                else:
                    self.queue.finish_business(job,"ready",answer)
                return True
            if remaining<1:
                self.expire(job)
                return True
            private=is_private(uid,target)
            personal_command=target.get("personal_command") if private and self.personal is not None else None
            remember=False
            plain=False
            success=False
            original_prompt=prompt
            command=prompt.split(None,1)[0].lower() if prompt.strip() else ""
            # Account turns may bill or save state. Do not replay those after
            # a crash. Local inference without a linked account is replayable.
            photo_id=target.get("photo_id") if private else None
            linked=self.accounts is not None and not photo_id and (private or prompt.startswith("/use "))
            self.queue.mark(job,"linked-running" if linked else "local-running")
            try:
                if personal_command in COMMANDS:
                    answer=self.personal.command(uid,personal_command,prompt.strip(),job.get("update_id"),target.get("notice_lang","en"))
                    plain=True
                elif target.get("welcome") and private:
                    answer = {
                        "fa": "به NabuGate خوش آمدید!\n\nسؤال خود را همین‌جا بفرستید. پاسخ‌ها با مدل Qwen محلی و صف پایدار پردازش می‌شوند.\nبرای Inline در گفتگوهای دیگر @"+self.username+" و سؤال را بنویسید. برای تگ و پاسخ در چت شخصی، حساب خود را در https://desk.nabuxai.com به NabuDesk متصل و گفتگوهای مجاز را انتخاب کنید.\nنمونه: خلاصه کن، ترجمه کن، بازنویسی کن یا یک برنامه قدم‌به‌قدم بنویس.\nاتصال حساب NabuGate هنوز فعال نشده است.",
                        "ar": "مرحباً بك في NabuGate!\n\nأرسل سؤالك هنا. يستخدم البوت نموذج Qwen المحلي وقائمة انتظار دائمة.\nللنتائج المضمنة اكتب @"+self.username+" وسؤالك. لاستخدام المساعد داخل محادثاتك الخاصة اربط حسابك بـ NabuDesk عبر https://desk.nabuxai.com وحدد المحادثات المسموح بها.\nربط حساب NabuGate غير متاح حالياً."
                    }.get(target.get("lang"), "Welcome to NabuGate!\n\nSend your question here to use local Qwen through the persistent queue. Type @"+self.username+" followed by your request in another chat for inline results. To invoke the assistant directly in your other private chats, connect your own Telegram account to NabuDesk at https://desk.nabuxai.com and choose allowed chats.\nTry: summarize, translate, rewrite, or make a step-by-step plan.\nNabuGate account linking is not available yet.")
                    answer+="\n\n"+{"fa":"در همین چت خصوصی عکس بفرست یا روی عکس ریپلای کن. تحلیل با Qwen محلی انجام می‌شود و عکس در حافظه شخصی ثبت نمی‌شود.",
                        "ar":"أرسل صورة في هذه المحادثة الخاصة أو رد عليها. يتم تحليلها بواسطة Qwen المحلي ولا تحفظ في الذاكرة الشخصية."}.get(target.get("lang"),"Send a photo in this private chat or reply to one. Local Qwen analyzes it; the image is not saved in personal memory.")
                    if self.personal is not None:
                        answer+="\n\n"+self.personal.command(uid,"/settings","",job.get("update_id"),target.get("lang","en"))
                elif command in ACCOUNT_COMMANDS:
                    if not private:
                        answer="Manage your account in the private bot chat."
                    elif self.accounts:
                        answer=self.accounts.command(uid,prompt)
                    else:
                        answer="Account linking is not available yet. Local Qwen is available."
                elif photo_id:
                    if not valid_id(photo_id):raise ValueError("Invalid photo reference")
                    image=self.tg.download_photo(photo_id)
                    budget=job["expires"]-time.time()-5
                    if budget<1:raise ValueError("Photo expired")
                    answer=self.gateway.answer_image(prompt,image,min(90,budget))
                    del image
                    # Media and media-derived responses never enter personal history.
                elif self.accounts and (private or prompt.startswith("/use ")):
                    answer=self.accounts.answer(uid,prompt,self.gateway,min(60,remaining),private)
                else:
                    if private and self.personal is not None:
                        prompt,remember=self.personal.context(uid,prompt)
                    answer=self.gateway.answer(prompt,min(90,max(1,remaining-5)))
                    success=True
            except Exception:
                # A timed-out paid/account operation is ambiguous, not safe to
                # repeat. For local work, a failure response is explicit.
                if linked:
                    self.queue.finish(job,"needs_review")
                    return True
                answer=("Personal storage temporarily unavailable. Please retry." if personal_command in COMMANDS
                        else "Local AI temporarily unavailable. Please retry.")
            if time.time()>=job["expires"]:
                self.expire(job)
                return True
            self.queue.mark(job,"sending")
            try:
                if plain:
                    # Notes/tasks are user data, not markup. Split conservatively.
                    for part in (answer[i:i+1700] for i in range(0,len(answer),1700)):
                        self.reply(target,part)
                elif target.get("welcome") or command in ACCOUNT_COMMANDS:
                    self.reply(target,answer)
                else:
                    self.rich_reply(target,answer)
            except Exception:
                if target["kind"]=="guest":
                    LOG.warning("Guest reply delivery not confirmed")
                self.queue.finish(job,"needs_review")
                return True
            if private and remember and success:
                try:self.personal.record(uid,job.get("update_id"),original_prompt,answer)
                except Exception:LOG.warning("Private context could not be saved")
            self.queue.finish(job,"delivered")
            if target["kind"]=="guest":
                LOG.info("Guest reply delivered")
            return True
        finally:
            with self.cv:self.running_user=None

    def work(self):
        while True:
            try:
                if self.personal is not None:
                    try:self.personal.cleanup()
                    except Exception:LOG.warning("Personal storage cleanup unavailable")
                if self.process_direct():continue
                if self.process_one(False):continue
                time.sleep(.2)
            except Exception:
                # Recheck pending claims after transient queue disconnect.
                self.queue.recovering=True
                time.sleep(2)

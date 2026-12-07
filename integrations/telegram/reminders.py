"""Bounded, explicit private reminders. Only local SQLite + the Telegram bot."""
import datetime as dt
import logging
import re
import time
from zoneinfo import ZoneInfo, ZoneInfoNotFoundError

LOG=logging.getLogger("nabugate-telegram")
DAY=86400
HORIZON=29*DAY
COMMANDS={"/remind","/reminders","/cancel_reminder","/timezone"}
MAX_PENDING=10
MAX_ROWS=100
DIGITS=str.maketrans("۰۱۲۳۴۵۶۷۸۹٠١٢٣٤٥٦٧٨٩","01234567890123456789")
def tr(lang,en,fa,ar):
    return fa if lang=="fa" else ar if lang=="ar" else en

def init(db):
    db.executescript("""
    CREATE TABLE IF NOT EXISTS reminder_zones(
      uid INTEGER PRIMARY KEY REFERENCES profile(uid) ON DELETE CASCADE,
      zone TEXT NOT NULL
    );
    CREATE TABLE IF NOT EXISTS reminders(
      uid INTEGER NOT NULL REFERENCES profile(uid) ON DELETE CASCADE,
      id INTEGER NOT NULL, text TEXT NOT NULL, due INTEGER NOT NULL,
      created INTEGER NOT NULL, until_at INTEGER NOT NULL,
      zone TEXT NOT NULL, daily TEXT NOT NULL, lang TEXT NOT NULL,
      state TEXT NOT NULL, last_status TEXT NOT NULL DEFAULT '',
      PRIMARY KEY(uid,id)
    );
    CREATE INDEX IF NOT EXISTS reminder_due ON reminders(state,due);
    """)
def zone_for(db,uid):
    row=db.execute("SELECT zone FROM reminder_zones WHERE uid=?",(uid,)).fetchone()
    return row[0] if row else "UTC"

def local_stamp(day,hhmm,zone):
    # Reject a nonexistent DST clock time; select the first occurrence for
    # ambiguous times. The round-trip catches gaps.
    naive=dt.datetime.combine(day,dt.time.fromisoformat(hhmm))
    z=ZoneInfo(zone)
    value=naive.replace(tzinfo=z,fold=0)
    stamp=int(value.timestamp())
    if dt.datetime.fromtimestamp(stamp,z).replace(tzinfo=None)!=naive:
        raise ValueError("Nonexistent local time")
    return stamp

def next_daily(now,hhmm,zone):
    day=dt.datetime.fromtimestamp(now,ZoneInfo(zone)).date()
    for i in range(4):
        try:stamp=local_stamp(day+dt.timedelta(days=i),hhmm,zone)
        except ValueError:continue
        if stamp>now:return stamp
    raise ValueError("No valid next daily time")

def display(stamp,zone):
    return dt.datetime.fromtimestamp(stamp,ZoneInfo(zone)).strftime("%Y-%m-%d %H:%M %z")+" ("+zone+")"

def parse_schedule(arg,zone,now):
    arg=arg.strip()
    # Normalize only the schedule, not the user's reminder text.
    m=re.fullmatch(r"([0-9۰-۹٠-٩]{1,6})([mhd])\s+(.+)",arg,re.S|re.I)
    if m:
        due=now+int(m[1].translate(DIGITS))*{"m":60,"h":3600,"d":DAY}[m[2].lower()]
        return due,"",m[3].strip()
    m=re.fullmatch(r"daily\s+([0-9۰-۹٠-٩]{2}:[0-9۰-۹٠-٩]{2})\s+(.+)",arg,re.S|re.I)
    if m:
        hhmm=m[1].translate(DIGITS)
        if not re.fullmatch(r"(?:[01]\d|2[0-3]):[0-5]\d",hhmm):raise ValueError()
        return next_daily(now+59,hhmm,zone),hhmm,m[2].strip()
    m=re.fullmatch(r"([0-9۰-۹٠-٩]{4}-[0-9۰-۹٠-٩]{2}-[0-9۰-۹٠-٩]{2})\s+([0-9۰-۹٠-٩]{2}:[0-9۰-۹٠-٩]{2})\s+(.+)",arg,re.S)
    if m:
        date=dt.date.fromisoformat(m[1].translate(DIGITS))
        hhmm=m[2].translate(DIGITS)
        if not re.fullmatch(r"(?:[01]\d|2[0-3]):[0-5]\d",hhmm):raise ValueError()
        return local_stamp(date,hhmm,zone),"",m[3].strip()
    raise ValueError("Invalid schedule")

def command(db,uid,cmd,arg,ident,lang,now,enabled,secret):
    t=lambda en,fa,ar:tr(lang,en,fa,ar)
    if not enabled:
        return t("Enable private memory first with /memory on. Reminders are stored on Nabux and sent only to this private chat.",
                 "اول /memory on را بزن. یادآوری‌ها روی Nabux ذخیره و فقط به چت خصوصی خودت ارسال می‌شوند.",
                 "فعّل الذاكرة أولاً عبر /memory on. ترسل التذكيرات لهذه المحادثة الخاصة فقط.")
    zone=zone_for(db,uid)
    if cmd=="/timezone":
        if not arg:return f"{zone}\n/timezone Asia/Muscat"
        try:
            if len(arg)>80 or not re.fullmatch(r"[A-Za-z0-9_+/-]+",arg):raise ValueError()
            z=ZoneInfo(arg)
            if arg.startswith(("/", "posix/", "right/")) or ".." in arg:raise ValueError()
        except (ValueError,ZoneInfoNotFoundError):
            return t("Use a valid IANA timezone, e.g. Asia/Muscat.","نام منطقه زمانی معتبر وارد کن؛ مثلاً Asia/Muscat.","استخدم منطقة زمنية صحيحة مثل Asia/Muscat.")
        db.execute("INSERT INTO reminder_zones VALUES(?,?) ON CONFLICT(uid) DO UPDATE SET zone=excluded.zone",(uid,z.key))
        return t(f"Timezone set to {z.key} for new reminders. Existing schedules are unchanged.",f"منطقه زمانی یادآوری‌های جدید: {z.key}؛ زمان‌بندی‌های قبلی تغییر نکردند.",f"المنطقة الزمنية للتذكيرات الجديدة: {z.key}. التذكيرات السابقة لم تتغير.")
    if cmd=="/remind":
        old=db.execute("SELECT due,zone,state FROM reminders WHERE uid=? AND id=?",(uid,ident)).fetchone()
        if old:return f"#{ident} · {old[2]} · {display(old[0],old[1])}"
        helptext=t(f"Use /remind 30m text, /remind 2026-12-08 09:00 text, or /remind daily 09:00 text. Timezone: {zone}. Range: 1 minute to 29 days; daily reminders stop after 29 days.",
                   f"نمونه: /remind 30m متن یا /remind 2026-12-08 09:00 متن یا /remind daily 09:00 متن. منطقه زمانی: {zone}. بازه ۱ دقیقه تا ۲۹ روز؛ تکرار روزانه پس از ۲۹ روز متوقف می‌شود.",
                   f"مثال: /remind 30m نص أو /remind 2026-12-08 09:00 نص أو /remind daily 09:00 نص. المنطقة: {zone}. من دقيقة إلى ٢٩ يوماً؛ التكرار اليومي ينتهي بعد ٢٩ يوماً.")
        try:due,daily,text=parse_schedule(arg,zone,now)
        except (ValueError,OverflowError,ZoneInfoNotFoundError):return helptext
        if not now+60<=due<=now+HORIZON:
            return helptext
        if not text or len(text)>300 or secret.search(text):
            return t("Enter up to 300 characters without passwords or keys.","حداکثر ۳۰۰ کاراکتر و بدون رمز یا کلید وارد کن.","أدخل حتى ٣٠٠ حرف دون كلمات مرور أو مفاتيح.")
        count=db.execute("SELECT count(*) FROM reminders WHERE uid=? AND state IN ('pending','sending')",(uid,)).fetchone()[0]
        total=db.execute("SELECT count(*) FROM reminders WHERE uid=?",(uid,)).fetchone()[0]
        if count>=MAX_PENDING or total>=MAX_ROWS:
            return t("Reminder capacity reached (10 active, 100 records per 30 days). Cancel an active reminder if possible.",
                     "سقف یادآوری پر است (۱۰ فعال، ۱۰۰ رکورد در ۳۰ روز). در صورت امکان یکی از موارد فعال را لغو کن.",
                     "وصلت للحد الأقصى (١٠ نشطة، ١٠٠ سجل خلال ٣٠ يوماً). ألغِ تذكيراً نشطاً إن أمكن.")
        db.execute("INSERT INTO reminders(uid,id,text,due,created,until_at,zone,daily,lang,state) VALUES(?,?,?,?,?,?,?,?,?,'pending')",
                   (uid,ident,text,due,now,now+HORIZON,zone,daily,lang if lang in ("fa","ar") else "en"))
        when=display(due,zone)
        recurrence=t(" (daily, up to 29 days)"," (روزانه، حداکثر ۲۹ روز)"," (يومياً، حتى ٢٩ يوماً)") if daily else ""
        return t(f"🔔 Reminder #{ident} scheduled for {when}{recurrence}. {text}\n/cancel_reminder {ident}",
                 f"🔔 یادآوری شماره {ident} برای {when}{recurrence} ثبت شد.\n{text}\n/cancel_reminder {ident}",
                 f"🔔 تم جدولة التذكير #{ident} في {when}{recurrence}.\n{text}\n/cancel_reminder {ident}")
    if cmd=="/reminders":
        rows=db.execute("""SELECT id,text,due,zone,daily,state,last_status FROM reminders
                         WHERE uid=? AND created>? ORDER BY state!='pending',due DESC LIMIT 20""",(uid,now-30*DAY)).fetchall()
        if not rows:return t("No reminders.","یادآوری‌ای ثبت نشده است.","لا توجد تذكيرات.")
        names={
            "fa":{"pending":"فعال","sent":"ارسال شد","cancelled":"لغو شد","failed":"ناموفق","uncertain":"ارسال نامطمئن","missed":"از دست رفته","sending":"در حال ارسال"},
            "ar":{"pending":"نشط","sent":"تم الإرسال","cancelled":"ألغي","failed":"فشل","uncertain":"غير مؤكد","missed":"فات الموعد","sending":"جار الإرسال"}}
        return t("Your reminders (up to 20 recent):","یادآوری‌های تو (تا ۲۰ مورد اخیر):","تذكيراتك (آخر ٢٠):")+"\n\n"+"\n\n".join(
            f"#{i} · {names.get(lang,{}).get(state,state)} · {display(due,z)}"+(f" · daily {daily}" if daily else "")+
            (f" · {names.get(lang,{}).get(last,last)}" if last and state=="pending" else "")+"\n"+text for i,text,due,z,daily,state,last in rows)
    if cmd=="/cancel_reminder":
        if arg.lower()=="all":
            n=db.execute("UPDATE reminders SET state='cancelled' WHERE uid=? AND state='pending'",(uid,)).rowcount
        else:
            try:
                i=int(arg.translate(DIGITS))
                if not 0<=i<=9223372036854775807:raise ValueError()
            except ValueError:return t("Use /cancel_reminder ID or all.","از /cancel_reminder شماره یا all استفاده کن.","استخدم /cancel_reminder رقم أو all.")
            n=db.execute("UPDATE reminders SET state='cancelled' WHERE uid=? AND id=? AND state='pending'",(uid,i)).rowcount
        return t(f"Cancelled {n} pending reminder(s).",f"{n} یادآوری فعال لغو شد.",f"ألغي {n} من التذكيرات النشطة.")
    raise ValueError("Unknown reminder command")

def advance(db,row,now,status):
    uid,ident,text,due,zone,daily,lang,until_at=row
    # A definitively failed or ambiguous send stops recurrence, so it cannot
    # silently spam or continue after access was lost.
    if daily and status in ("sent","missed"):
        try:nxt=next_daily(max(now,due),daily,zone)
        except (ValueError,ZoneInfoNotFoundError):nxt=until_at+1
        if nxt<=until_at:
            db.execute("UPDATE reminders SET due=?,state='pending',last_status=? WHERE uid=? AND id=? AND state='sending'",(nxt,status,uid,ident))
            return
    db.execute("UPDATE reminders SET state=?,last_status=? WHERE uid=? AND id=? AND state='sending'",(status,status,uid,ident))

def deliver_due(personal,tg):
    # Exactly one adapter process. Claim durably BEFORE the external send.
    # Shared lock serializes cancellation/opt-out with sending; never send
    # to a group, an arbitrary destination, or a model-selected recipient.
    with personal.lock:
        now=int(personal.clock())
        with personal.db() as db:
            db.execute("BEGIN IMMEDIATE")
            db.execute("UPDATE reminders SET state='uncertain',last_status='uncertain' WHERE state='sending'")
            row=db.execute("""SELECT r.uid,r.id,r.text,r.due,r.zone,r.daily,r.lang,r.until_at
                FROM reminders r JOIN profile p ON p.uid=r.uid
                WHERE r.state='pending' AND r.due<=? AND p.enabled=1 AND p.touched>?
                ORDER BY r.due,r.uid,r.id LIMIT 1""",(now,now-30*DAY)).fetchone()
            if not row:return False
            uid,ident,text,due,zone,daily,lang,until_at=row
            db.execute("UPDATE reminders SET state='sending' WHERE uid=? AND id=? AND state='pending'",(uid,ident))
        if now-due>DAY or now>until_at+DAY:
            status="missed"
        else:
            heading=tr(lang,"🔔 Reminder","🔔 یادآوری","🔔 تذكير")
            late=tr(lang,"\n(Delayed delivery)","\n(ارسال با تأخیر)","\n(تأخر الإرسال)") if now-due>60 else ""
            try:
                from telegram_bot import ApiError
                tg.call("sendMessage",{"chat_id":uid,"text":f"{heading} #{ident}\n\n{text}{late}",
                        "link_preview_options":{"is_disabled":True}},timeout=8)
                status="sent"
            except ApiError as e:
                status="failed" if str(e) in ("HTTP 400","HTTP 403","HTTP 404","HTTP 429") else "uncertain"
            except Exception:
                status="uncertain"
        with personal.db() as db:
            advance(db,row,now,status)
        LOG.info("Scheduled reminder result: %s",status)
        return True

def run(personal,tg,stop=None):
    while stop is None or not stop.is_set():
        try:deliver_due(personal,tg)
        except Exception:LOG.warning("Reminder worker temporarily unavailable")
        if stop is not None:stop.wait(2)
        else:time.sleep(2)

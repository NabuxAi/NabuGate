"""Durable Redis Streams queue for the dedicated Telegram adapter.

Single consumer, durable ingestion and explicit delivery state. AOF is required.
Do not connect this adapter to a shared Redis instance.
"""
import json
import socket
import time
from rich_text import bounded_text

STREAM = "tg:jobs"
GROUP = "workers"
CONSUMER = "gpu-1"
CAPACITY = 512
USER_CAPACITY = 8
REQUESTS_PER_MINUTE = 12
DEFAULT_SERVICE_SECONDS = 20
DIRECT_TTL = 1800
GUEST_TTL = 180
DEDUPE_TTL = 172800

class QueueError(RuntimeError):
    pass

class Redis:
    """Minimal RESP2 client over a private Unix socket, no public listener."""
    def __init__(self, path):
        self.path = path

    def call(self, *args):
        def b(v):
            return v if isinstance(v, bytes) else str(v).encode("utf8")
        chunks = [b"*"+str(len(args)).encode()+b"\r\n"]
        for v in args:
            raw=b(v)
            chunks.extend([b"$"+str(len(raw)).encode()+b"\r\n",raw,b"\r\n"])
        try:
            with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as sock:
                sock.settimeout(8)
                sock.connect(self.path)
                sock.sendall(b"".join(chunks))
                with sock.makefile("rb") as f:
                    def read():
                        line=f.readline(1048576)
                        if not line.endswith(b"\r\n"):
                            raise QueueError("incomplete Redis reply")
                        kind,val=line[:1],line[1:-2]
                        if kind==b"+":return val.decode()
                        if kind==b"-":
                            # No arguments or payloads in exception messages.
                            raise QueueError(val.split(b" ",1)[0].decode())
                        if kind==b":":return int(val)
                        if kind==b"$":
                            n=int(val)
                            if n==-1:return None
                            if n<0 or n>2_000_000:raise QueueError("Redis reply limit")
                            raw=f.read(n+2)
                            if len(raw)!=n+2 or raw[-2:]!=b"\r\n":raise QueueError("short reply")
                            return raw[:-2].decode("utf8")
                        if kind==b"*":
                            n=int(val)
                            if n==-1:return None
                            if n<0 or n>10000:raise QueueError("Redis array limit")
                            return [read() for _ in range(n)]
                        raise QueueError("invalid Redis reply")
                    return read()
        except (OSError,ValueError,UnicodeError) as exc:
            raise QueueError("Redis unavailable") from None

# The bounded stream is the source of truth, including its current PEL.
# Counting jobs rather than retaining a single-user lock also works with
# jobs that were accepted by an older adapter before deployment.
ENQUEUE = """
if redis.call('EXISTS',KEYS[2]) == 1 then return {'duplicate',0,0} end
local depth=redis.call('XLEN',KEYS[1])
local avg=tonumber(redis.call('HGET',KEYS[4],'service_ms')) or tonumber(ARGV[7])
local eta=math.ceil((depth+1)*avg/1000)
if depth>=tonumber(ARGV[2]) then return {'full',depth,eta} end
local owner=cjson.decode(ARGV[1]).uid
local count=0
for _, entry in ipairs(redis.call('XRANGE',KEYS[1],'-','+')) do
  if cjson.decode(entry[2][2]).uid==owner then count=count+1 end
  if count>=tonumber(ARGV[4]) then return {'limit',depth,eta} end
end
local rate=tonumber(redis.call('GET',KEYS[3])) or 0
if rate>=tonumber(ARGV[5]) then return {'rate',depth,eta} end
if eta+5>tonumber(ARGV[6]) then return {'deadline',depth,eta} end
local id=redis.call('XADD',KEYS[1],'*','job',ARGV[1])
redis.call('SET',KEYS[2],id,'EX',ARGV[3])
if redis.call('INCR',KEYS[3])==1 then redis.call('EXPIRE',KEYS[3],60) end
return {'accepted',depth+1,eta}
"""
TIMING = """
local elapsed=tonumber(ARGV[4])
if elapsed and elapsed>0 then
  local old=tonumber(redis.call('HGET',KEYS[5],'service_ms'))
  local sample=math.max(5000,math.min(90000,elapsed))
  local avg=old and math.floor(old*0.8+sample*0.2) or sample
  redis.call('HSET',KEYS[5],'service_ms',avg)
  redis.call('HINCRBY',KEYS[5],'samples',1)
end
"""
FINISH = """
if redis.call('GET',KEYS[3]) == ARGV[2] then redis.call('DEL',KEYS[3]) end
local ack=redis.call('XACK',KEYS[1],ARGV[1],ARGV[2])
redis.call('XDEL',KEYS[1],ARGV[2])
redis.call('DEL',KEYS[2])
if ack==1 then
  redis.call('HINCRBY',KEYS[4],ARGV[3],1)
""" + TIMING + """
end
return 1
"""
# No payload leaves Redis when calculating a Desk queue position.
POSITION = """
local id=redis.call('GET',KEYS[2])
if not id then return {0,0} end
if #redis.call('XRANGE',KEYS[1],id,id)==0 then return {0,0} end
local pos=#redis.call('XRANGE',KEYS[1],'-',id)
local avg=tonumber(redis.call('HGET',KEYS[3],'service_ms')) or tonumber(ARGV[1])
return {pos,math.ceil(pos*avg/1000)}
"""
def elapsed_ms(job):
    started=job.get("_started")
    return max(1,int((time.monotonic()-started)*1000)) if started is not None else 0

class RedisQueue:
    def __init__(self, path):
        self.r=Redis(path)
        if self.r.call("PING")!="PONG":raise QueueError("queue not ready")
        if self.r.call("CONFIG","GET","appendonly")!=["appendonly","yes"]:
            raise QueueError("persistent Redis AOF required")
        if self.r.call("CONFIG","GET","appendfsync")!=["appendfsync","always"]:
            raise QueueError("synchronous AOF required")
        try:self.r.call("XGROUP","CREATE",STREAM,GROUP,"0","MKSTREAM")
        except QueueError as e:
            if str(e)!="BUSYGROUP":raise
        self.recovering=True

    def _enqueue(self,uid,target,prompt,seen,ttl,**extra):
        payload=json.dumps({"uid":uid,"target":target,"prompt":prompt,
                            "expires":time.time()+ttl,**extra},
                           ensure_ascii=False,separators=(",",":"))
        status,pos,eta=self.r.call("EVAL",ENQUEUE,4,STREAM,seen,
            "tg:rate:"+str(uid),"tg:timing",payload,CAPACITY,DEDUPE_TTL,
            USER_CAPACITY,REQUESTS_PER_MINUTE,ttl,DEFAULT_SERVICE_SECONDS*1000)
        return {"status":status,"position":pos,"estimated_seconds":eta}

    def enqueue(self,uid,target,prompt,update_id):
        if type(update_id) is not int or update_id<0:
            raise QueueError("Telegram update ID missing")
        ttl=GUEST_TTL if target["kind"]=="guest" else DIRECT_TTL
        return self._enqueue(uid,target,prompt,"tg:seen:"+str(update_id),
            ttl,update_id=update_id)

    def enqueue_business(self, owner, key, prompt):
        return self._enqueue("desk:"+owner,{"kind":"business_text","key":key},
            prompt,"tg:desk:seen:"+key,DIRECT_TTL)

    def enqueue_business_voice(self,owner,key,lang):
        return self._enqueue("desk:"+owner,{"kind":"business_voice","key":key,"notice_lang":lang},
            "Transcribe the explicitly selected voice note","tg:desk:seen:"+key,DIRECT_TTL)

    def defer(self,job):
        # Keep the pending stream entry durable; allow unrelated jobs to run.
        self.r.call("ZADD","tg:retry",min(job["expires"],time.time()+15),job["id"])

    def business_status(self,key):
        raw=self.r.call("GET","tg:desk:result:"+key)
        if raw is not None:
            return json.loads(raw)
        pos,eta=self.r.call("EVAL",POSITION,3,STREAM,"tg:desk:seen:"+key,
                           "tg:timing",DEFAULT_SERVICE_SECONDS*1000)
        if pos:
            return {"status":"pending","position":pos,"estimated_seconds":eta}
        # Recheck a completion that raced the position query.
        raw=self.r.call("GET","tg:desk:result:"+key)
        return json.loads(raw) if raw is not None else {"status":"unknown"}

    def finish_business(self,job,status,text=""):
        if status not in ("ready","expired","failed"):
            raise QueueError("invalid Desk result")
        # AOF persists the result and stream acknowledgement together.
        script = """
        local pending=redis.call('XPENDING',KEYS[1],ARGV[1],ARGV[2],ARGV[2],1)
        if #pending==0 then return 0 end
        redis.call('SET',KEYS[4],ARGV[3],'EX',1800)
        local ack=redis.call('XACK',KEYS[1],ARGV[1],ARGV[2])
        if ack==0 then return 0 end
        if redis.call('GET',KEYS[3])==ARGV[2] then redis.call('DEL',KEYS[3]) end
        redis.call('XDEL',KEYS[1],ARGV[2])
        redis.call('DEL',KEYS[2])
        """ + TIMING + """
        return 1
        """
        result=self.r.call("EVAL",script,5,STREAM,
            "tg:state:"+job["id"],"tg:user:"+str(job["uid"]),
            "tg:desk:result:"+job["target"]["key"],"tg:timing",GROUP,job["id"],
            json.dumps({"status":status,"text":bounded_text(text),**({"plain":True} if job["target"]["kind"]=="business_voice" else {})},ensure_ascii=False),elapsed_ms(job))

        self.r.call("ZREM","tg:retry",job["id"])
        return result

    def depth(self):
        return self.r.call("XLEN",STREAM)

    def claim(self):
        # Reclaim the sole consumer's existing PEL after a process restart.
        # The service must run exactly one worker.
        cursor="0"
        while True:
            due=self.r.call("ZRANGEBYSCORE","tg:retry","-inf",time.time(),"LIMIT",0,1)
            if due:
                entry=self.r.call("XRANGE",STREAM,due[0],due[0])
                if not entry:
                    self.r.call("ZREM","tg:retry",due[0])
                    continue
                ident,fields=entry[0]
            else:
                result=self.r.call("XREADGROUP","GROUP",GROUP,CONSUMER,"COUNT",1,"STREAMS",STREAM,cursor if self.recovering else ">")
                if not result or not result[0][1]:
                    if self.recovering:
                        self.recovering=False
                        continue
                    return None
                ident,fields=result[0][1][0]
                retry=self.r.call("ZSCORE","tg:retry",ident)
                if retry is not None and float(retry)>time.time():
                    cursor=ident
                    continue
            job=json.loads(fields[1])
            job["id"]=ident
            state=self.r.call("GET","tg:state:"+ident)
            if state in ("sending","linked-running"):
                # External send or account-billed inference may already have
                # happened. Never automatically repeat an ambiguous action.
                self.finish(job,"needs_review")
                continue
            if state not in (None,"local-running"):
                raise QueueError("unknown job state")
            return job

    def mark(self,job,state):
        if state not in ("local-running","linked-running","sending"):
            raise QueueError("invalid transition")
        self.r.call("SET","tg:state:"+job["id"],state)
        if state in ("local-running","linked-running"):
            job["_started"]=time.monotonic()

    def finish(self,job,status):
        if status not in ("delivered","expired","failed","needs_review"):
            raise QueueError("invalid completion state")
        result=self.r.call("EVAL",FINISH,5,STREAM,
            "tg:state:"+job["id"],"tg:user:"+str(job["uid"]),"tg:stats","tg:timing",
            GROUP,job["id"],status,elapsed_ms(job))

        self.r.call("ZREM","tg:retry",job["id"])
        return result

    def stats(self):
        raw=self.r.call("HGETALL","tg:stats")
        return dict(zip(raw[::2],raw[1::2]))

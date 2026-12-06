"""Durable Redis Streams queue for the dedicated Telegram adapter.

Single consumer, durable ingestion and explicit delivery state. AOF is required.
Do not connect this adapter to a shared Redis instance.
"""
import json
import socket
import time

STREAM = "tg:jobs"
GROUP = "workers"
CONSUMER = "gpu-1"
CAPACITY = 512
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

ENQUEUE = """
if redis.call('EXISTS',KEYS[2]) == 1 then return 'duplicate' end
if redis.call('EXISTS',KEYS[3]) == 1 then return 'busy' end
if redis.call('XLEN',KEYS[1]) >= tonumber(ARGV[2]) then return 'full' end
local id=redis.call('XADD',KEYS[1],'*','job',ARGV[1])
redis.call('SET',KEYS[2],id,'EX',ARGV[3])
redis.call('SET',KEYS[3],id)
return 'accepted'
"""
FINISH = """
if redis.call('GET',KEYS[3]) == ARGV[2] then redis.call('DEL',KEYS[3]) end
local ack=redis.call('XACK',KEYS[1],ARGV[1],ARGV[2])
redis.call('XDEL',KEYS[1],ARGV[2])
redis.call('DEL',KEYS[2])
if ack==1 then redis.call('HINCRBY',KEYS[4],ARGV[3],1) end
return 1
"""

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

    def enqueue(self,uid,target,prompt,update_id):
        if type(update_id) is not int or update_id<0:
            raise QueueError("Telegram update ID missing")
        ttl=GUEST_TTL if target["kind"]=="guest" else DIRECT_TTL
        payload=json.dumps({"uid":uid,"target":target,"prompt":prompt,
                            "expires":time.time()+ttl,"update_id":update_id},
                           ensure_ascii=False,separators=(",",":"))
        return self.r.call("EVAL",ENQUEUE,3,STREAM,
            "tg:seen:"+str(update_id),"tg:user:"+str(uid),payload,CAPACITY,DEDUPE_TTL)

    def enqueue_business(self, owner, key, prompt):
        payload=json.dumps({"uid":"desk:"+owner,
            "target":{"kind":"business_text","key":key},"prompt":prompt,
            "expires":time.time()+DIRECT_TTL},
            ensure_ascii=False,separators=(",",":"))
        return self.r.call("EVAL",ENQUEUE,3,STREAM,
            "tg:desk:seen:"+key,"tg:user:desk:"+owner,payload,CAPACITY,DEDUPE_TTL)

    def business_status(self,key):
        raw=self.r.call("GET","tg:desk:result:"+key)
        if raw is not None:
            return json.loads(raw)
        return {"status":"pending" if self.r.call("EXISTS","tg:desk:seen:"+key) else "unknown"}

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
        return 1
        """
        return self.r.call("EVAL",script,4,STREAM,
            "tg:state:"+job["id"],"tg:user:"+str(job["uid"]),
            "tg:desk:result:"+job["target"]["key"],GROUP,job["id"],
            json.dumps({"status":status,"text":text[:3800]},ensure_ascii=False))

    def depth(self):
        return self.r.call("XLEN",STREAM)

    def claim(self):
        # Reclaim the sole consumer's existing PEL after a process restart.
        # The service must run exactly one worker.
        while True:
            cursor="0" if self.recovering else ">"
            result=self.r.call("XREADGROUP","GROUP",GROUP,CONSUMER,"COUNT",1,"STREAMS",STREAM,cursor)
            if not result or not result[0][1]:
                if self.recovering:
                    self.recovering=False
                    continue
                return None
            ident,fields=result[0][1][0]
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

    def finish(self,job,status):
        if status not in ("delivered","expired","failed","needs_review"):
            raise QueueError("invalid completion state")
        return self.r.call("EVAL",FINISH,4,STREAM,
            "tg:state:"+job["id"],"tg:user:"+str(job["uid"]),"tg:stats",
            GROUP,job["id"],status)

    def stats(self):
        raw=self.r.call("HGETALL","tg:stats")
        return dict(zip(raw[::2],raw[1::2]))

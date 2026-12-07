"""Private Unix-socket ingress for explicitly invoked NabuDesk text tasks.
No Telegram credentials, chat IDs or arbitrary tool routes cross this socket.
The existing durable Redis consumer runs every inference, including these jobs.
"""
import json
import base64
import logging
import os
import re
import socketserver
import stat
import threading
from rich_text import rich_and_legacy

LOG = logging.getLogger("nabugate-telegram")
KEY = re.compile(r"[a-f0-9]{64}")
OWNER = re.compile(r"[1-9][0-9]{0,15}")
MAX_REQUEST = 2_700_000
MAX_TEXT_REQUEST = 32768

class Handler(socketserver.StreamRequestHandler):
    timeout = 5

    def handle(self):
        result = {"status": "unavailable"}
        try:
            raw = self.rfile.readline(MAX_REQUEST+1)
            if len(raw)>MAX_REQUEST or not raw.endswith(b"\n"):
                raise ValueError()
            obj = json.loads(raw)
            if not isinstance(obj,dict) or not isinstance(obj.get("key"),str) or not KEY.fullmatch(obj["key"]):
                raise ValueError()
            action,key=obj.get("action"),obj["key"]
            q=self.server.queue
            if len(raw)>MAX_TEXT_REQUEST and action!="submit_voice":
                raise ValueError()
            if action=="submit_voice":
                if set(obj)!={"action","key","owner","lang","audio"}:raise ValueError()
                owner,lang=obj["owner"],obj["lang"]
                if not isinstance(owner,str) or not OWNER.fullmatch(owner) or lang not in ("en","fa","ar") or not isinstance(obj["audio"],str):
                    raise ValueError()
                spool=getattr(self.server,"spool",None)
                if spool is None:
                    result={"status":"unavailable"}
                elif q.r.call("EXISTS","tg:desk:seen:"+key):
                    result={"status":"duplicate"}
                else:
                    audio=base64.b64decode(obj["audio"],validate=True)
                    if not spool.put(key,audio):
                        result={"status":"full"}
                    else:
                        result=q.enqueue_business_voice(owner,key,lang)
                        if result.get("status") not in ("accepted","duplicate"):
                            spool.drop(key)
            elif action=="submit":
                if set(obj)!={"action","key","owner","prompt"}:
                    raise ValueError()
                owner,prompt=obj["owner"],obj["prompt"]
                if not isinstance(owner,str) or not OWNER.fullmatch(owner) or not isinstance(prompt,str) or not prompt.strip() or len(prompt)>4000:
                    raise ValueError()
                result=q.enqueue_business(owner,key,prompt)
            elif action=="status" and set(obj)=={"action","key"}:
                result=q.business_status(key)
                if result.get("status")=="ready" and result.get("text") and not result.get("plain"):
                    rich,parts=rich_and_legacy(result["text"],header="[NabuGate · AI]")
                    result["rich_message"]=rich
                    result["legacy_parts"]=parts
            elif action=="ack" and set(obj)=={"action","key"}:
                q.r.call("DEL","tg:desk:result:"+key)
                result={"status":"ok"}
            else:
                raise ValueError()
        except (ValueError, TypeError, KeyError, UnicodeError):
            result={"status":"invalid"}
        except Exception:
            LOG.warning("Private Desk relay unavailable")
        try:
            self.wfile.write(json.dumps(result,ensure_ascii=False).encode("utf8")+b"\n")
        except OSError:
            pass

def start_relay(queue,path,spool=None):
    # Only an operator-provisioned, fixed mount directory is accepted.
    if path != "/var/lib/nabugate-desk-relay/queue.sock":
        raise ValueError("Invalid Desk relay path")
    if os.path.lexists(path):
        if not stat.S_ISSOCK(os.lstat(path).st_mode):
            raise ValueError("Desk relay path is not a socket")
        os.unlink(path)
    server=socketserver.UnixStreamServer(path,Handler)
    try:
        import grp
        gid=grp.getgrnam("nabugate-desk-relay").gr_gid
        os.chown(path,-1,gid)
        os.chmod(path,0o660)
        server.queue=queue
        server.spool=spool
        threading.Thread(target=server.serve_forever,daemon=True).start()
    except Exception:
        server.server_close()
        raise
    LOG.info("Private Desk text queue relay ready")
    return server

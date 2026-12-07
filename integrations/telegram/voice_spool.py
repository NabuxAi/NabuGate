"""Temporary bounded Desk audio spool, separate from Redis AOF and history."""
import os
import re
import stat
import tempfile
import threading
import time
from pathlib import Path
from voice_transcript import valid_voice_bytes, MAX_VOICE_BYTES

KEY=re.compile(r"[a-f0-9]{64}")
MAX_FILES=24
MAX_BYTES=24_000_000

class VoiceSpool:
    def __init__(self,root):
        self.root=Path(root)
        self.root.mkdir(mode=0o700,parents=True,exist_ok=True)
        if self.root.is_symlink() or not self.root.is_dir():raise ValueError("Invalid spool directory")
        os.chmod(self.root,0o700)
        self.lock=threading.RLock()
        self.last_cleanup=0

    def path(self,key):
        if not isinstance(key,str) or not KEY.fullmatch(key):raise ValueError("Invalid spool key")
        return self.root/(key+".ogg")

    def cleanup(self):
        with self.lock:
            now=time.time()
            if now-self.last_cleanup<60:return
            self.last_cleanup=now
            for p in self.root.iterdir():
                if (re.fullmatch(r"[a-f0-9]{64}\.ogg",p.name) or p.name.startswith(".pending-")) and now-p.lstat().st_mtime>3600:
                    p.unlink(missing_ok=True)

    def put(self,key,audio):
        if not valid_voice_bytes(audio):raise ValueError("Invalid voice")
        p=self.path(key)
        with self.lock:
            self.cleanup()
            if p.exists():
                if self.read(key)!=audio:raise ValueError("Conflicting voice reference")
                return True
            files=list(self.root.glob("*.ogg"))
            if len(files)>=MAX_FILES or sum(f.stat().st_size for f in files)+len(audio)>MAX_BYTES:
                return False
            fd,tmp=tempfile.mkstemp(prefix=".pending-",dir=self.root)
            try:
                with os.fdopen(fd,"wb") as f:
                    f.write(audio)
                    f.flush()
                    os.fsync(f.fileno())
                os.replace(tmp,p)
                d=os.open(self.root,os.O_RDONLY)
                try:os.fsync(d)
                finally:os.close(d)
            finally:
                if os.path.exists(tmp):os.unlink(tmp)
            return True

    def read(self,key):
        p=self.path(key)
        with self.lock:
            fd=os.open(p,os.O_RDONLY|os.O_NOFOLLOW)
            with os.fdopen(fd,"rb") as f:
                if not stat.S_ISREG(os.fstat(f.fileno()).st_mode):raise ValueError("Invalid spool file")
                data=f.read(MAX_VOICE_BYTES+1)
            if not valid_voice_bytes(data):raise ValueError("Invalid spool audio")
            return data

    def drop(self,key):
        with self.lock:self.path(key).unlink(missing_ok=True)

"""Direct private Telegram photo processing, with bounded in-memory downloads."""
import re

MAX_PHOTO_BYTES=2_000_000
MAX_SIDE=1280
def valid_id(value):
    return isinstance(value,str) and re.fullmatch(r"[A-Za-z0-9_=-]{1,512}",value) is not None

def selected_photo(message):
    # The caller has already checked authenticated private-chat ownership.
    # Only the current photo or an explicitly replied-to photo is eligible.
    source=message
    if "photo" not in source:
        source=message.get("reply_to_message") or {}
    photos=source.get("photo") if isinstance(source,dict) else None
    if photos is None:return None
    if not isinstance(photos,list):return False
    candidates=[]
    for item in photos[:20]:
        if not isinstance(item,dict) or not valid_id(item.get("file_id")):continue
        w,h=item.get("width"),item.get("height")
        size=item.get("file_size")
        if type(w) is not int or type(h) is not int or not (1<=w<=MAX_SIDE and 1<=h<=MAX_SIDE):continue
        if size is not None and (type(size) is not int or not 0<size<=MAX_PHOTO_BYTES):continue
        candidates.append((w*h,item["file_id"]))
    return max(candidates)[1] if candidates else False

def photo_prompt(message,lang):
    text=str(message.get("text") or message.get("caption") or "").strip()[:1800]
    if text:return text
    return {"fa":"این تصویر را با دقت توضیح بده و متن قابل مشاهده را بخوان. اگر چیزی واضح نیست، بگو. به فارسی پاسخ بده.",
            "ar":"صف هذه الصورة واقرأ النص الظاهر فيها. اذكر ما ليس واضحاً وأجب بالعربية."}.get(lang,"Describe this image and read visible text. Say what is unclear.")

def valid_photo_bytes(data):
    return isinstance(data,bytes) and 0<len(data)<=MAX_PHOTO_BYTES and (
        data.startswith(b"\xff\xd8\xff") or data.startswith(b"\x89PNG\r\n\x1a\n") or
        (data.startswith(b"RIFF") and data[8:12]==b"WEBP"))

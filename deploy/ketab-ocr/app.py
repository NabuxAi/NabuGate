"""Private CPU OCR upstream for NabuGate; never retrieves remote user URLs."""
import asyncio
import base64
import binascii
from contextlib import asynccontextmanager
import io
import json
import logging
import os
import time
import uuid

from fastapi import FastAPI, Request
from fastapi.responses import JSONResponse, StreamingResponse
from PIL import Image, ImageOps

MODEL = "ketab-ocr"
MAX_BODY = 16 * 1024 * 1024
MAX_BYTES = 10 * 1024 * 1024
MAX_IMAGES = 4
MAX_PIXELS = 16_000_000
MAX_SIDE = 2600
Image.MAX_IMAGE_PIXELS = MAX_PIXELS
log = logging.getLogger("ketab_ocr_service")
lock = asyncio.Semaphore(1)


class BadInput(Exception):
    pass


def decode_image(url):
    if not isinstance(url, str) or not url.startswith("data:image/"):
        raise BadInput("Use an inline base64 image data URL; remote URLs are not fetched")
    header, sep, encoded = url.partition(",")
    if not sep or header not in {
        "data:image/png;base64", "data:image/jpeg;base64",
        "data:image/webp;base64", "data:image/tiff;base64",
        "data:image/bmp;base64",
    }:
        raise BadInput("Unsupported image data URL")
    if len(encoded) > (MAX_BYTES + 2) // 3 * 4:
        raise BadInput("Image exceeds 10 MiB")
    try:
        raw = base64.b64decode(encoded, validate=True)
        with Image.open(io.BytesIO(raw)) as original:
            if original.width * original.height > MAX_PIXELS:
                raise BadInput("Image exceeds 16 megapixels")
            image = ImageOps.exif_transpose(original).convert("RGBA")
            background = Image.new("RGBA", image.size, "white")
            background.alpha_composite(image)
            gray = background.convert("L")
            gray.thumbnail((MAX_SIDE, MAX_SIDE), Image.Resampling.LANCZOS)
            return gray
    except (ValueError, OSError, binascii.Error, Image.DecompressionBombError) as exc:
        raise BadInput("Invalid or oversized image") from exc


def get_images(payload):
    messages = payload.get("messages")
    if not isinstance(messages, list):
        raise BadInput("messages must be an array")
    # Use only the most recent user turn: do not silently OCR historical images.
    user = next((m for m in reversed(messages)
                 if isinstance(m, dict) and m.get("role") == "user"), None)
    if user is None or not isinstance(user.get("content"), list):
        raise BadInput("Provide image_url parts in the latest user message")
    urls = []
    for part in user["content"]:
        if not isinstance(part, dict):
            raise BadInput("Invalid message part")
        if part.get("type") == "image_url":
            value = part.get("image_url")
            if not isinstance(value, dict):
                raise BadInput("Invalid image_url")
            urls.append(value.get("url"))
        elif part.get("type") != "text":
            raise BadInput("Only text and image_url parts are supported")
    if not 1 <= len(urls) <= MAX_IMAGES:
        raise BadInput("Provide one to four images")
    return urls


def read_images(models, urls):
    from ketab_ocr.book.analyze import analyze_page

    pages = []
    for index, url in enumerate(urls):
        image = decode_image(url)
        # Full page OCR, not the line-only reader.
        page = analyze_page(models, f"page_{index+1}", image).page
        text = "\n".join(line.text for line in page.in_order() if line.text.strip())
        if not text.strip():
            raise BadInput("No printed text detected")
        pages.append(text)
    return "\n\n".join(pages)


@asynccontextmanager
async def lifespan(app):
    from ketab_ocr.book import load_models

    # Warm all page models once, before serving traffic. HF volume persists them.
    threads = max(1, min(4, int(os.getenv("OCR_THREADS", "2"))))
    app.state.models = await asyncio.to_thread(load_models, version="v8", threads=threads)
    yield


app = FastAPI(lifespan=lifespan, docs_url=None, redoc_url=None, openapi_url=None)


def error(message, status):
    return JSONResponse(
        {"error": {"message": message, "type": "invalid_request_error" if status < 500 else "server_error"}},
        status_code=status,
    )


@app.get("/healthz")
async def health(request: Request):
    if not hasattr(request.app.state, "models"):
        return error("OCR models not ready", 503)
    return {"status": "ok", "model": MODEL}


@app.get("/v1/models")
async def models():
    return {"object": "list", "data": [{"id": MODEL, "object": "model", "owned_by": "local"}]}


def chunks(response_id, created, text, usage):
    def event(delta, finish=None):
        return {
            "id": response_id, "object": "chat.completion.chunk", "created": created,
            "model": MODEL, "choices": [{"index": 0, "delta": delta, "finish_reason": finish}],
        }
    def sse(value):
        return "data: " + json.dumps(value, ensure_ascii=False) + "\n\n"
    yield sse(event({"role": "assistant"}))
    for i in range(0, len(text), 1024):
        yield sse(event({"content": text[i:i+1024]}))
    yield sse(event({}, "stop"))
    yield sse({"id": response_id, "object": "chat.completion.chunk",
               "created": created, "model": MODEL, "choices": [], "usage": usage})
    yield "data: [DONE]\n\n"


@app.post("/v1/chat/completions")
async def complete(request: Request):
    body = bytearray()
    async for chunk in request.stream():
        body.extend(chunk)
        if len(body) > MAX_BODY:
            return error("Request exceeds 16 MiB", 413)
    try:
        payload = json.loads(body)
        if not isinstance(payload, dict):
            raise BadInput("Expected an object")
        if payload.get("model") != MODEL:
            raise BadInput("Unknown OCR model")
        urls = get_images(payload)
    except (ValueError, BadInput) as exc:
        return error(str(exc) if isinstance(exc, BadInput) else "Invalid JSON", 400)
    if not hasattr(request.app.state, "models"):
        return error("OCR models not ready", 503)
    # Reject excess work instead of letting unbounded CPU jobs accumulate.
    if lock.locked():
        return error("OCR busy; retry shortly", 429)
    try:
        async with lock:
            # Keep semaphore until inference actually finishes even if a client disconnects.
            task = asyncio.create_task(asyncio.to_thread(read_images, request.app.state.models, urls))
            try:
                text = await asyncio.shield(task)
            except asyncio.CancelledError:
                await task
                raise
    except BadInput as exc:
        return error(str(exc), 400)
    except Exception:
        log.exception("OCR inference failed")
        return error("OCR inference failed", 502)
    response_id = "chatcmpl-" + uuid.uuid4().hex
    created = int(time.time())
    # Local OCR is not token-based. Mark a nominal input unit and an estimated
    # output count so the gateway does not estimate input from the base64 bytes.
    output_units = max(1, (len(text) + 3) // 4)
    usage = {"prompt_tokens": len(urls), "completion_tokens": output_units,
             "total_tokens": len(urls) + output_units}
    if payload.get("stream") is True:
        return StreamingResponse(chunks(response_id, created, text, usage), media_type="text/event-stream")
    return {"id": response_id, "object": "chat.completion", "created": created, "model": MODEL,
            "choices": [{"index": 0, "message": {"role": "assistant", "content": text},
                         "finish_reason": "stop"}], "usage": usage}

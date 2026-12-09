# Persian OCR (Ketab OCR)

`nabu-ocr-fa` is a local-only OpenAI-compatible chat alias for **printed Persian text**. It uses Ketab OCR 1.3.0, reader v8 and the full-page layout pipeline. No GPU or external inference vendor is involved. The first container startup downloads model weights from Hugging Face; the named volume retains them. The service is private on the Compose network and has no published port.

Call the normal authenticated gateway endpoint:

```json
{
  "model": "nabu-ocr-fa",
  "messages": [{"role":"user","content":[
    {"type":"text","text":"Extract printed text"},
    {"type":"image_url","image_url":{"url":"data:image/png;base64,BASE64"}}
  ]}],
  "stream": false
}
```

The assistant message contains extracted text in reading order, not a generated answer. Both ordinary JSON and SSE streaming are supported. Maximum 4 inline images, 10 MiB each, 16 MiB request, 16 megapixels per image. External image URLs are intentionally not fetched (SSRF/privacy). The alias never falls back to a paid/cloud OCR model. General OCR and vision aliases are unchanged. Usage units are approximate; there is no external vendor charge, though existing gateway billing policy still applies.

This chat integration extracts text from images; PDF/EPUB export and handwriting recognition are not exposed by this alias. Render PDF pages locally to images before calling it. Ketab OCR upstream supports book conversion through its own CLI.

`KETABOCR_BASE_URL` selects the private upstream (default in Compose: `http://ketabocr:8000/v1`). Run `docker compose up -d --build ketabocr` to start just the OCR service; deploy the gateway with the updated configuration to expose the alias. If using a custom `NABU_CONFIG_YAML`, add the provider and alias from `config.default.yaml`.

Sources: https://github.com/iw4p/ketab-ocr and https://pypi.org/project/ketab-ocr/1.3.0/.

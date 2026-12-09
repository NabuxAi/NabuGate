import base64
import io
import unittest
from unittest.mock import patch

from fastapi.testclient import TestClient
from PIL import Image

from app import app, decode_image, BadInput


def data_url():
    buf = io.BytesIO()
    Image.new("RGB", (300, 100), "white").save(buf, "PNG")
    return "data:image/png;base64," + base64.b64encode(buf.getvalue()).decode()


def request_body(url=None, stream=False):
    return {"model": "ketab-ocr", "stream": stream, "messages": [
        {"role": "user", "content": [{"type": "image_url", "image_url": {"url": url or data_url()}}]}
    ]}


class OCRTests(unittest.TestCase):
    def setUp(self):
        app.state.models = object()
        self.client = TestClient(app)

    def test_health_and_catalog(self):
        self.assertEqual(self.client.get("/healthz").status_code, 200)
        self.assertEqual(self.client.get("/v1/models").json()["data"][0]["id"], "ketab-ocr")

    def test_decode(self):
        self.assertEqual(decode_image(data_url()).size, (300, 100))
        with self.assertRaises(BadInput):
            decode_image("https://example.com/image.png")

    @patch("app.read_images", return_value="سلام دنیا")
    def test_completion(self, reader):
        response = self.client.post("/v1/chat/completions", json=request_body())
        self.assertEqual(response.status_code, 200)
        self.assertEqual(response.json()["choices"][0]["message"]["content"], "سلام دنیا")
        self.assertGreater(response.json()["usage"]["total_tokens"], 0)

    @patch("app.read_images", return_value="سلام دنیا")
    def test_stream(self, reader):
        response = self.client.post("/v1/chat/completions", json=request_body(stream=True))
        self.assertEqual(response.status_code, 200)
        self.assertIn("سلام دنیا", response.text)
        self.assertIn("data: [DONE]", response.text)

    def test_no_remote_fetch(self):
        response = self.client.post("/v1/chat/completions", json=request_body("http://169.254.169.254/"))
        self.assertEqual(response.status_code, 400)
        self.assertIn("remote URLs are not fetched", response.json()["error"]["message"])

    def test_malformed_base64(self):
        response = self.client.post("/v1/chat/completions", json=request_body("data:image/png;base64,%%%%"))
        self.assertEqual(response.status_code, 400)

    def test_invalid_payload(self):
        response = self.client.post("/v1/chat/completions", json={
            "model": "ketab-ocr", "messages": [{"role": "user", "content": "hello"}]})
        self.assertEqual(response.status_code, 400)

    @patch("app.read_images", side_effect=BadInput("invalid image"))
    def test_input_error(self, reader):
        self.assertEqual(self.client.post("/v1/chat/completions", json=request_body()).status_code, 400)


if __name__ == "__main__":
    unittest.main()

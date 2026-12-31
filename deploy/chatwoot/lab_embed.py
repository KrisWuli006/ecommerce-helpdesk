"""Loopback-only Ollama-compatible embedding adapter for the local acceptance lab.
Uses real BGE-small-zh vectors. Not part of the production WeKnora process."""

import hashlib
import json
import os
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path

import numpy as np
import onnxruntime as ort
from tokenizers import Tokenizer

MODEL = "wk-bge-small-zh:latest"
base = Path(os.environ["BGE_DIR"])
if (
    hashlib.sha256((base / "bge.onnx").read_bytes()).hexdigest()
    != "15b717c382bcb518ba457b93ea6850ede7f4f1cd8937454aa06972366cd19bcc"
):
    raise ValueError("Wrong BGE weights, check the model download")
tok = Tokenizer.from_file(str(base / "tokenizer.json"))
tok.enable_truncation(max_length=512)
tok.enable_padding(pad_id=0, pad_token="[PAD]")
options = ort.SessionOptions()
options.intra_op_num_threads = 2
model = ort.InferenceSession(str(base / "bge.onnx"), sess_options=options, providers=["CPUExecutionProvider"])


def encode(texts):
    batch = tok.encode_batch(texts)
    inputs = {
        key: np.asarray([getattr(t, attr) for t in batch], dtype=np.int64)
        for key, attr in [
            ("input_ids", "ids"),
            ("attention_mask", "attention_mask"),
            ("token_type_ids", "type_ids"),
        ]
    }
    hidden = model.run(None, inputs)[0][:, 0, :]
    vectors = hidden / np.maximum(np.linalg.norm(hidden, axis=1, keepdims=True), 1e-8)
    return vectors.tolist(), int(inputs["attention_mask"].sum())


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *a):
        pass

    def reply(self, payload, status=200):
        raw = json.dumps(payload).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        if self.command != "HEAD":
            self.wfile.write(raw)

    def do_GET(self):
        if self.path == "/api/tags":
            return self.reply({"models": [{"name": MODEL, "model": MODEL, "details": {"family": "bert"}}]})
        if self.path == "/api/version":
            return self.reply({"version": "weknora-bge-onnx-lab"})
        if self.path == "/":
            return self.reply({"status": "ok"})
        self.reply({"error": "not found"}, 404)

    do_HEAD = do_GET

    def do_POST(self):
        if self.path not in ("/api/embed", "/api/embeddings", "/api/show"):
            return self.reply({"error": "unsupported endpoint"}, 404)
        try:
            size = int(self.headers.get("Content-Length", "0"))
            if not 0 < size <= 1024 * 1024:
                return self.reply({"error": "invalid length"}, 413)
            data = json.loads(self.rfile.read(size))
            if data.get("model", data.get("name")) not in (MODEL, MODEL.split(":")[0]):
                return self.reply({"error": "unknown embedding model"}, 404)
            if self.path == "/api/show":
                return self.reply(
                    {"capabilities": ["embedding"], "model_info": {"bert.embedding_length": 512}}
                )
            texts = data.get("input", data.get("prompt"))
            if isinstance(texts, str):
                texts = [texts]
            if (
                not isinstance(texts, list)
                or not 1 <= len(texts) <= 64
                or not all(isinstance(x, str) for x in texts)
            ):
                return self.reply({"error": "invalid input"}, 400)
            vector, count = encode(texts)
            result = {"model": MODEL, "embeddings": vector, "prompt_eval_count": count}
            self.reply(result if self.path == "/api/embed" else {"embedding": vector[0]})
        except (ValueError, TypeError):
            self.reply({"error": "invalid request"}, 400)


if __name__ == "__main__":
    HTTPServer(("127.0.0.1", int(os.environ.get("BGE_PORT", "18735"))), Handler).serve_forever()

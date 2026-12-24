"""Turns prompts.yaml into the vectors the tagger compares photos with."""
import json
import sys

import numpy as np
import onnxruntime as ort
import yaml
from tokenizers import Tokenizer

TEMPLATES = ("a photo of %s", "a product photo of %s on a plain background")
LENGTH = 64  # the model was trained on descriptions filled up to this

tokens = Tokenizer.from_file("/model/tokenizer.json").compile()
end = tokens.token_to_id("</s>") or 1
model = ort.InferenceSession("/model/text_model_int8.onnx", providers=["CPUExecutionProvider"])
inputs = [i.name for i in model.get_inputs()]
outputs = [o.name for o in model.get_outputs()]


def unit(v):
    return v / np.linalg.norm(v)


def vector(text):
    ids = tokens.encode(text).ids
    if ids[-1] != end:
        ids.append(end)
    ids = np.array([ids[:LENGTH] + [end] * (LENGTH - len(ids))], dtype=np.int64)
    out = dict(zip(outputs, model.run(None, {n: ids if n == "input_ids" else np.ones_like(ids) for n in inputs})))
    return unit(out["text_embeds" if "text_embeds" in out else "pooler_output"].reshape(-1))


def average(descriptions):
    return [round(float(x), 5) for x in unit(sum(vector(t % d) for d in descriptions for t in TEMPLATES))]


want = yaml.safe_load(open(sys.argv[1]))
json.dump({part: {i: average(d) for i, d in want[part].items()} for part in ("types", "patterns")},
          open(sys.argv[2], "w"), separators=(",", ":"))

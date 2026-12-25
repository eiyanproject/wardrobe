# Only for making internal/tagger/prompts.json again. From the repo's folder:
#   docker build -t wardrobe-prompts tools/prompts
#   docker run --rm -i wardrobe-prompts /dev/stdin < tools/prompts/prompts.yaml > internal/tagger/prompts.json
# Not the newest Python: onnxruntime has no ready-made package for it yet.
FROM python:3.13-slim
RUN pip install --no-cache-dir onnxruntime numpy tokenizers pyyaml
RUN mkdir /model
ARG AT=https://huggingface.co/Marqo/marqo-fashionSigLIP/resolve/c56244cc94f92419e8369fa71efdaf403b124ce8
ADD --chmod=644 --checksum=sha256:f5a7995e029c6ee9346fa46857661c4a171d28b164fa7703b85a527d73adf170 $AT/onnx/text_model_int8.onnx /model/
ADD --chmod=644 --checksum=sha256:5bc9b16db0e7adf5c9a2bd57f8f9c8e6ebdaabe75679cc956d007f78036d5b4a $AT/tokenizer.json /model/
COPY --chmod=644 make.py /make.py
USER nobody
ENTRYPOINT ["python", "/make.py"]

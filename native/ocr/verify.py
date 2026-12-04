"""Compare the native worker with PaddleOCR's official Python processors.

Development only: uv pip install paddleocr==3.7.0 onnxruntime==1.32.0
Run from the repository root; see docs/development.md. This script does not
download models. Pass the prepared bundle containing det.onnx/rec.onnx/keys.txt.
"""
import argparse
import json
import os
from pathlib import Path
import subprocess
import time

os.environ["PADDLE_PDX_DISABLE_MODEL_SOURCE_CHECK"] = "True"
import cv2
import numpy as np
import onnxruntime as ort
from paddlex.inference.models.text_detection.processors import (
    DBPostProcess, DetResizeForTest, NormalizeImage,
)
from paddlex.inference.models.text_recognition.processors import (
    CTCLabelDecode, OCRReisizeNormImg,
)
from paddlex.inference.pipelines.components.common.crop_image_regions import CropByPolys
from paddlex.inference.pipelines.components.common.sort_boxes import SortQuadBoxes


def reference(bundle, image):
    options = ort.SessionOptions()
    options.intra_op_num_threads = 4
    options.inter_op_num_threads = 1
    det = ort.InferenceSession(str(bundle / "det.onnx"), options, providers=["CPUExecutionProvider"])
    rec = ort.InferenceSession(str(bundle / "rec.onnx"), options, providers=["CPUExecutionProvider"])
    resized, shapes = DetResizeForTest(limit_side_len=2048, limit_type="max")([image])
    normalized = NormalizeImage(order="hwc")(resized)[0].transpose(2, 0, 1)[None]
    output = det.run(None, {det.get_inputs()[0].name: normalized})
    boxes, _ = DBPostProcess(thresh=0.2, box_thresh=0.45, unclip_ratio=1.4,
                              max_candidates=3000)(output, shapes)
    boxes = SortQuadBoxes()(boxes[0])
    # The OCR pipeline clips detector coordinates to the image, then drops
    # degenerate boxes before cropping.
    filtered = []
    for box in boxes:
        box[:, 0] = np.clip(box[:, 0], 0, image.shape[1] - 1)
        box[:, 1] = np.clip(box[:, 1], 0, image.shape[0] - 1)
        if np.linalg.norm(box[0] - box[1]) > 3 and np.linalg.norm(box[0] - box[3]) > 3:
            filtered.append(box)
    dictionary = (bundle / "keys.txt").read_text(encoding="utf-8").splitlines()
    decode = CTCLabelDecode(character_list=dictionary)
    texts = []
    for line in CropByPolys()(image, filtered):
        normalized = OCRReisizeNormImg()([line])[0][None]
        output = rec.run(None, {rec.get_inputs()[0].name: normalized})
        text, _ = decode(output)
        if text[0]:
            texts.append(text[0])
    return "\n".join(texts)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("bundle", type=Path)
    parser.add_argument("--fixtures", type=Path, default=Path("internal/ocr/testdata"))
    parser.add_argument("--report", type=Path, default=Path("build/ocr-verification.json"))
    args = parser.parse_args()
    bundle = args.bundle.resolve()
    rows = []
    for fixture in sorted(args.fixtures.glob("*.png")):
        started = time.monotonic()
        worker = subprocess.run([str(bundle / "GrabVaultOCR.exe"), str(bundle)],
                                input=fixture.read_bytes(), capture_output=True,
                                check=True, timeout=30)
        elapsed = time.monotonic() - started
        native = json.loads(worker.stdout)["text"]
        expected = reference(bundle, cv2.imread(str(fixture)))
        row = dict(fixture=fixture.name, seconds=elapsed, native=native,
                   reference=expected, matches=native == expected)
        rows.append(row)
        print(json.dumps(row, ensure_ascii=False), flush=True)
    if not rows:
        raise SystemExit("No test images found")
    args.report.parent.mkdir(parents=True, exist_ok=True)
    args.report.write_text(json.dumps(rows, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    if not all(row["matches"] for row in rows):
        raise SystemExit("Native output differs from the reference; inspect the report")


if __name__ == "__main__":
    main()

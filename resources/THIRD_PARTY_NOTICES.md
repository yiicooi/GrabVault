# Third-party notices

GrabVault includes the following components. Full license texts are in the adjacent `licenses` directory.

| Component | Version | License file |
| --- | --- | --- |
| MyGo | v1.0.0-beta.4 | mygo.txt |
| purego | v0.11.1 | purego.txt |
| go-text/typesetting | v0.3.5 | typesetting.txt, harfbuzz.txt |
| Go x/image, x/net, x/sys, x/text and bundled Go fonts | versions pinned in go.mod | go-image.txt, go-net.txt, go-sys.txt, go-text.txt |
| Go runtime | Go 1.27.3 | go-runtime.txt |
| SQLite (MyGo Sqlitecore) | prebuilt artifact pinned by MyGo v1.0.0-beta.4 | sqlite.txt |

SQLite is in the public domain. Its official license statement is at https://www.sqlite.org/copyright.html. The Sqlitecore adapter is part of MyGo, covered by its MIT license.

Windows x64 releases also contain an `ocr` directory. Its complete license texts,
ONNX Runtime third-party notices, and SHA-256 manifest are included beside the worker.

| OCR component | Pinned version/source | License file in `ocr` |
| --- | --- | --- |
| PaddleOCR PP-OCRv6 small detector, recognizer and character dictionary | Official PaddlePaddle ONNX model revisions and dictionary commit recorded in `cmd/ocr-assets/dependencies.json` | LICENSE-PaddleOCR.txt (Apache-2.0) |
| ONNX Runtime CPU | Microsoft.ML.OnnxRuntime 1.32.0 NuGet package | LICENSE-ONNXRuntime.txt (MIT), ONNXRuntime-ThirdPartyNotices.txt |
| OpenCV core, imgproc, imgcodecs with bundled zlib/libpng | 4.12.0, limited static build | LICENSE-OpenCV.txt (Apache-2.0), OpenCV-ThirdPartyNotices.txt |
| Clipper2 | Clipper2_1.5.4 | LICENSE-Clipper2.txt (Boost Software License 1.0) |
| Microsoft Visual C++ Runtime | Redistributable files from the build toolchain | Distributed under the Visual Studio redistribution terms: https://visualstudio.microsoft.com/license-terms/ |

The model weights are derived from PaddleOCR and remain under their upstream Apache-2.0 license. This application does not use RapidOCR. The native pipeline follows PaddleOCR's published DB detection, perspective cropping and CTC decoding conventions; retained upstream license and attribution apply to the adapted processing logic.

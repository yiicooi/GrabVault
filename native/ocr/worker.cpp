// PP-OCRv6 small inference pipeline. Pre/post-processing follows PaddleOCR's
// DB detector and CTC recognizer conventions. See THIRD_PARTY_NOTICES.md.
#ifdef _WIN32
#define ORT_API_MANUAL_INIT
#define NOMINMAX
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#endif
#include <onnxruntime_cxx_api.h>
#include <opencv2/core.hpp>
#include <opencv2/imgcodecs.hpp>
#include <opencv2/imgproc.hpp>
#include <clipper2/clipper.h>
#include <algorithm>
#include <array>
#include <cmath>
#include <filesystem>
#include <fstream>
#include <iostream>
#include <iterator>
#include <stdexcept>
#include <string>
#include <thread>
#include <vector>
#ifdef _WIN32
#include <fcntl.h>
#include <io.h>
#endif

using Box = std::array<cv::Point2f, 4>;

#ifdef _WIN32
// Do not import ORT by basename: Windows can resolve that import to a different
// runtime before main. Bind the C++ API only after loading the bundled DLL by
// absolute path and checking the requested API version.
class RuntimeLibrary {
    HMODULE module_;
public:
    explicit RuntimeLibrary(const std::filesystem::path& directory) : module_(nullptr) {
        auto path = std::filesystem::absolute(directory / L"onnxruntime.dll").make_preferred();
        module_ = LoadLibraryExW(path.c_str(), nullptr,
            LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR | LOAD_LIBRARY_SEARCH_SYSTEM32);
        if (!module_) {
            DWORD error = GetLastError();
            throw std::runtime_error("Cannot load bundled ONNX Runtime: path=" +
                path.u8string() + ", Windows error=" + std::to_string(error));
        }
        try {
            auto entry = reinterpret_cast<decltype(&OrtGetApiBase)>(GetProcAddress(module_, "OrtGetApiBase"));
            if (!entry) throw std::runtime_error("Bundled ONNX Runtime has no OrtGetApiBase: " + path.u8string());
            std::vector<wchar_t> loaded(32768);
            DWORD length = GetModuleFileNameW(module_, loaded.data(), DWORD(loaded.size()));
            if (!length || length >= loaded.size()) throw std::runtime_error("Cannot inspect loaded ONNX Runtime path");
            std::filesystem::path actual(std::wstring(loaded.data(), length));
            if (!std::filesystem::equivalent(path, actual))
                throw std::runtime_error("Unexpected ONNX Runtime path: " + actual.u8string());
            const OrtApiBase* base = entry();
            if (!base || !base->GetApi || !base->GetVersionString)
                throw std::runtime_error("Invalid ONNX Runtime entry point: " + actual.u8string());
            const char* version = base->GetVersionString();
            const OrtApi* api = base->GetApi(ORT_API_VERSION);
            if (!api) throw std::runtime_error("ONNX Runtime API mismatch: required=" +
                std::to_string(ORT_API_VERSION) + ", loaded=" + (version ? version : "unknown") +
                ", path=" + actual.u8string());
            Ort::InitApi(api);
            std::cerr << "OCR runtime: version=" << (version ? version : "unknown")
                << ", path=" << actual.u8string() << '\n';
        } catch (...) {
            FreeLibrary(module_);
            throw;
        }
    }
    ~RuntimeLibrary() { FreeLibrary(module_); }
    RuntimeLibrary(const RuntimeLibrary&) = delete;
    RuntimeLibrary& operator=(const RuntimeLibrary&) = delete;
};
#endif

static std::string json_string(const std::string& text) {
    std::string out = "\"";
    const char* hex = "0123456789abcdef";
    for (unsigned char c : text) {
        if (c == '"' || c == '\\') { out += '\\'; out += char(c); }
        else if (c < 32) { out += "\\u00"; out += hex[c >> 4]; out += hex[c & 15]; }
        else out += char(c);
    }
    return out + '"';
}

static Box ordered_box(const cv::RotatedRect& rect) {
    Box points;
    rect.points(points.data());
    std::sort(points.begin(), points.end(), [](auto a, auto b) { return a.x < b.x; });
    auto top_left = points[0].y < points[1].y ? points[0] : points[1];
    auto bottom_left = points[0].y < points[1].y ? points[1] : points[0];
    auto top_right = points[2].y < points[3].y ? points[2] : points[3];
    auto bottom_right = points[2].y < points[3].y ? points[3] : points[2];
    return {top_left, top_right, bottom_right, bottom_left};
}

static std::vector<float> tensor(const cv::Mat& image, int width, int height, bool detector) {
    int resized_width = detector ? width : std::min(width, int(std::ceil(double(height) * image.cols / image.rows)));
    cv::Mat resized;
    cv::resize(image, resized, cv::Size(resized_width, height), 0, 0, cv::INTER_LINEAR);
    const float means[] = {0.485f, 0.456f, 0.406f};
    const float stds[] = {0.229f, 0.224f, 0.225f};
    std::vector<float> data(size_t(3) * width * height, 0.f);
    // PaddleOCR's inference configuration decodes into BGR, including for
    // normalization; do not silently swap the channels to RGB.
    for (int y = 0; y < height; ++y) {
        auto row = resized.ptr<cv::Vec3b>(y);
        for (int x = 0; x < resized_width; ++x) {
            for (int c = 0; c < 3; ++c) {
                float value = row[x][c] / 255.f;
                data[(size_t(c) * height + y) * width + x] = detector ? (value - means[c]) / stds[c] : (value - 0.5f) / 0.5f;
            }
        }
    }
    return data;
}

static Ort::Value infer(Ort::Session& session, std::vector<float>& data, int width, int height) {
    const int64_t shape[] = {1, 3, height, width};
    auto memory = Ort::MemoryInfo::CreateCpu(OrtArenaAllocator, OrtMemTypeDefault);
    auto input = Ort::Value::CreateTensor<float>(memory, data.data(), data.size(), shape, 4);
    Ort::AllocatorWithDefaultOptions allocator;
    auto input_name = session.GetInputNameAllocated(0, allocator);
    auto output_name = session.GetOutputNameAllocated(0, allocator);
    const char* inputs[] = {input_name.get()};
    const char* outputs[] = {output_name.get()};
    auto values = session.Run(Ort::RunOptions{nullptr}, inputs, &input, 1, outputs, 1);
    return std::move(values.front());
}

static float box_score(const cv::Mat& probabilities, const Box& box) {
    std::vector<cv::Point> points;
    for (auto p : box) points.emplace_back(int(std::floor(p.x)), int(std::floor(p.y)));
    cv::Rect bounds = cv::boundingRect(points) & cv::Rect(0, 0, probabilities.cols, probabilities.rows);
    if (bounds.empty()) return 0;
    for (auto& p : points) p -= bounds.tl();
    cv::Mat mask = cv::Mat::zeros(bounds.size(), CV_8UC1);
    cv::fillConvexPoly(mask, points, cv::Scalar(1));
    return float(cv::mean(probabilities(bounds), mask)[0]);
}

static std::vector<Box> detect(Ort::Session& session, const cv::Mat& image) {
    double ratio = std::min(1.0, 2048.0 / std::max(image.cols, image.rows));
    int width = std::max(32, int(std::round(image.cols * ratio / 32.0)) * 32);
    int height = std::max(32, int(std::round(image.rows * ratio / 32.0)) * 32);
    auto data = tensor(image, width, height, true);
    auto result = infer(session, data, width, height);
    auto shape = result.GetTensorTypeAndShapeInfo().GetShape();
    if (shape.size() != 4 || shape[0] != 1 || shape[1] != 1 || shape[2] != height || shape[3] != width)
        throw std::runtime_error("Unexpected detection model output");
    cv::Mat probabilities(height, width, CV_32FC1, result.GetTensorMutableData<float>());
    cv::Mat bitmap;
    cv::compare(probabilities, 0.2, bitmap, cv::CMP_GT);
    std::vector<std::vector<cv::Point>> contours;
    cv::findContours(bitmap, contours, cv::RETR_LIST, cv::CHAIN_APPROX_SIMPLE);
    std::vector<Box> boxes;
    for (size_t i = 0; i < std::min(contours.size(), size_t(3000)); ++i) {
        if (contours[i].size() < 3) continue;
        auto rect = cv::minAreaRect(contours[i]);
        if (std::min(rect.size.width, rect.size.height) < 3) continue;
        Box box = ordered_box(rect);
        if (box_score(probabilities, box) < 0.45f) continue;
        Clipper2Lib::PathD polygon;
        for (auto p : box) polygon.emplace_back(p.x, p.y);
        double perimeter = 2.0 * (rect.size.width + rect.size.height);
        double distance = std::abs(Clipper2Lib::Area(polygon)) * 1.4 / perimeter;
        auto expanded = Clipper2Lib::InflatePaths(Clipper2Lib::PathsD{polygon}, distance,
            Clipper2Lib::JoinType::Round, Clipper2Lib::EndType::Polygon);
        if (expanded.size() != 1 || expanded[0].size() < 3) continue;
        std::vector<cv::Point2f> points;
        for (auto p : expanded[0]) points.emplace_back(float(p.x), float(p.y));
        rect = cv::minAreaRect(points);
        if (std::min(rect.size.width, rect.size.height) < 5) continue;
        box = ordered_box(rect);
        for (auto& p : box) {
            p.x = float(std::clamp(std::round(double(p.x) / width * image.cols), 0.0, double(image.cols - 1)));
            p.y = float(std::clamp(std::round(double(p.y) / height * image.rows), 0.0, double(image.rows - 1)));
        }
        if (cv::norm(box[0] - box[1]) > 3 && cv::norm(box[0] - box[3]) > 3) boxes.push_back(box);
    }
    std::stable_sort(boxes.begin(), boxes.end(), [](auto& a, auto& b) {
        return a[0].y == b[0].y ? a[0].x < b[0].x : a[0].y < b[0].y;
    });
    // Match PaddleOCR's local reading-order correction without a non-transitive
    // sort comparator for boxes whose baselines are close together.
    for (size_t i = 1; i < boxes.size(); ++i) {
        for (size_t j = i; j > 0 && std::abs(boxes[j][0].y - boxes[j-1][0].y) < 10 && boxes[j][0].x < boxes[j-1][0].x; --j)
            std::swap(boxes[j], boxes[j-1]);
    }
    return boxes;
}

static cv::Mat crop_line(const cv::Mat& image, const Box& box) {
    int width = std::max(1, int(std::max(cv::norm(box[0]-box[1]), cv::norm(box[2]-box[3]))));
    int height = std::max(1, int(std::max(cv::norm(box[0]-box[3]), cv::norm(box[1]-box[2]))));
    Box target = {cv::Point2f(0,0), cv::Point2f(float(width),0), cv::Point2f(float(width),float(height)), cv::Point2f(0,float(height))};
    cv::Mat cropped;
    cv::warpPerspective(image, cropped, cv::getPerspectiveTransform(box.data(), target.data()), cv::Size(width,height), cv::INTER_CUBIC, cv::BORDER_REPLICATE);
    if (float(height) / width >= 1.5f) cv::rotate(cropped, cropped, cv::ROTATE_90_COUNTERCLOCKWISE);
    return cropped;
}

static std::string recognize(Ort::Session& session, const cv::Mat& image, const std::vector<std::string>& keys) {
    int width = std::clamp(int(std::ceil(48.0 * image.cols / image.rows)), 320, 3200);
    auto data = tensor(image, width, 48, false);
    auto result = infer(session, data, width, 48);
    auto shape = result.GetTensorTypeAndShapeInfo().GetShape();
    if (shape.size() != 3 || shape[0] != 1 || shape[2] != int64_t(keys.size()))
        throw std::runtime_error("Recognition model and dictionary do not match");
    const float* scores = result.GetTensorData<float>();
    std::string text;
    int64_t previous = -1;
    for (int64_t t = 0; t < shape[1]; ++t) {
        const float* row = scores + t * shape[2];
        int64_t index = std::max_element(row, row + shape[2]) - row;
        if (index != 0 && index != previous) text += keys[size_t(index)];
        previous = index;
    }
    return text;
}

static int run(const std::filesystem::path& directory) {
#ifdef _WIN32
    _setmode(_fileno(stdin), _O_BINARY);
    _setmode(_fileno(stdout), _O_BINARY);
#endif
    // The application already bounds screenshot size; also bound input when
    // someone invokes the helper directly.
    std::vector<unsigned char> encoded;
    std::array<char, 65536> chunk;
    while (std::cin.read(chunk.data(), chunk.size()) || std::cin.gcount()) {
        if (encoded.size() + size_t(std::cin.gcount()) > 256u * 1024 * 1024) throw std::runtime_error("Image is too large");
        encoded.insert(encoded.end(), chunk.data(), chunk.data() + std::cin.gcount());
    }
    cv::Mat image = cv::imdecode(encoded, cv::IMREAD_COLOR);
    if (image.empty()) throw std::runtime_error("Invalid PNG input");
    if (image.total() > 64u * 1024 * 1024) throw std::runtime_error("Image dimensions are too large");
    cv::setNumThreads(1);
    std::ifstream dict(directory / "keys.txt", std::ios::binary);
    if (!dict) throw std::runtime_error("Missing character dictionary");
    std::vector<std::string> keys{std::string()}; // CTC blank at index 0.
    for (std::string line; std::getline(dict, line);) {
        if (!line.empty() && line.back() == '\r') line.pop_back();
        keys.push_back(line);
    }
    keys.emplace_back(" "); // Official CTCLabelDecode(use_space_char=True).
    if (keys.size() != 18710) throw std::runtime_error("Invalid PP-OCRv6 dictionary");
    Ort::Env env(ORT_LOGGING_LEVEL_WARNING, "GrabVaultOCR");
    env.DisableTelemetryEvents();
    Ort::SessionOptions options;
    options.SetIntraOpNumThreads(int(std::min(4u, std::max(1u, std::thread::hardware_concurrency()))));
    options.SetInterOpNumThreads(1);
    options.SetGraphOptimizationLevel(GraphOptimizationLevel::ORT_ENABLE_ALL);
    Ort::Session detector(env, (directory / "det.onnx").c_str(), options);
    Ort::Session recognizer(env, (directory / "rec.onnx").c_str(), options);
    std::string text;
    for (const auto& box : detect(detector, image)) {
        auto line = recognize(recognizer, crop_line(image, box), keys);
        if (line.empty()) continue;
        if (!text.empty()) text += '\n';
        text += line;
        if (text.size() > 1024u * 1024) throw std::runtime_error("Too much text; select a smaller region");
    }
    std::cout << "{\"text\":" << json_string(text) << "}\n";
    return 0;
}

#ifdef _WIN32
int wmain(int argc, wchar_t** argv) {
#else
int main(int argc, char** argv) {
#endif
    try {
        if (argc != 2) throw std::runtime_error("Expected model directory argument");
#ifdef _WIN32
        RuntimeLibrary runtime{std::filesystem::path(argv[1])};
#endif
        return run(std::filesystem::path(argv[1]));
    } catch (const std::exception& error) {
        std::cerr << "OCR: " << error.what() << '\n';
        std::cout << "{\"error\":" << json_string(error.what()) << "}\n";
        return 1;
    }
}

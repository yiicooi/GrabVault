// Emulate the API negotiation failure of ONNX Runtime 1.17.1. No inference,
// models, image data, or actual old runtime is needed for this regression test.
#include <onnxruntime_c_api.h>

static const OrtApi* ORT_API_CALL get_api(uint32_t) noexcept { return nullptr; }
static const char* ORT_API_CALL get_version() noexcept { return "1.17.1"; }
static const OrtApiBase api_base{get_api, get_version};

// Inherit the header's linkage and declaration. Export through the .def file
// instead of adding a different DLL linkage attribute to this definition.
ORT_EXPORT const OrtApiBase* ORT_API_CALL OrtGetApiBase(void) NO_EXCEPTION {
    return &api_base;
}

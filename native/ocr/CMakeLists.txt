cmake_minimum_required(VERSION 3.24)
project(GrabVaultOCR LANGUAGES C CXX)
set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
if(MSVC)
  set(CMAKE_MSVC_RUNTIME_LIBRARY "MultiThreaded$<$<CONFIG:Debug>:Debug>DLL")
endif()

foreach(dep ONNXRUNTIME_ROOT OPENCV_SOURCE CLIPPER_SOURCE)
  if(NOT IS_DIRECTORY "${${dep}}")
    message(FATAL_ERROR "${dep} is missing; run go run ./cmd/ocr-assets first")
  endif()
endforeach()

# Compile only the image operations used by the OCR pipeline. No camera,
# network, video, GUI, GPU or extra model/runtime downloads at configure time.
set(BUILD_LIST core,imgproc,imgcodecs CACHE STRING "" FORCE)
set(BUILD_SHARED_LIBS OFF CACHE BOOL "" FORCE)
foreach(opt BUILD_WITH_STATIC_CRT BUILD_TESTS BUILD_PERF_TESTS BUILD_EXAMPLES BUILD_opencv_apps
    BUILD_JAVA BUILD_opencv_python2 BUILD_opencv_python3 WITH_IPP WITH_ITT
    WITH_OPENCL WITH_OPENEXR WITH_WEBP WITH_JPEG WITH_TIFF WITH_JASPER
    WITH_AVIF WITH_OPENJPEG WITH_FFMPEG WITH_GSTREAMER WITH_GTK WITH_QT WITH_V4L
    WITH_LAPACK WITH_EIGEN WITH_PROTOBUF OPENCV_ENABLE_NONFREE)
  set(${opt} OFF CACHE BOOL "" FORCE)
endforeach()
set(WITH_PNG ON CACHE BOOL "" FORCE)
set(BUILD_PNG ON CACHE BOOL "" FORCE)
set(BUILD_ZLIB ON CACHE BOOL "" FORCE)
set(CPU_BASELINE SSE2 CACHE STRING "" FORCE)
set(CPU_DISPATCH "" CACHE STRING "" FORCE)
set(OPENCV_FORCE_3RDPARTY_BUILD ON CACHE BOOL "" FORCE)
set(OPENCV_SKIP_PYTHON_LOADER ON CACHE BOOL "" FORCE)
set(OPENCV_GENERATE_SETUPVARS OFF CACHE BOOL "" FORCE)
set(OPENCV_DOWNLOAD_PATH "${CMAKE_BINARY_DIR}/unused-downloads" CACHE PATH "" FORCE)
add_subdirectory("${OPENCV_SOURCE}" opencv EXCLUDE_FROM_ALL)

add_library(clipper STATIC "${CLIPPER_SOURCE}/CPP/Clipper2Lib/src/clipper.engine.cpp"
  "${CLIPPER_SOURCE}/CPP/Clipper2Lib/src/clipper.offset.cpp"
  "${CLIPPER_SOURCE}/CPP/Clipper2Lib/src/clipper.rectclip.cpp")
target_include_directories(clipper PUBLIC "${CLIPPER_SOURCE}/CPP/Clipper2Lib/include")
add_library(onnxruntime SHARED IMPORTED)
if(WIN32)
  set_target_properties(onnxruntime PROPERTIES
    IMPORTED_IMPLIB "${ONNXRUNTIME_ROOT}/lib/onnxruntime.lib"
    IMPORTED_LOCATION "${ONNXRUNTIME_ROOT}/lib/onnxruntime.dll")
else()
  set_target_properties(onnxruntime PROPERTIES IMPORTED_LOCATION "${ONNXRUNTIME_ROOT}/lib/libonnxruntime.so")
endif()
target_include_directories(onnxruntime INTERFACE "${ONNXRUNTIME_ROOT}/include")
add_executable(GrabVaultOCR worker.cpp)
target_include_directories(GrabVaultOCR PRIVATE "${OPENCV_SOURCE}/modules/core/include"
  "${OPENCV_SOURCE}/modules/imgproc/include" "${OPENCV_SOURCE}/modules/imgcodecs/include"
  "${CMAKE_BINARY_DIR}" "${ONNXRUNTIME_ROOT}/include")
target_link_libraries(GrabVaultOCR PRIVATE opencv_core opencv_imgproc opencv_imgcodecs clipper)
if(NOT WIN32)
  target_link_libraries(GrabVaultOCR PRIVATE onnxruntime)
else()
  # Test-only incompatible runtime. Never install it into the OCR bundle.
  add_library(GrabVaultOCRTestRuntime SHARED EXCLUDE_FROM_ALL
    testdata/runtime_mismatch.cpp testdata/runtime_mismatch.def)
  target_include_directories(GrabVaultOCRTestRuntime PRIVATE "${ONNXRUNTIME_ROOT}/include")
  set_target_properties(GrabVaultOCRTestRuntime PROPERTIES PREFIX "" OUTPUT_NAME "onnxruntime"
    RUNTIME_OUTPUT_DIRECTORY "${CMAKE_BINARY_DIR}/runtime-fixture"
    RUNTIME_OUTPUT_DIRECTORY_RELEASE "${CMAKE_BINARY_DIR}/runtime-fixture")
endif()
if(MSVC)
  target_compile_options(GrabVaultOCR PRIVATE /utf-8 /W4)
  # Ship a complete portable bundle without requiring a VC redistributable
  # installation. ONNX Runtime's DLL dependencies are staged by the build script.
else()
  target_compile_options(GrabVaultOCR PRIVATE -Wall -Wextra -Wpedantic)
  set_target_properties(GrabVaultOCR PROPERTIES BUILD_RPATH "$ORIGIN;${ONNXRUNTIME_ROOT}/lib")
endif()
if(MINGW)
  target_link_options(GrabVaultOCR PRIVATE -municode -static)
endif()
install(TARGETS GrabVaultOCR RUNTIME DESTINATION .)

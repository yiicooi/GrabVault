// Package macnative contains the small Objective-C bridge shared by macOS
// screenshot capture and the isolated Vision OCR worker. It requires no cgo.
package macnative

import (
	"fmt"
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

func Load(name string) (uintptr, error) {
	return purego.Dlopen("/System/Library/Frameworks/"+name+".framework/"+name, purego.RTLD_NOW|purego.RTLD_GLOBAL)
}

func Send(id objc.ID, selector string, args ...any) objc.ID {
	return id.Send(objc.RegisterName(selector), args...)
}

func Class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }

// Pool must be drained on the same OS thread on which it was created.
func Pool() func() {
	runtime.LockOSThread()
	pool := Send(Class("NSAutoreleasePool"), "new")
	return func() { Send(pool, "drain"); runtime.UnlockOSThread() }
}

func String(value string) objc.ID {
	return Send(Class("NSString"), "stringWithUTF8String:", value)
}

func GoString(value objc.ID) string {
	if value == 0 {
		return ""
	}
	// A typed return copies the C string before its autorelease pool drains.
	return objc.Send[string](value, objc.RegisterName("UTF8String"))
}

func Error(value objc.ID) error {
	if value == 0 {
		return fmt.Errorf("macOS 未返回有效结果")
	}
	return fmt.Errorf("%s", GoString(Send(value, "localizedDescription")))
}

func Array(items ...objc.ID) objc.ID {
	var ptr unsafe.Pointer
	if len(items) > 0 {
		ptr = unsafe.Pointer(&items[0])
	}
	a := Send(Class("NSArray"), "arrayWithObjects:count:", ptr, uintptr(len(items)))
	runtime.KeepAlive(items)
	return a
}

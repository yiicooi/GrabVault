//go:build windows

package update

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func startHelper(executable, file string) error {
	cmd := exec.Command(executable, helperFlag, file)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.DETACHED_PROCESS}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
func restart(executable string) error {
	cmd := exec.Command(executable)
	cmd.Dir = filepath.Dir(executable)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
func runPlan(p plan) error {
	if p.Parent <= 0 || !filepath.IsAbs(p.Executable) {
		return errors.New("更新助手参数无效")
	}
	helper, err := os.Executable()
	if err != nil {
		return err
	}
	if !strings.EqualFold(filepath.Clean(helper), filepath.Join(p.Package.Dir, "GrabVault-update-helper.exe")) || p.Payload != filepath.Join(p.Package.Dir, "payload") || !strings.EqualFold(filepath.Base(p.Executable), "GrabVault.exe") {
		return errors.New("更新助手参数无效")
	}
	process, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(p.Parent))
	if err == nil {
		result, waitErr := windows.WaitForSingleObject(process, 90000)
		windows.CloseHandle(process)
		if waitErr != nil {
			return waitErr
		}
		if result != windows.WAIT_OBJECT_0 {
			return errors.New("等待 GrabVault 退出超时，请重试更新")
		}
	} else if !errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return err
	}
	if err = verifyPackage(p.Package); err != nil {
		_ = restart(p.Executable)
		return err
	}
	if p.Package.Mode == Installer {
		command := exec.Command(p.Package.Path)
		if err = command.Run(); err != nil {
			_ = restart(p.Executable)
			return fmt.Errorf("安装程序未完成：%w", err)
		}
	} else if p.Package.Mode == Portable {
		if err = applyPortable(p.Payload, filepath.Dir(p.Executable), replaceFile); err != nil {
			_ = restart(p.Executable)
			return err
		}
		if err = restart(p.Executable); err != nil {
			return err
		}
	} else {
		return errors.New("更新包与当前运行方式不匹配")
	}
	p.Package.Cleanup()
	return nil
}
func reportInstallError(err error) {
	title, _ := windows.UTF16PtrFromString("GrabVault update")
	message, _ := windows.UTF16PtrFromString("更新未完成 / Update could not finish.\n" + err.Error())
	windows.NewLazySystemDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(message)), uintptr(unsafe.Pointer(title)), 0x10)
}

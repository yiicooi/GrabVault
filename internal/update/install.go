package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const helperFlag = "--grabvault-apply-update"

type plan struct {
	Package             Package
	Parent              int
	Executable, Payload string
}

func verifyPackage(pkg Package) error {
	if !filepath.IsAbs(pkg.Dir) || !strings.HasPrefix(filepath.Base(pkg.Dir), "update-") || filepath.Dir(pkg.Path) != pkg.Dir || (pkg.Mode != Installer && pkg.Mode != Portable) {
		return errors.New("更新文件路径无效")
	}
	info, err := os.Stat(pkg.Path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxDownload {
		return errors.New("更新文件无效")
	}
	file, err := os.Open(pkg.Path)
	if err != nil {
		return err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err = io.Copy(hash, file); err != nil {
		return err
	}
	if hex.EncodeToString(hash.Sum(nil)) != pkg.SHA256 {
		return errors.New("更新文件校验失败，请重新下载")
	}
	return nil
}

// Install prepares a detached helper. It waits for the current process to exit
// before running the installer or replacing the portable directory.
func Install(ctx context.Context, pkg Package) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := verifyPackage(pkg); err != nil {
		return err
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	if pkg.Mode != DetectMode(executable) {
		return errors.New("更新包与当前运行方式不匹配")
	}
	payload := filepath.Join(pkg.Dir, "payload")
	if pkg.Mode == Portable {
		if err = os.RemoveAll(payload); err != nil {
			return err
		}
		if err = os.Mkdir(payload, 0700); err != nil {
			return err
		}
		if err = extractPortable(pkg.Path, payload); err != nil {
			os.RemoveAll(payload)
			return err
		}
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	helper := filepath.Join(pkg.Dir, "GrabVault-update-helper.exe")
	if err = os.Remove(helper); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err = copyFile(executable, helper); err != nil {
		return err
	}
	configuration := plan{Package: pkg, Parent: os.Getpid(), Executable: executable, Payload: payload}
	data, err := json.Marshal(configuration)
	if err != nil {
		return err
	}
	file := filepath.Join(pkg.Dir, "plan.json")
	if err = os.WriteFile(file, data, 0600); err != nil {
		return err
	}
	return startHelper(helper, file)
}

// RunHelper is handled before the UI or single-instance lock is initialized.
func RunHelper(args []string) (bool, error) {
	if len(args) == 0 || args[0] != helperFlag {
		return false, nil
	}
	if len(args) != 2 {
		return true, errors.New("更新助手参数无效")
	}
	data, err := os.ReadFile(args[1])
	if err != nil {
		return true, err
	}
	var configuration plan
	if err = json.Unmarshal(data, &configuration); err != nil {
		return true, err
	}
	err = runPlan(configuration)
	if err != nil {
		_ = os.WriteFile(filepath.Join(configuration.Package.Dir, "update-error.txt"), []byte(err.Error()), 0600)
		reportInstallError(err)
	}
	return true, err
}

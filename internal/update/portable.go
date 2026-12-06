package update

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

func copyFile(source, target string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err == nil {
		err = out.Sync()
	}
	return errors.Join(err, out.Close())
}
func extractPortable(archive, destination string) error {
	reader, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer reader.Close()
	var total uint64
	seen := map[string]bool{}
	if len(reader.File) > 20000 {
		return errors.New("更新压缩包文件过多")
	}
	for _, entry := range reader.File {
		name := entry.Name
		if !strings.HasPrefix(name, "GrabVault/") || strings.ContainsAny(name, "\\:") || path.Clean(name) != strings.TrimSuffix(name, "/") || entry.Mode()&os.ModeSymlink != 0 {
			return errors.New("更新压缩包路径无效")
		}
		relative := strings.TrimPrefix(name, "GrabVault/")
		if relative == "" {
			continue
		}
		key := strings.ToLower(relative)
		if seen[key] {
			return errors.New("更新压缩包存在重复文件")
		}
		seen[key] = true
		target := filepath.Join(destination, filepath.FromSlash(relative))
		if entry.FileInfo().IsDir() {
			if err = os.MkdirAll(target, 0700); err != nil {
				return err
			}
			continue
		}
		if !entry.Mode().IsRegular() {
			return errors.New("更新压缩包包含不支持的文件")
		}
		total += entry.UncompressedSize64
		if total > 2<<30 || entry.UncompressedSize64 > 1<<30 {
			return errors.New("更新压缩包解压后过大")
		}
		if err = os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return err
		}
		input, e := entry.Open()
		if e != nil {
			return e
		}
		output, e := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			input.Close()
			return e
		}
		n, e := io.Copy(output, io.LimitReader(input, int64(entry.UncompressedSize64)+1))
		e = errors.Join(e, input.Close(), output.Close())
		if e != nil {
			return e
		}
		if uint64(n) != entry.UncompressedSize64 {
			return errors.New("更新压缩包文件大小不一致")
		}
	}
	for _, name := range []string{"GrabVault.exe", "Sqlitecore.dll"} {
		info, e := os.Stat(filepath.Join(destination, name))
		if e != nil || !info.Mode().IsRegular() {
			return errors.New("更新压缩包缺少程序文件")
		}
	}
	if info, e := os.Stat(filepath.Join(destination, "ocr")); e != nil || !info.IsDir() {
		return errors.New("更新压缩包缺少 OCR 资源")
	}
	return nil
}
func safeParents(root, relative string) error {
	current := root
	for _, part := range strings.Split(filepath.ToSlash(relative), "/") {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return errors.New("更新目录中存在符号链接")
		}
	}
	return nil
}

// replaceFile stages on the destination volume before replacing a file. It
// never tries to rename across volumes (portable installs may live on USB).
func replaceFile(source, target string) error {
	temp, err := os.CreateTemp(filepath.Dir(target), ".grabvault-update-*")
	if err != nil {
		return err
	}
	name := temp.Name()
	temp.Close()
	os.Remove(name)
	defer os.Remove(name)
	if err = copyFile(source, name); err != nil {
		return err
	}
	if err = os.Chmod(name, 0755); err != nil {
		return err
	}
	if err = os.Remove(target); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.Rename(name, target)
}
func applyPortable(source, target string, replace func(string, string) error) error {
	target, err := filepath.EvalSymlinks(target)
	if err != nil {
		return err
	}
	if !filepath.IsAbs(target) || filepath.Dir(target) == target {
		return errors.New("更新目标目录无效")
	}
	type change struct {
		relative, backup string
		existed          bool
	}
	var changes []change
	backup := filepath.Join(filepath.Dir(source), "backup")
	err = filepath.WalkDir(source, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return errors.New("更新文件不允许符号链接")
		}
		relative, err := filepath.Rel(source, name)
		if err != nil {
			return err
		}
		if err = safeParents(target, relative); err != nil {
			return err
		}
		item := change{relative: relative, backup: filepath.Join(backup, relative)}
		if info, e := os.Lstat(filepath.Join(target, relative)); e == nil {
			if !info.Mode().IsRegular() {
				return errors.New("更新目标不是普通文件")
			}
			item.existed = true
			if e = os.MkdirAll(filepath.Dir(item.backup), 0700); e != nil {
				return e
			}
			if e = copyFile(filepath.Join(target, relative), item.backup); e != nil {
				return e
			}
		} else if !errors.Is(e, fs.ErrNotExist) {
			return e
		}
		changes = append(changes, item)
		return nil
	})
	if err != nil {
		return err
	}
	for i, item := range changes {
		destination := filepath.Join(target, item.relative)
		err = os.MkdirAll(filepath.Dir(destination), 0755)
		if err == nil {
			err = replace(filepath.Join(source, item.relative), destination)
		}
		if err == nil {
			continue
		}
		// Include the failed replacement: its old file may already have been removed.
		for j := i; j >= 0; j-- {
			previous := changes[j]
			file := filepath.Join(target, previous.relative)
			var restore error
			if previous.existed {
				restore = replace(previous.backup, file)
			} else {
				restore = os.Remove(file)
				if errors.Is(restore, fs.ErrNotExist) {
					restore = nil
				}
			}
			err = errors.Join(err, restore)
		}
		return fmt.Errorf("更新失败，已尝试恢复原文件：%w", err)
	}
	return nil
}

package history

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const MaxFilePaths = 1000
const MaxFileData = 1024 * 1024

// File paths are JSON, so spaces, Unicode and even newlines round-trip intact.
// Files remain at their original locations; history never owns their contents.
func NewFiles(paths []string) (Content, error) {
	if len(paths) == 0 {
		return Content{}, ErrEmpty
	}
	if len(paths) > MaxFilePaths {
		return Content{}, fmt.Errorf("一次最多记录 %d 个文件或文件夹", MaxFilePaths)
	}
	for _, path := range paths {
		if !utf8.ValidString(path) || !filepath.IsAbs(path) || strings.ContainsRune(path, 0) {
			return Content{}, fmt.Errorf("无效的文件路径：%q", path)
		}
	}
	data, err := json.Marshal(paths)
	if err != nil {
		return Content{}, err
	}
	if len(data) > MaxFileData {
		return Content{}, fmt.Errorf("文件路径列表超过 1 MB，未记录")
	}
	name := filepath.Base(paths[0])
	if len(paths) > 1 {
		name += fmt.Sprintf(" 等 %d 项", len(paths))
	}
	return Content{Kind: Files, Data: data, Name: preview(name, 72)}, nil
}

func (c Content) FilePaths() ([]string, error) {
	if c.Kind != Files || len(c.Data) > MaxFileData {
		return nil, ErrEmpty
	}
	var paths []string
	if err := json.Unmarshal(c.Data, &paths); err != nil {
		return nil, fmt.Errorf("读取文件路径列表：%w", err)
	}
	if _, err := NewFiles(paths); err != nil {
		return nil, err
	}
	return paths, nil
}

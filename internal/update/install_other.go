//go:build !windows

package update

import "errors"

func startHelper(string, string) error { return errors.New("当前平台不支持自动安装更新") }
func runPlan(plan) error               { return errors.New("当前平台不支持自动安装更新") }
func reportInstallError(error)         {}

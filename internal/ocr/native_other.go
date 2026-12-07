//go:build !darwin

package ocr

func nativeRecognizer() Recognizer     { return nil }
func RunHelper([]string) (bool, error) { return false, nil }

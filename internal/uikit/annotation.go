package uikit

import (
	"fmt"
)

var AnnotationWidths = func() []string {
	widths := make([]string, 0, 14)
	for width := 3; width <= 16; width++ {
		widths = append(widths, fmt.Sprint(width))
	}
	return widths
}()

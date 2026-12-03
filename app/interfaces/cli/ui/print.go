package ui

import (
	"fmt"
	"io"
)

// PrintInfo writes an informational line to w.
func PrintInfo(w io.Writer, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	_, _ = fmt.Fprintf(w, "%s %s\n", StyleInfo("info"), StyleCLIDescription(msg))
}

// PrintSuccess writes a success line to w.
func PrintSuccess(w io.Writer, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	_, _ = fmt.Fprintf(w, "%s %s\n", StyleSuccess("ok"), StyleCLIDescription(msg))
}

// PrintWarning writes a warning line to w.
func PrintWarning(w io.Writer, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	_, _ = fmt.Fprintf(w, "%s %s\n", StyleWarning("warn"), StyleCLIDescription(msg))
}

// PrintError writes an error line to w.
func PrintError(w io.Writer, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	_, _ = fmt.Fprintf(w, "%s %s\n", StyleError("error"), msg)
}

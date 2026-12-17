package record

import (
	"fmt"
	"os"
	"strings"
)

func build(values ...any) string {
	parts := make([]string, 0, len(values))
	for _, value := range values {
		parts = append(parts, fmt.Sprint(value))
	}
	return strings.Join(parts, " ")
}

func log(level string, values ...any) {
	fmt.Fprintf(os.Stdout, "[%s]: %s\n", level, build(values...))
}

func Print(values ...any) {
	fmt.Fprint(os.Stdout, build(values...))
}

func Println(values ...any) {
	fmt.Fprintln(os.Stdout, build(values...))
}

func Info(values ...any) {
	log("INFO", values...)
}

func Warn(values ...any) {
	log("WARN", values...)
}

func Error(values ...any) {
	fmt.Fprintf(os.Stderr, "[ERROR]: %s\n", build(values...))
	os.Exit(1)
}

//go:build !windows

package pathutil

// Unix paths are compared as is (macOS volumes are usually case-insensitive, but `pwd -P` keeps the case
// the user typed, and the bash router compares bytes; parity wins until the cutover).
const foldCase = false

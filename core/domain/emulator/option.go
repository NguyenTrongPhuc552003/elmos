package emulator

import "strings"

// OptionValue makes s safe as a value inside a QEMU option string
// ("file=VALUE,format=raw"): QEMU splits option strings at commas, and a
// comma that belongs to the value is written twice (EL-13,
// docs/developer/paths-20261219.md).
func OptionValue(s string) string {
	return strings.ReplaceAll(s, ",", ",,")
}

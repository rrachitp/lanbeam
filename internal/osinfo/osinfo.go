// Package osinfo reads appearance and accessibility settings from the operating system.
package osinfo

// Signals mirrors the frontend's OsSignals.
type Signals struct {
	Dark          bool    `json:"dark"`
	Accent        *string `json:"accent"`
	HighContrast  bool    `json:"highContrast"`
	ReducedMotion bool    `json:"reducedMotion"`
}

// AccentFromABGR converts the DWM AccentColor registry value (0xAABBGGRR) to "#RRGGBB".
func AccentFromABGR(v uint32) string {
	const digits = "0123456789ABCDEF"
	r, g, b := byte(v), byte(v>>8), byte(v>>16)
	out := []byte{'#', 0, 0, 0, 0, 0, 0}
	for i, c := range []byte{r, g, b} {
		out[1+i*2] = digits[c>>4]
		out[2+i*2] = digits[c&0x0F]
	}
	return string(out)
}

//go:build windows

package osinfo

import "golang.org/x/sys/windows/registry"

func readDWORD(root registry.Key, path, name string) (uint32, bool) {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return 0, false
	}
	defer func() { _ = k.Close() }()
	v, _, err := k.GetIntegerValue(name)
	if err != nil {
		return 0, false
	}
	return uint32(v), true
}

// Read returns the current Windows settings.
func Read() Signals {
	var s Signals
	if v, ok := readDWORD(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, "AppsUseLightTheme"); ok {
		s.Dark = v == 0
	}
	if v, ok := readDWORD(registry.CURRENT_USER, `Software\Microsoft\Windows\DWM`, "AccentColor"); ok {
		a := AccentFromABGR(v)
		s.Accent = &a
	}
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Control Panel\Accessibility\HighContrast`, registry.QUERY_VALUE); err == nil {
		if flags, _, err := k.GetStringValue("Flags"); err == nil && len(flags) > 0 {
			s.HighContrast = (flags[len(flags)-1]-'0')&1 == 1
		}
		_ = k.Close()
	}
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Control Panel\Desktop\WindowMetrics`, registry.QUERY_VALUE); err == nil {
		if v, _, err := k.GetStringValue("MinAnimate"); err == nil {
			s.ReducedMotion = v == "0"
		}
		_ = k.Close()
	}
	return s
}

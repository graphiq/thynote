//go:build windows

package localai

import (
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// FastSettingsSaved reports whether the user's environment already has the
// fast settings, so an Ollama started outside thynote (its tray app) picks
// them up the next time it starts.
func FastSettingsSaved() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Environment`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	for name := range FastSettings {
		if v, _, err := k.GetStringValue(name); err != nil || v == "" {
			return false
		}
	}
	return true
}

// SaveFastSettings writes the fast settings into the user's environment
// (only names that aren't set yet), then tells Windows so newly started
// programs see them. Ollama must be restarted to use them.
func SaveFastSettings() error {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Environment`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	for name, value := range FastSettings {
		if v, _, err := k.GetStringValue(name); err == nil && v != "" {
			continue // the user chose a value; keep it
		}
		if err := k.SetStringValue(name, value); err != nil {
			return err
		}
	}
	broadcastEnvChange()
	return nil
}

func broadcastEnvChange() {
	env, _ := windows.UTF16PtrFromString("Environment")
	const hwndBroadcast, wmSettingChange, smtoAbortIfHung = 0xffff, 0x001A, 0x0002
	windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW").Call(
		hwndBroadcast, wmSettingChange, 0, uintptr(unsafe.Pointer(env)), smtoAbortIfHung, 1000, 0)
}

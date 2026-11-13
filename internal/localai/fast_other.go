//go:build !windows

package localai

import (
	"errors"
	"os"
)

func FastSettingsSaved() bool {
	for name := range FastSettings {
		if os.Getenv(name) == "" {
			return false
		}
	}
	return true
}

func SaveFastSettings() error {
	return errors.New("set OLLAMA_FLASH_ATTENTION=1 and OLLAMA_KV_CACHE_TYPE=q8_0 for Ollama yourself on this system")
}

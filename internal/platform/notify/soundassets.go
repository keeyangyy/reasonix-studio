package notify

import (
	"embed"
	"os"
	"path/filepath"
	"sync"

	"reasonix/internal/contract/config"
)

//go:embed sounds/*.wav
var soundAssets embed.FS

// The bundled chimes, by style. "system" has no file: it is the platform's own.
var soundFiles = map[string]string{
	config.SoundStylePositive: "sounds/mixkit-positive-notification-951.wav",
	config.SoundStyleCorrect:  "sounds/mixkit-correct-answer-tone-2870.wav",
	config.SoundStyleStart:    "sounds/mixkit-software-interface-start-2574.wav",
	config.SoundStyleBack:     "sounds/mixkit-software-interface-back-2575.wav",
}

var soundCacheMu sync.Mutex

// soundFile unpacks the bundled chime for style into the temp cache and returns
// its path. "" means the platform's own chime: an unknown style, or no temp
// directory to unpack into.
func soundFile(style string) string {
	asset, ok := soundFiles[config.NormalizeSoundStyle(style)]
	if !ok {
		return ""
	}
	base := os.TempDir()
	if base == "" {
		return ""
	}
	dir := filepath.Join(base, "reasonix", "sounds")
	path := filepath.Join(dir, filepath.Base(asset))
	if st, err := os.Stat(path); err == nil && st.Size() > 0 {
		return path
	}
	data, err := soundAssets.ReadFile(asset)
	if err != nil {
		return ""
	}
	soundCacheMu.Lock()
	defer soundCacheMu.Unlock()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return ""
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return ""
	}
	return path
}

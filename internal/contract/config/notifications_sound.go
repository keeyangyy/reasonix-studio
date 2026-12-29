package config

import "strings"

// The chime styles a person can pick. "system" plays the platform's own chime;
// the rest are bundled short sounds.
const (
	SoundStyleSystem   = "system"
	SoundStylePositive = "positive"
	SoundStyleCorrect  = "correct"
	SoundStyleStart    = "start"
	SoundStyleBack     = "back"
)

// NormalizeSoundStyle maps anything unknown — including the empty string an
// older config carries — to system, so a missing key never silences the chime.
func NormalizeSoundStyle(style string) string {
	value := strings.ToLower(strings.TrimSpace(style))
	switch value {
	case SoundStylePositive, SoundStyleCorrect, SoundStyleStart, SoundStyleBack:
		return value
	default:
		return SoundStyleSystem
	}
}

// SetNotificationSoundStyle stores a normalized chime style through the
// settings layer.
func (c *Config) SetNotificationSoundStyle(style string) error {
	c.Notifications.SoundStyle = NormalizeSoundStyle(style)
	return nil
}

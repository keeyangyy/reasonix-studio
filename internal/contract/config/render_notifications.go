package config

import (
	"fmt"
	"strings"
)

// renderNotificationsSection writes [notifications].
func renderNotificationsSection(b *strings.Builder, c *Config) {
	b.WriteString("[notifications]\n")
	fmt.Fprintf(b, "enabled = %v   # system notifications for CLI and desktop turns; default off\n", c.Notifications.Enabled)
	fmt.Fprintf(b, "turn_done = %v   # notify when a turn finishes\n", c.Notifications.TurnDone)
	fmt.Fprintf(b, "approval_request = %v   # notify when a tool approval is waiting\n", c.Notifications.ApprovalRequest)
	fmt.Fprintf(b, "ask_request = %v   # notify when a question is waiting\n", c.Notifications.AskRequest)
	fmt.Fprintf(b, "disk_low = %v   # notify when the workspace or state volume is nearly full\n", c.Notifications.DiskLow)
	fmt.Fprintf(b, "sound = %v   # play a short chime for the events above, with or without system notifications; default off\n", c.Notifications.Sound)
	fmt.Fprintf(b, "sound_style = %q   # chime style: system|positive|correct|start|back; default system\n", NormalizeSoundStyle(c.Notifications.SoundStyle))
	b.WriteString("\n")
}

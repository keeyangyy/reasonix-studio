//go:build windows

package notify

import (
	"syscall"
	"unsafe"

	"git.sr.ht/~jackmordaunt/go-toast/v2"

	"reasonix/internal/platform/appidentity"
)

// PlatformSender delivers notifications through the Windows Toast API.
type PlatformSender struct{}

// NewPlatformSender returns the best-effort sender for the current platform.
func NewPlatformSender() PlatformSender {
	_ = toast.SetAppData(toast.AppData{AppID: appidentity.AppUserModelID})
	toast.SetActivationCallback(func(string, []toast.UserData) { activated() })
	return PlatformSender{}
}

func (PlatformSender) Send(m Message) error {
	notification := toast.Notification{
		AppID: appidentity.AppUserModelID,
		Title: m.Title,
		Body:  m.Body,
	}
	return notification.Push()
}

var (
	user32                = syscall.NewLazyDLL("user32.dll")
	messageBeep           = user32.NewProc("MessageBeep")
	allowSetForegroundWin = user32.NewProc("AllowSetForegroundWindow")
	winmm                 = syscall.NewLazyDLL("winmm.dll")
	playSoundW            = winmm.NewProc("PlaySoundW")
)

const (
	sndAsync     = 0x0001
	sndNoDefault = 0x0002
	sndFilename  = 0x00020000
)

func init() {
	const asfwAny = ^uintptr(0)
	allowForeground = func() { _, _, _ = allowSetForegroundWin.Call(asfwAny) }
}

// Chime plays the chosen bundled sound through winmm, or the system's asterisk
// sound for "system" (and when no bundled file can be played); independent of
// toast settings.
func (PlatformSender) Chime(style string) error {
	if path := soundFile(style); path != "" {
		if err := playWav(path); err == nil {
			return nil
		}
	}
	const iconAsterisk = 0x40
	if r, _, err := messageBeep.Call(iconAsterisk); r == 0 {
		return err
	}
	return nil
}

// playWav plays a WAV file asynchronously so the event loop is not held for the
// sound's length.
func playWav(path string) error {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	r, _, callErr := playSoundW.Call(uintptr(unsafe.Pointer(name)), 0, sndFilename|sndAsync|sndNoDefault)
	if r == 0 {
		return callErr
	}
	return nil
}

package notify

import (
	"context"
	"path/filepath"
	"strings"
)

// soundScript plays a file that only the environment names.
const soundScript = `$ErrorActionPreference = 'Stop'
(New-Object System.Media.SoundPlayer $env:QCREW_SOUND_PATH).PlaySync()`

// Sound plays custom, an absolute path, or else the sound of the system for k.
// Missing means that nothing was played and the caller can ring the terminal.
func (s *System) Sound(k Kind, custom string) <-chan Outcome {
	return s.start(s.ctx, func(ctx context.Context) Outcome {
		if s.remote() {
			return Outcome{Missing: true}
		}
		for _, path := range []string{custom, s.systemSound(k)} {
			if path != "" && s.play(ctx, path) {
				return Outcome{}
			}
		}
		return Outcome{Missing: ctx.Err() == nil, NoPlayer: !s.hasPlayer()}
	})
}

func (s *System) hasPlayer() bool {
	for _, name := range players(s.goos) {
		if _, err := s.look(name); err == nil {
			return true
		}
	}
	return false
}

func players(goos string) []string {
	switch goos {
	case "windows":
		return []string{"powershell.exe"}
	case "darwin":
		return []string{"afplay"}
	}
	return []string{"paplay", "pw-play", "aplay"}
}

func (s *System) play(ctx context.Context, path string) bool {
	for _, name := range players(s.goos) {
		var err error
		var found bool
		switch {
		case name == "powershell.exe":
			found, err = s.powershell(ctx, soundScript, "QCREW_SOUND_PATH="+path)
		case name == "aplay" && !raw(path):
			continue // it plays any other file as noise
		default:
			_, found, err = s.run(ctx, runTimeout, nil, name, path)
		}
		if found && err == nil {
			return true
		}
	}
	return false
}

// raw reports a file aplay understands.
func raw(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".wav" || ext == ".au"
}

// systemSound is a sound the system brings along. A missing file fails to play.
func (s *System) systemSound(k Kind) string {
	done, request := "/usr/share/sounds/freedesktop/stereo/complete.oga", "/usr/share/sounds/freedesktop/stereo/message.oga"
	switch s.goos {
	case "windows":
		root := s.env("SystemRoot")
		if root == "" {
			root = `C:\Windows`
		}
		done, request = root+`\Media\chimes.wav`, root+`\Media\notify.wav`
	case "darwin":
		done, request = "/System/Library/Sounds/Glass.aiff", "/System/Library/Sounds/Ping.aiff"
	}
	if k == Blocked {
		return request
	}
	return done
}

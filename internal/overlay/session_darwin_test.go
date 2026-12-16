//go:build darwin && cgo

package overlay

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// guiSession reports whether this process can open a window: someone is
// logged in at the Mac as this user. launchd says so in two ways: the
// process's own session is the login session ("Aqua"), or, for a process
// started from a background session of the same user (an agent, ssh), the
// user's GUI domain exists.
func guiSession() bool {
	out, err := exec.Command("/bin/launchctl", "managername").Output()
	if err == nil && strings.TrimSpace(string(out)) == "Aqua" {
		return true
	}

	return exec.Command("/bin/launchctl", "print", "gui/"+strconv.Itoa(os.Getuid())).Run() == nil
}

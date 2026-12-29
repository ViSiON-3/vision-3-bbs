package menu

import (
	"fmt"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// ValidateDoorCommand checks a menu_command door's command for doctor.
// Only caller-facing reports that return to the picker are supported.
func ValidateDoorCommand(command string) error {
	_, _, err := parseDoorCommand(command)
	return err
}

func parseDoorCommand(command string) (string, string, error) {
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return "", "", fmt.Errorf("missing menu command")
	}
	target, ok := strings.CutPrefix(strings.ToUpper(fields[0]), "RUN:")
	if !ok {
		return "", "", fmt.Errorf("menu command requires a RUN: target")
	}
	args := strings.Join(fields[1:], " ")
	switch target {
	case "TOPTEN":
		_, ok = topTenListFor(args)
	case "TERMINFO":
		ok = args == ""
	case "DOORMENU":
		_, _, ok = parseDoorStatMenu(args)
	default:
		return "", "", fmt.Errorf("unknown or unsupported menu command %q", fields[0])
	}
	if !ok {
		return "", "", fmt.Errorf("invalid arguments for RUN:%s: %q", target, args)
	}
	return target, args, nil
}

// runDoorCommand keeps the session input handler and the caller's menu context.
// The door's access rules have already been checked by the launch path.
func runDoorCommand(c *cmdCtx, command string) (*user.User, string, error) {
	target, args, err := parseDoorCommand(command)
	if err != nil {
		return c.currentUser, "", err
	}
	fn := c.e.RunRegistry[target]
	if fn == nil {
		return c.currentUser, "", fmt.Errorf("RUN:%s is not registered", target)
	}
	child := *c
	if target == "DOORMENU" {
		// Search inside a statistics picker can find the very door that opened it.
		if c.inDoorStats {
			return c.currentUser, "", fmt.Errorf("already in a door statistics menu")
		}
		child.inDoorStats = true
	}
	return fn(&child, args)
}

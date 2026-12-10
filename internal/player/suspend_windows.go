//go:build windows

package player

import (
	"errors"
	"os"

	"github.com/ohp1x/saleh-cli/internal/i18n"
)

func suspend(*os.Process, bool) error { return errors.New(i18n.T("player.pauseUnsupported")) }

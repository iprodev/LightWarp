//go:build !windows && !darwin && (!linux || android)

package sysvpn

import "errors"

const deviceName = "lightwarp0"

const createHint = ""

func configure(string, int, Options) ([][]string, error) {
	return nil, errors.New("the system VPN is not supported on this system")
}

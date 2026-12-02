//go:build !linux

package device

import (
	"github.com/iprodev/LightWarp/third_party/wireguard-go/conn"
	"github.com/iprodev/LightWarp/third_party/wireguard-go/rwcancel"
)

func (device *Device) startRouteListener(_ conn.Bind) (*rwcancel.RWCancel, error) {
	return nil, nil
}

//go:build !darwin

package mxw01

import (
	"fmt"

	"tinygo.org/x/bluetooth"
)

func connectAddress(device Device) (bluetooth.Address, error) {
	mac, err := bluetooth.ParseMAC(device.Address)
	if err != nil {
		return bluetooth.Address{}, fmt.Errorf("mxw01: parse address %q: %w", device.Address, err)
	}
	return bluetooth.Address{MACAddress: bluetooth.NewMACAddress(mac, false)}, nil
}

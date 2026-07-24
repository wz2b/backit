package backit

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"
)

func addressFromUDP(addr *net.UDPAddr) (Address, error) {
	if addr == nil {
		return Address{}, errors.New("nil UDP address")
	}

	ip := addr.IP.To4()
	if ip == nil {
		return Address{}, fmt.Errorf(
			"BACnet/IP source is not IPv4: %s",
			addr,
		)
	}

	// A BACnet/IP MAC address is six bytes:
	// four-byte IPv4 address followed by the two-byte UDP port.
	mac := make([]byte, 6)

	copy(mac[0:4], ip)
	binary.BigEndian.PutUint16(mac[4:6], uint16(addr.Port))

	return Address{
		Network: 0,
		MAC:     mac,
	}, nil
}

func udpAddressFromAddress(
	address Address,
) (*net.UDPAddr, error) {
	if address.Network != 0 {
		return nil, fmt.Errorf(
			"cannot convert BACnet network %d directly to UDP",
			address.Network,
		)
	}

	if len(address.MAC) != 6 {
		return nil, fmt.Errorf(
			"BACnet/IP address must have a 6-byte MAC, got %d bytes",
			len(address.MAC),
		)
	}

	ip := net.IPv4(
		address.MAC[0],
		address.MAC[1],
		address.MAC[2],
		address.MAC[3],
	)

	port := int(binary.BigEndian.Uint16(address.MAC[4:6]))

	return &net.UDPAddr{
		IP:   ip,
		Port: port,
	}, nil
}

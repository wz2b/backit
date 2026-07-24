package backit

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"net"

	bacnet "github.com/wz2b/go-bacnet/src"
)

func (d *Device) sendBroadcast(npduAndAPDU []byte) error {
	if len(npduAndAPDU) == 0 {
		return errors.New(
			"send BACnet broadcast: empty NPDU/APDU",
		)
	}

	d.mu.Lock()
	conn := d.conn
	target := d.fdrTarget
	running := d.running && !d.stopping
	d.mu.Unlock()

	if !running {
		return errors.New(
			"send BACnet broadcast: device is not running",
		)
	}

	if conn == nil {
		return errors.New(
			"send BACnet broadcast: nil UDP connection",
		)
	}

	if target == nil {
		return errors.New(
			"send BACnet broadcast: direct BACnet/IP broadcast is not implemented",
		)
	}

	packetLength := 4 + len(npduAndAPDU)
	if packetLength > math.MaxUint16 {
		return fmt.Errorf(
			"send BACnet broadcast: packet is too large: %d bytes",
			packetLength,
		)
	}

	packet := make([]byte, packetLength)

	packet[0] = byte(bacnet.BVLCTypeBACnetIP)
	packet[1] = byte(bacnet.DistributeBroadcastToNetwork)

	binary.BigEndian.PutUint16(
		packet[2:4],
		uint16(packetLength),
	)

	copy(packet[4:], npduAndAPDU)

	n, err := conn.WriteToUDP(packet, target)
	if err != nil {
		return fmt.Errorf(
			"send BACnet broadcast to %s: %w",
			target,
			err,
		)
	}

	if n != len(packet) {
		return fmt.Errorf(
			"send BACnet broadcast to %s: wrote %d of %d bytes",
			target,
			n,
			len(packet),
		)
	}

	return nil
}

func (d *Device) sendUnicast(
	target *net.UDPAddr,
	npduAndAPDU []byte,
) error {
	if target == nil {
		return errors.New("send BACnet unicast: nil target")
	}

	if len(npduAndAPDU) == 0 {
		return errors.New("send BACnet unicast: empty NPDU/APDU")
	}

	d.mu.Lock()
	conn := d.conn
	running := d.running && !d.stopping
	d.mu.Unlock()

	if !running {
		return errors.New("send BACnet unicast: device is not running")
	}

	if conn == nil {
		return errors.New("send BACnet unicast: nil UDP connection")
	}

	packetLength := 4 + len(npduAndAPDU)
	if packetLength > math.MaxUint16 {
		return fmt.Errorf(
			"send BACnet unicast: packet too large: %d bytes",
			packetLength,
		)
	}

	packet := make([]byte, packetLength)

	packet[0] = byte(bacnet.BVLCTypeBACnetIP)
	packet[1] = byte(bacnet.OriginalUnicastNPDU)

	binary.BigEndian.PutUint16(
		packet[2:4],
		uint16(packetLength),
	)

	copy(packet[4:], npduAndAPDU)

	n, err := conn.WriteToUDP(packet, target)
	if err != nil {
		return fmt.Errorf(
			"send BACnet unicast to %s: %w",
			target,
			err,
		)
	}

	if n != len(packet) {
		return fmt.Errorf(
			"send BACnet unicast to %s: wrote %d of %d bytes",
			target,
			n,
			len(packet),
		)
	}

	return nil
}

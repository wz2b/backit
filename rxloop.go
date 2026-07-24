// rxloop.go
package backit

import (
	"context"
	"errors"
	"fmt"
	"net"
)

func (d *Device) receiveLoop(
	ctx context.Context,
	conn *net.UDPConn,
) {
	defer d.serviceWG.Done()

	d.logger.Infof("Receive loop started")
	buffer := make([]byte, 65_535)

	for {
		n, sender, err := conn.ReadFromUDP(buffer)
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return
			}

			d.reportError(
				fmt.Errorf(
					"read BACnet UDP packet: %w",
					err,
				),
			)

			return
		}

		// This copy is important. Decoded request objects may retain slices
		// into the packet while their handler executes asynchronously.
		packet := append([]byte(nil), buffer[:n]...)

		if d.dispatchBVLCResult(sender, packet) {
			continue
		}

		if err := d.dispatchPacket(ctx, sender, packet); err != nil {
			d.reportError(
				fmt.Errorf(
					"process BACnet packet from %s: %w",
					sender,
					err,
				),
			)
		}
	}
}

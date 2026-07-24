// fdr.go
package backit

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"net"
	"time"

	bacnet "github.com/wz2b/go-bacnet/src"
)

const foreignDeviceResponseTimeout = 10 * time.Second

type fdrResult struct {
	code uint16
}
type OnForeignDeviceRegistered func(target *net.UDPAddr, reason ForeignDeviceRegistrationReason)
type ForeignDeviceRegistrationReason string

const (
	ForeignDeviceRegistered ForeignDeviceRegistrationReason = "registered"
	ForeignDeviceRenewed    ForeignDeviceRegistrationReason = "renewed"
)

func (d *Device) startFDR(ctx context.Context) error {
	if d.config.ForeignDeviceTarget == "" {
		return nil
	}

	if d.config.ForeignDeviceTTL <= 0 {
		return errors.New("FDR TTL must be greater than zero")
	}

	target, err := net.ResolveUDPAddr(
		"udp4",
		d.config.ForeignDeviceTarget,
	)
	if err != nil {
		return fmt.Errorf(
			"resolve FDR target %q: %w",
			d.config.ForeignDeviceTarget,
			err,
		)
	}

	packet, err := makeFDRPacket(d.config.ForeignDeviceTTL)
	if err != nil {
		return err
	}

	d.fdrTarget = target
	d.fdrPacket = packet

	if d.fdrResults == nil {
		d.fdrResults = make(chan fdrResult, 1)
	}

	// The receive loop must already be running because it receives the
	// BVLC Result and passes it to registerForeignDevice via fdrResults.
	if err := d.registerForeignDevice(ctx); err != nil {
		return fmt.Errorf(
			"initial foreign-device registration: %w",
			err,
		)
	}

	if d.config.OnForeignDeviceRegistered != nil {
		d.config.OnForeignDeviceRegistered(
			d.fdrTarget,
			ForeignDeviceRegistered,
		)
	}

	d.serviceWG.Add(1)
	go d.foreignDeviceLoop(ctx)

	return nil
}

func makeFDRPacket(ttl time.Duration) ([]byte, error) {
	if ttl <= 0 {
		return nil, errors.New("FDR TTL must be greater than zero")
	}

	seconds := int64(ttl / time.Second)

	if ttl%time.Second != 0 {
		seconds++
	}

	if seconds > math.MaxUint16 {
		return nil, fmt.Errorf(
			"FDR TTL exceeds maximum value of %d seconds",
			uint16(math.MaxUint16),
		)
	}

	packet := make([]byte, 6)

	packet[0] = byte(bacnet.BVLCTypeBACnetIP)
	packet[1] = byte(bacnet.RegisterForeignDevice)

	binary.BigEndian.PutUint16(packet[2:4], uint16(len(packet)))
	binary.BigEndian.PutUint16(packet[4:6], uint16(seconds))

	return packet, nil
}

func (d *Device) registerForeignDevice(ctx context.Context) error {
	if d.conn == nil {
		return errors.New(
			"register foreign device: nil UDP connection",
		)
	}

	if d.fdrTarget == nil {
		return errors.New(
			"register foreign device: nil FDR target",
		)
	}

	if len(d.fdrPacket) == 0 {
		return errors.New(
			"register foreign device: empty registration packet",
		)
	}

	if d.fdrResults == nil {
		return errors.New(
			"register foreign device: nil result channel",
		)
	}

	if _, err := d.conn.WriteToUDP(
		d.fdrPacket,
		d.fdrTarget,
	); err != nil {
		return fmt.Errorf(
			"send Register-Foreign-Device to %s: %w",
			d.fdrTarget,
			err,
		)
	}

	timer := time.NewTimer(foreignDeviceResponseTimeout)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()

	case <-timer.C:
		return fmt.Errorf(
			"timed out waiting for foreign-device registration result from %s",
			d.fdrTarget,
		)

	case result := <-d.fdrResults:
		if result.code != 0 {
			return fmt.Errorf(
				"foreign-device registration rejected: BVLC result 0x%04X",
				result.code,
			)
		}

		return nil
	}
}

func (d *Device) dispatchBVLCResult(
	sender *net.UDPAddr,
	packet []byte,
) bool {
	if len(packet) < 2 {
		return false
	}

	if packet[0] != byte(bacnet.BVLCTypeBACnetIP) {
		return false
	}

	if bacnet.BVLCFunction(packet[1]) != bacnet.BVLCResult {
		return false
	}

	// Only consume BVLC Results from the BBMD with which we are
	// registering as a foreign device.
	if d.fdrTarget == nil || !sameUDPAddress(sender, d.fdrTarget) {
		return false
	}

	if len(packet) != 6 {
		d.reportError(fmt.Errorf(
			"invalid BVLC Result length from %s: got %d, expected 6",
			sender,
			len(packet),
		))
		return true
	}

	result := fdrResult{
		code: binary.BigEndian.Uint16(packet[4:6]),
	}

	select {
	case d.fdrResults <- result:
	default:
		d.reportError(fmt.Errorf(
			"unexpected BVLC Result 0x%04X from %s",
			result.code,
			sender,
		))
	}

	return true
}

func sameUDPAddress(a, b *net.UDPAddr) bool {
	if a == nil || b == nil {
		return false
	}

	return a.Port == b.Port && a.IP.Equal(b.IP)
}

func (d *Device) foreignDeviceLoop(ctx context.Context) {
	defer d.serviceWG.Done()

	renewInterval := d.config.ForeignDeviceTTL * 3 / 4
	if renewInterval <= 0 {
		d.reportError(errors.New(
			"foreign-device loop: calculated renewal interval is invalid",
		))
		return
	}

	ticker := time.NewTicker(renewInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return

		case <-ticker.C:
			err := d.registerForeignDevice(ctx)
			if err == nil {
				if d.config.OnForeignDeviceRegistered != nil {
					d.config.OnForeignDeviceRegistered(
						d.fdrTarget,
						ForeignDeviceRenewed,
					)
				}

				continue
			}
			if ctx.Err() != nil ||
				errors.Is(err, context.Canceled) {
				return
			}

			d.reportError(fmt.Errorf(
				"renew foreign-device registration: %w",
				err,
			))
		}
	}
}

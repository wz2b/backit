package backit

import (
	"context"
	"errors"
	"fmt"
	"net"
)

var (
	ErrAlreadyRunning = errors.New("BACnet device is already running")
	ErrDeviceStopping = errors.New("BACnet device is stopping")
)

func (d *Device) Start(parent context.Context) error {
	if parent == nil {
		return errors.New("start BACnet device: nil context")
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	if d.stopping {
		return ErrDeviceStopping
	}

	if d.running {
		return ErrAlreadyRunning
	}

	localAddress, err := net.ResolveUDPAddr(
		"udp4",
		d.config.LocalAddress,
	)
	if err != nil {
		return fmt.Errorf(
			"resolve local BACnet address %q: %w",
			d.config.LocalAddress,
			err,
		)
	}

	conn, err := net.ListenUDP("udp4", localAddress)
	if err != nil {
		return fmt.Errorf(
			"listen on BACnet address %s: %w",
			localAddress,
			err,
		)
	}

	runCtx, cancel := context.WithCancel(parent)

	d.conn = conn
	d.cancel = cancel
	d.dispatchContext = runCtx
	d.running = true

	// receiveLoop must start before startFDR, because it receives the
	// BVLC Result and forwards it through d.fdrResults.
	d.serviceWG.Add(1)
	go d.receiveLoop(runCtx, conn)

	// Ensure cancellation of the parent context unblocks ReadFromUDP,
	// even when the caller has not explicitly called Stop yet.
	d.serviceWG.Add(1)
	go d.closeSocketWhenDone(runCtx, conn)

	// startFDR does nothing when ForeignDeviceTarget is empty.
	// Otherwise it:
	//   - resolves the target
	//   - builds the registration packet
	//   - performs the initial registration
	//   - starts foreignDeviceLoop for renewals
	if err := d.startFDR(runCtx); err != nil {
		cancel()
		_ = conn.Close()

		d.serviceWG.Wait()
		d.clearRuntimeStateLocked()

		return fmt.Errorf(
			"start foreign-device registration: %w",
			err,
		)
	}

	return nil
}

func (d *Device) Stop() error {
	d.mu.Lock()

	if !d.running {
		d.mu.Unlock()
		return nil
	}

	if d.stopping {
		d.mu.Unlock()
		return ErrDeviceStopping
	}

	d.stopping = true

	cancel := d.cancel
	conn := d.conn

	d.mu.Unlock()

	if cancel != nil {
		cancel()
	}

	var closeErr error

	if conn != nil {
		closeErr = conn.Close()

		if errors.Is(closeErr, net.ErrClosed) {
			closeErr = nil
		}
	}

	// First stop the receiver, FDR renewal, and context watcher.
	// Once receiveLoop is gone, it cannot dispatch new handlers.
	d.serviceWG.Wait()

	// Then wait for currently executing service handlers.
	d.dispatchWG.Wait()

	d.mu.Lock()
	d.clearRuntimeStateLocked()
	d.mu.Unlock()

	return closeErr
}

func (d *Device) clearRuntimeStateLocked() {
	d.running = false
	d.stopping = false

	d.conn = nil
	d.cancel = nil
	d.dispatchContext = nil

	d.fdrTarget = nil
	d.fdrPacket = nil
	d.fdrResults = nil
}

func (d *Device) closeSocketWhenDone(
	ctx context.Context,
	conn *net.UDPConn,
) {
	defer d.serviceWG.Done()

	<-ctx.Done()

	// Stop may also close it. Closing twice is harmless for our purposes.
	_ = conn.Close()
}

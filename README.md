# backit

`backit` is a higher-level BACnet toolkit for Go.

It is intended to make it practical to build complete BACnet applications and devices without requiring application code to manually manage UDP sockets, BACnet/IP framing, foreign-device registration, request dispatch, invoke IDs, or service-specific packet handling.

`backit` currently uses [`github.com/wz2b/go-bacnet`](https://github.com/wz2b/go-bacnet) for low-level BACnet protocol encoding and decoding.

> **Project status:** Early development. APIs and behavior are expected to change.

## Goals

`backit` is being designed to support both:

* Full BACnet devices that expose a Device object, respond to discovery, serve properties, and implement BACnet services.
* BACnet client applications that discover devices, invoke services, subscribe to COV notifications, and inspect network traffic.

A `Device` may act as both a BACnet client and server. BACnet client/server terminology describes the role taken during a particular service transaction rather than separate classes of equipment.

## Current capabilities

The current implementation includes or is actively developing:

* BACnet/IP UDP transport
* Foreign Device Registration with a BBMD
* Automatic foreign-device registration renewal
* BVLC Result handling
* Forwarded-NPDU decoding
* NPDU and APDU extraction
* APDU observation through `OnAPDU`
* Concurrent service request dispatch
* Configurable ReadProperty handling
* Who-Is handling and I-Am responses
* Graceful startup and shutdown using `context.Context`
* Background error reporting
* Separate lifecycle management for service loops and dispatched requests

Planned capabilities include:

* ReadProperty and ReadPropertyMultiple client operations
* WriteProperty
* Who-Is/I-Am discovery
* Who-Has/I-Have
* Confirmed and unconfirmed COV
* Invoke-ID and transaction management
* BACnet object database
* Standard Device object implementation
* Segmentation
* Router and network-layer awareness
* Command-line inspection and diagnostic tools

## Installation

```bash
go get github.com/wz2b/backit
```

Because the project currently depends on a fork of `go-bacnet`, applications may also need:

```bash
go get github.com/wz2b/go-bacnet
```

## Basic example

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	backit "github.com/wz2b/backit"
	bacnet "github.com/wz2b/go-bacnet/src"
)

func main() {
	ctx, stopSignal := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stopSignal()

	device, err := backit.NewDevice(backit.DeviceConfig{
		DeviceID:     1819901,
		VendorID:     0,
		MaxAPDU:      1476,
		LocalAddress: ":47808",

		ForeignDeviceTarget: "10.7.6.148:47808",
		ForeignDeviceTTL:    10 * time.Minute,

		DispatchTimeout: 5 * time.Second,

		OnForeignDeviceRegistered: func(
			target *net.UDPAddr,
			reason backit.ForeignDeviceRegistrationReason,
		) {
			log.Printf(
				"foreign-device registration %s with %s",
				reason,
				target,
			)
		},

		OnAPDU: func(
			source backit.Address,
			apdu backit.APDU,
		) {
			log.Printf(
				"APDU from %v: % X",
				source,
				apdu.Data,
			)
		},

		ReadPropertyHandler: readProperty,

		OnError: func(err error) {
			log.Printf("BACnet background error: %v", err)
		},
	})
	if err != nil {
		log.Fatalf("create BACnet device: %v", err)
	}

	if err := device.Start(ctx); err != nil {
		log.Fatalf("start BACnet device: %v", err)
	}

	log.Printf("BACnet device started")

	<-ctx.Done()

	if err := device.Stop(); err != nil {
		log.Printf("stop BACnet device: %v", err)
	}
}

func readProperty(
	ctx context.Context,
	source backit.Address,
	request *bacnet.ReadPropertyRequest,
) (*bacnet.ReadPropertyACK, error) {
	fmt.Printf(
		"ReadProperty from %v: object=%d:%d property=%d\n",
		source,
		request.ObjectType,
		request.ObjectInstance,
		request.PropertyIdentifier,
	)

	return nil, errors.New("ReadProperty is not implemented")
}
```

## Device configuration

A device is created from a `DeviceConfig`.

```go
type DeviceConfig struct {
	DeviceID DeviceID
	VendorID VendorID
	MaxAPDU  APDULength

	LocalAddress string

	ForeignDeviceTarget string
	ForeignDeviceTTL    time.Duration

	DispatchTimeout time.Duration

	OnAPDU                      APDUHandler
	OnForeignDeviceRegistered   ForeignDeviceRegistrationHandler
	ReadPropertyHandler         ReadPropertyHandler
	WhoIsHandler                WhoIsHandler
	OnError                     func(error)
}
```

The exact configuration structure may change as additional BACnet services are added.

### Device ID

BACnet device identifiers are in the range:

```text
0 through 4,194,302
```

The value `4,194,303` is reserved.

### Maximum APDU length

For BACnet/IP, a typical default is:

```go
MaxAPDU: 1476
```

This describes the maximum APDU size the device advertises that it can receive and process.

### Dispatch timeout

`DispatchTimeout` limits how long an application service handler may take to produce a response.

```go
DispatchTimeout: 5 * time.Second
```

A zero value means no additional per-request timeout is applied.

Service handlers are dispatched concurrently. A slow ReadProperty handler does not prevent another ReadProperty request from being processed.

## Foreign Device Registration

A device may register as a BACnet foreign device by specifying a BBMD:

```go
ForeignDeviceTarget: "10.7.6.148:47808",
ForeignDeviceTTL:    10 * time.Minute,
```

Startup performs an initial Register-Foreign-Device request and waits for a successful BVLC Result.

If `Start` returns successfully, the initial foreign-device registration was accepted.

The registration is renewed automatically before the TTL expires.

```go
OnForeignDeviceRegistered: func(
	target *net.UDPAddr,
	reason backit.ForeignDeviceRegistrationReason,
) {
	log.Printf(
		"foreign-device registration %s with %s",
		reason,
		target,
	)
},
```

Registration reasons currently include:

```go
backit.ForeignDeviceRegistered
backit.ForeignDeviceRenewed
```

The UDP receive loop is the only goroutine that reads from the BACnet/IP socket. BVLC registration results are routed internally to the FDR manager through a channel.

## APDU observation

`OnAPDU` provides access to decoded application-layer traffic:

```go
OnAPDU: func(
	source backit.Address,
	apdu backit.APDU,
) {
	fmt.Printf(
		"APDU from %v: % X\n",
		source,
		apdu.Data,
	)
},
```

`OnAPDU` is intended as a firehose-style observer for diagnostics, tracing, logging, and future protocol analysis.

Service-specific protocol behavior is handled separately by service handlers.

## Service handlers

A service handler is the authoritative owner of a BACnet service response.

For example:

```go
type ReadPropertyHandler func(
	ctx context.Context,
	source Address,
	request *bacnet.ReadPropertyRequest,
) (*bacnet.ReadPropertyACK, error)
```

A handler should return:

* A response and a nil error when the request succeeds.
* A nil response and an error when the request fails.
* Returning both a nil response and nil error is invalid.

Only one authoritative handler is configured for each service. Applications that need multiple internal providers should route between them inside that handler.

```go
func readProperty(
	ctx context.Context,
	source backit.Address,
	request *bacnet.ReadPropertyRequest,
) (*bacnet.ReadPropertyACK, error) {
	switch request.ObjectType {
	case bacnet.OBJECT_ANALOG_INPUT:
		return analogInputs.ReadProperty(ctx, request)

	case bacnet.OBJECT_BINARY_OUTPUT:
		return binaryOutputs.ReadProperty(ctx, request)

	default:
		return nil, ErrUnknownObject
	}
}
```

Multiple requests may invoke the same handler concurrently.

## Who-Is handling

Who-Is is an unconfirmed BACnet service. A matching device responds with an I-Am message rather than an acknowledgment.

When no custom Who-Is handler is configured, `backit` can provide default behavior:

* Respond to an unrestricted Who-Is.
* Respond when the configured Device ID falls within the requested range.
* Ignore requests for other device ranges.

A custom handler may override or suppress the response.

```go
type WhoIsHandler func(
	ctx context.Context,
	source Address,
	request *bacnet.WhoIs,
) (*bacnet.IAm, error)
```

Returning a nil I-Am and nil error intentionally suppresses the response.

## Lifecycle

Start a device with a parent context:

```go
if err := device.Start(ctx); err != nil {
	return err
}
```

Stop it explicitly when shutting down:

```go
if err := device.Stop(); err != nil {
	log.Printf("stop device: %v", err)
}
```

Cancellation and shutdown perform the following sequence:

1. Cancel the device context.
2. Close the UDP socket, unblocking `ReadFromUDP`.
3. Stop the receive and FDR renewal loops.
4. Prevent new service handlers from being dispatched.
5. Wait for active service handlers to finish.
6. Clear runtime state.

Service handlers should observe their supplied context and return promptly when it is canceled.

## Error handling

Methods such as `NewDevice`, `Start`, and `Stop` return errors directly.

Errors occurring inside background goroutines are reported through the optional `OnError` callback:

```go
OnError: func(err error) {
	log.Printf("BACnet error: %v", err)
},
```

If `OnError` is not configured, background errors are not automatically written to stdout or stderr.

The library does not impose an application logging framework.

## Architecture

The intended processing path is:

```text
UDP datagram
    |
    v
BVLC decoding
    |
    +-- BVLC management result
    |       |
    |       +-- FDR manager
    |
    v
NPDU decoding
    |
    +-- Network-layer message
    |
    v
APDU decoding
    |
    +-- OnAPDU observer
    |
    v
Service dispatch
    |
    +-- Who-Is handler
    +-- ReadProperty handler
    +-- WriteProperty handler
    +-- COV handler
```

The network receive loop does not wait for application service handlers. Confirmed service requests are dispatched as concurrent tasks and retain their source and invoke-ID information for the eventual response.

## Relationship to go-bacnet

`backit` provides lifecycle, dispatch, service handling, and higher-level BACnet behavior.

`go-bacnet` provides lower-level protocol structures and encoding/decoding.

The intended boundary is:

```text
Application
    |
    v
backit
    |
    v
go-bacnet
    |
    v
BACnet/IP
```

Applications should generally interact with `backit` rather than directly constructing BVLC, NPDU, or APDU packets.

## Development

Clone both repositories next to one another:

```text
workspace/
├── backit/
└── go-bacnet/
```

A Go workspace can be used while developing both modules:

```bash
go work init ./backit ./go-bacnet
```

Run tests with:

```bash
go test ./...
```

Run the race detector when changing lifecycle, listener, or dispatch code:

```bash
go test -race ./...
```

## License

License information has not yet been finalized. See the repository license file when available.

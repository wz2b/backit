package backit

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"
)

type DeviceID uint32

const MaxDeviceID DeviceID = 4_194_302

func (id DeviceID) Valid() bool {
	return id <= MaxDeviceID
}

type VendorId uint16
type APDULength uint32

const (
	MaxAPDU50      uint32 = 50
	MaxAPDU128     uint32 = 128
	MaxAPDU206     uint32 = 206
	MaxAPDU480     uint32 = 480
	MaxAPDU1024    uint32 = 1024
	MaxAPDU1476    uint32 = 1476
	DefaultMaxAPDU        = MaxAPDU1476
)

type DeviceConfig struct {
	DeviceID DeviceID
	VendorID VendorId
	MaxAPDU  APDULength

	NetworkId uint16

	// LocalAddress controls the interface and port to bind.
	// Examples:
	//   ":47808"
	//   "0.0.0.0:47808"
	//   "10.7.4.25:47808"
	LocalAddress string

	// BBMDAddress enables foreign-device registration when non-empty.
	// Example: "10.7.4.10:47808"
	//BBMDAddress string

	ForeignDeviceTarget string
	// ForeignDeviceTTL controls the requested FDR lifetime.
	ForeignDeviceTTL time.Duration

	DispatchTimeout time.Duration

	OnAPDU                    APDUListener
	OnReadProperty            ReadPropertyHandler
	OnError                   ErrorHandler
	OnForeignDeviceRegistered OnForeignDeviceRegistered
	OnWhoIs                   WhoIsHandler
	OnWhoHas                  WhoHasHandler
	OnCOVUpdate               COVHandler

	Logger Logger
}

type Device struct {
	config DeviceConfig

	mu sync.Mutex

	running  bool
	stopping bool

	conn            *net.UDPConn
	cancel          context.CancelFunc
	dispatchContext context.Context

	serviceWG  sync.WaitGroup
	dispatchWG sync.WaitGroup

	fdrTarget  *net.UDPAddr
	fdrPacket  []byte
	fdrResults chan fdrResult

	logger Logger
}

func NewDevice(config DeviceConfig) (*Device, error) {
	if !config.DeviceID.Valid() {
		return nil, fmt.Errorf(
			"invalid BACnet device ID %d: maximum is %d",
			config.DeviceID,
			MaxDeviceID,
		)
	}

	if config.LocalAddress == "" {
		config.LocalAddress = ":47808"
	}

	if config.MaxAPDU == 0 {
		config.MaxAPDU = APDULength(DefaultMaxAPDU)
	}

	if config.ForeignDeviceTTL == 0 {
		config.ForeignDeviceTTL = 10 * time.Minute
	}

	if config.ForeignDeviceTTL < 0 {
		return nil, errors.New("foreign-device TTL cannot be negative")
	}

	return &Device{
		config:     config,
		fdrResults: make(chan fdrResult, 1),
		logger:     resolveLogger(config.Logger),
	}, nil
}

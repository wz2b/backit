package backit

import (
	"fmt"

	bacnet "github.com/wz2b/go-bacnet/src"
)

func (d *Device) protocolServicesSupportedValue() ([]byte, error) {
	const serviceBitCount = 41

	services := []int{
		int(bacnet.SERVICE_SUPPORTED_READ_PROPERTY),
		int(bacnet.SERVICE_SUPPORTED_I_AM),
		int(bacnet.SERVICE_SUPPORTED_WHO_IS),
	}

	if d.config.OnCOVUpdate != nil {
		services = append(
			services,
			int(bacnet.SERVICE_SUPPORTED_SUBSCRIBE_COV),
			int(bacnet.SERVICE_SUPPORTED_CONFIRMED_COV_NOTIFICATION),
			int(bacnet.SERVICE_SUPPORTED_UNCONFIRMED_COV_NOTIFICATION),
		)
	}

	value, err := bacnet.EncodeApplicationBitString(
		serviceBitCount,
		services...,
	)
	if err != nil {
		return nil, fmt.Errorf(
			"encode Protocol_Services_Supported: %w",
			err,
		)
	}

	return value, nil
}

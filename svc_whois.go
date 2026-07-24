package backit

import (
	"context"
	"errors"
	"fmt"

	bacnet "github.com/wz2b/go-bacnet/src"
)

type WhoIsHandler func(
	ctx context.Context,
	source Address,
	request *bacnet.WhoIs,
) (*bacnet.IAm, error)

func (d *Device) dispatchWhoIs(
	ctx context.Context,
	source Address,
	request *bacnet.WhoIs,
) {
	d.dispatchWG.Add(1)

	go func() {
		defer d.dispatchWG.Done()

		handler := d.config.OnWhoIs
		if handler == nil {
			handler = d.defaultWhoIsHandler
		}

		response, err := handler(ctx, source, request)
		if err != nil {
			d.reportError(fmt.Errorf(
				"handle Who-Is from %v: %w",
				source,
				err,
			))
			return
		}

		if response == nil {
			return
		}

		if err := d.sendIAm(response); err != nil {
			d.reportError(fmt.Errorf(
				"send I-Am response: %w",
				err,
			))
		}
	}()
}

func (d *Device) defaultWhoIsHandler(
	ctx context.Context,
	source Address,
	request *bacnet.WhoIs,
) (*bacnet.IAm, error) {
	if request == nil {
		return nil, errors.New("nil Who-Is request")
	}

	if !d.whoIsIncludesDevice(request) {
		return nil, nil
	}

	return d.makeIAm(), nil
}

func (d *Device) whoIsIncludesDevice(
	request *bacnet.WhoIs,
) bool {
	// No limits means every device is being requested.
	if request.LowLimit < 0 && request.HighLimit < 0 {
		return true
	}

	deviceID := int32(d.config.DeviceID)

	return deviceID >= request.LowLimit &&
		deviceID <= request.HighLimit
}

func (d *Device) makeIAm() *bacnet.IAm {
	return bacnet.NewIAmAPDU(
		nil,
		uint32(d.config.DeviceID),
		uint32(d.config.MaxAPDU),
		uint16(d.config.VendorID),
	)
}

func (d *Device) sendIAm(iam *bacnet.IAm) error {
	if iam == nil {
		return errors.New("send I-Am: nil I-Am")
	}

	// Encode populates iam.PDU and iam.Length.
	iam.Encode()

	if iam.Length <= 0 || len(iam.PDU) < iam.Length {
		return fmt.Errorf(
			"send I-Am: invalid encoded APDU length %d, buffer length %d",
			iam.Length,
			len(iam.PDU),
		)
	}

	npdu := bacnet.NewNPDU(
		nil,
		nil,
		nil,
		false,
		0,
	).Encode()

	if npdu.Length <= 0 || len(npdu.PDU) < npdu.Length {
		return fmt.Errorf(
			"send I-Am: invalid encoded NPDU length %d, buffer length %d",
			npdu.Length,
			len(npdu.PDU),
		)
	}

	npduAndAPDU := make(
		[]byte,
		0,
		npdu.Length+iam.Length,
	)

	npduAndAPDU = append(
		npduAndAPDU,
		npdu.PDU[:npdu.Length]...,
	)

	npduAndAPDU = append(
		npduAndAPDU,
		iam.PDU[:iam.Length]...,
	)

	return d.sendBroadcast(npduAndAPDU)
}

func decodeWhoIs(
	requestContext *APDUContext,
) (*bacnet.WhoIs, error) {
	if requestContext == nil {
		return nil, errors.New("decode Who-Is: nil request context")
	}

	service := bacnet.NewWhoIsAPDU(
		append([]byte(nil), requestContext.APDU...),
		-1,
		-1,
	).Decode()

	request, ok := service.(*bacnet.WhoIs)
	if !ok {
		return nil, fmt.Errorf(
			"decode Who-Is returned %T",
			service,
		)
	}

	return request, nil
}

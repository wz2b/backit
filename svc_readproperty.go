// svc_readproperty.go
package backit

import (
	"context"
	"errors"
	"fmt"

	bacnet "github.com/wz2b/go-bacnet/src"
)

type ReadPropertyHandler func(
	ctx context.Context,
	source Address,
	request *bacnet.ReadPropertyRequest,
) (*bacnet.ReadPropertyACK, error)

func (d *Device) dispatchReadProperty(
	source Address,
	invokeID byte,
	request *bacnet.ReadPropertyRequest,
) {
	d.dispatchWG.Add(1)

	go func() {
		defer d.dispatchWG.Done()

		ctx := d.dispatchContext
		cancel := func() {}

		if d.config.DispatchTimeout > 0 {
			ctx, cancel = context.WithTimeout(
				d.dispatchContext,
				d.config.DispatchTimeout,
			)
		}
		defer cancel()

		ack, err := d.handleReadProperty(
			ctx,
			source,
			request,
		)
		if err != nil {
			if sendErr := d.sendReadPropertyError(
				source,
				invokeID,
				request,
				err,
			); sendErr != nil {
				d.reportError(fmt.Errorf(
					"send ReadProperty error response: %w",
					sendErr,
				))
			}

			return
		}

		if ack == nil {
			handlerErr := errors.New(
				"ReadProperty handler returned nil ACK and nil error",
			)

			d.reportError(handlerErr)

			if sendErr := d.sendReadPropertyError(
				source,
				invokeID,
				request,
				handlerErr,
			); sendErr != nil {
				d.reportError(fmt.Errorf(
					"send ReadProperty nil-response error: %w",
					sendErr,
				))
			}

			return
		}

		// These values belong to the request transaction rather than
		// the application-provided property value.
		ack.InvokeID = invokeID
		ack.ObjectType = request.ObjectType
		ack.ObjectInstance = request.ObjectInstance
		ack.PropertyIdentifier = request.PropertyIdentifier
		ack.ArrayIndex = request.ArrayIndex

		if err := d.sendReadPropertyACK(
			source,
			ack,
		); err != nil {
			d.reportError(fmt.Errorf(
				"send ReadProperty ACK: %w",
				err,
			))
		}
	}()
}

func (d *Device) sendReadPropertyError(
	source Address,
	invokeID byte,
	request *bacnet.ReadPropertyRequest,
	handlerErr error,
) error {
	if request == nil {
		return errors.New(
			"send ReadProperty error: nil request",
		)
	}

	if handlerErr == nil {
		return errors.New(
			"send ReadProperty error: nil handler error",
		)
	}

	target, err := udpAddressFromAddress(source)
	if err != nil {
		return fmt.Errorf(
			"send ReadProperty error: invalid destination: %w",
			err,
		)
	}

	/*
		BACnet Error PDU for ReadProperty:

		    byte 0: Error PDU type
		    byte 1: original invoke ID
		    byte 2: ReadProperty service choice
		    byte 3: application ENUMERATED, length 1
		    byte 4: error class
		    byte 5: application ENUMERATED, length 1
		    byte 6: error code
	*/

	apdu := []byte{
		bacnet.PDU_TYPE_ERROR,
		invokeID,
		bacnet.SERVICE_CONFIRMED_READ_PROPERTY,

		0x91,
		byte(bacnet.ERROR_CLASS_PROPERTY),

		0x91,
		byte(bacnet.ERROR_CODE_UNKNOWN_PROPERTY),
	}

	npdu := bacnet.NewNPDU(
		nil,
		nil,
		nil,
		false,
		0,
	).Encode()

	npduAndAPDU := make(
		[]byte,
		0,
		npdu.Length+len(apdu),
	)

	npduAndAPDU = append(
		npduAndAPDU,
		npdu.PDU[:npdu.Length]...,
	)

	npduAndAPDU = append(
		npduAndAPDU,
		apdu...,
	)

	if err := d.sendUnicast(target, npduAndAPDU); err != nil {
		return fmt.Errorf(
			"send ReadProperty error for object %d:%d property %d: %w",
			request.ObjectType,
			request.ObjectInstance,
			request.PropertyIdentifier,
			err,
		)
	}

	return nil
}

func (d *Device) sendReadPropertyACK(
	source Address,
	ack *bacnet.ReadPropertyACK,
) error {
	if ack == nil {
		return errors.New("send ReadProperty ACK: nil ACK")
	}

	target, err := udpAddressFromAddress(source)
	if err != nil {
		return fmt.Errorf(
			"send ReadProperty ACK: invalid destination: %w",
			err,
		)
	}

	ack.Encode()

	if ack.Length <= 0 || len(ack.PDU) < ack.Length {
		return fmt.Errorf(
			"send ReadProperty ACK: invalid encoded APDU length %d",
			ack.Length,
		)
	}

	npdu := bacnet.NewNPDU(
		nil,
		nil,
		nil,
		false,
		0,
	).Encode()

	npduAndAPDU := make(
		[]byte,
		0,
		npdu.Length+ack.Length,
	)

	npduAndAPDU = append(
		npduAndAPDU,
		npdu.PDU[:npdu.Length]...,
	)

	npduAndAPDU = append(
		npduAndAPDU,
		ack.PDU[:ack.Length]...,
	)

	return d.sendUnicast(target, npduAndAPDU)
}

func decodeReadPropertyRequest(
	serviceData []byte,
) (*bacnet.ReadPropertyRequest, error) {
	if len(serviceData) == 0 {
		return nil, errors.New(
			"empty ReadProperty service data",
		)
	}

	return bacnet.NewReadPropertyRequest(
		append([]byte(nil), serviceData...),
	).Decode()
}

func (d *Device) readDeviceProperty(
	request *bacnet.ReadPropertyRequest,
) (*bacnet.ReadPropertyACK, error) {
	switch request.PropertyIdentifier {
	case uint32(bacnet.PROP_PROTOCOL_SERVICES_SUPPORTED):
		if request.ArrayIndex != nil {
			return nil, errors.New(
				"Protocol_Services_Supported does not support an array index",
			)
		}

		value, err := d.protocolServicesSupportedValue()
		if err != nil {
			return nil, err
		}

		return &bacnet.ReadPropertyACK{
			EncodedValue: value,
		}, nil

	default:
		return nil, fmt.Errorf(
			"Device property %d is not implemented",
			request.PropertyIdentifier,
		)
	}
}

// This function first looks to see if this is an internally handled
// property (one about the device itself).  If so it just answers
// it, otherwise it lets the library user handle the request.
func (d *Device) handleReadProperty(
	ctx context.Context,
	source Address,
	request *bacnet.ReadPropertyRequest,
) (*bacnet.ReadPropertyACK, error) {
	if request == nil {
		return nil, errors.New("handle ReadProperty: nil request")
	}

	// backit automatically handles properties of its own Device object.
	if request.ObjectType == bacnet.OBJECT_DEVICE &&
		request.ObjectInstance == uint32(d.config.DeviceID) {
		return d.readDeviceProperty(request)
	}

	// Other objects are offered to the application.
	if d.config.OnReadProperty == nil {
		return nil, fmt.Errorf(
			"no ReadProperty handler for object %d:%d",
			request.ObjectType,
			request.ObjectInstance,
		)
	}

	return d.config.OnReadProperty(ctx, source, request)
}

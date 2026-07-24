// dispatch.go
package backit

import (
	"context"
	"errors"
	"fmt"
	"net"

	bacnet "github.com/wz2b/go-bacnet/src"
)

func (d *Device) dispatchPacket(
	ctx context.Context,
	sender *net.UDPAddr,
	packet []byte,
) error {
	packetContext, err := decodePacket(packet, sender)
	if err != nil {
		return err
	}

	if packetContext == nil {
		return nil
	}

	npdu := packetContext.NPDU
	if npdu == nil {
		return errors.New("decoded packet contains no NPDU")
	}

	source, err := addressFromUDP(packetContext.OriginalSender)
	if err != nil {
		return fmt.Errorf(
			"convert BACnet source address: %w",
			err,
		)
	}

	if npdu.NetworkLayer {
		return d.dispatchNetworkMessage(
			ctx,
			source,
			npdu,
		)
	}

	if len(packetContext.APDU) == 0 {
		return errors.New(
			"application NPDU contains no APDU",
		)
	}

	if d.config.OnAPDU != nil {
		d.config.OnAPDU(source, APDU{
			Data: append([]byte(nil), packetContext.APDU...),
		})
	}

	switch packetContext.PDUType {
	case bacnet.PDU_TYPE_UNCONFIRMED_SERVICE_REQUEST:
		return d.dispatchUnconfirmedService(
			ctx,
			source,
			packetContext,
		)

	case bacnet.PDU_TYPE_CONFIRMED_SERVICE_REQUEST:
		return d.dispatchConfirmedService(
			source,
			packetContext,
		)

	default:
		return nil
	}
}

func (d *Device) dispatchUnconfirmedService(
	ctx context.Context,
	source Address,
	apduContext *APDUContext,
) error {
	switch apduContext.ServiceChoice {
	case bacnet.SERVICE_UNCONFIRMED_WHO_IS:
		whoIs, err := decodeWhoIs(apduContext)
		if err != nil {
			return fmt.Errorf("decode Who-Is: %w", err)
		}

		d.dispatchWhoIs(
			ctx,
			source,
			whoIs,
		)

	case bacnet.SERVICE_UNCONFIRMED_WHO_HAS:
		whoHas, err := decodeWhoHas(apduContext)
		if err != nil {
			return fmt.Errorf("decode Who-Has: %w", err)
		}

		d.dispatchWhoHas(
			ctx,
			source,
			whoHas,
		)
	}

	return nil
}

func (d *Device) dispatchConfirmedService(
	source Address,
	apduContext *APDUContext,
) error {
	if apduContext.Segmented {
		return errors.New(
			"segmented confirmed requests are not yet supported",
		)
	}

	switch apduContext.ServiceChoice {
	case bacnet.SERVICE_CONFIRMED_READ_PROPERTY:
		request, err := decodeReadPropertyRequest(
			apduContext.ServiceData,
		)
		if err != nil {
			return fmt.Errorf(
				"decode ReadProperty: %w",
				err,
			)
		}

		if d.config.OnReadProperty == nil {
			return errors.New(
				"ReadProperty request received but no handler is configured",
			)
		}

		d.dispatchReadProperty(
			source,
			apduContext.InvokeID,
			request,
		)
	}

	return nil
}

func (d *Device) dispatchNetworkMessage(
	ctx context.Context,
	source Address,
	npdu *bacnet.NPDU,
) error {
	data, ok := npdu.NetworkMessageData()
	if !ok {
		return errors.New("NPDU is not a network-layer message")
	}

	switch npdu.MessageType {
	case byte(bacnet.NETWORK_MESSAGE_WHO_IS_ROUTER_TO_NETWORK):
		return d.dispatchWhoIsRouterToNetwork(
			ctx,
			source,
			npdu,
			data,
		)

	case byte(bacnet.NETWORK_MESSAGE_I_AM_ROUTER_TO_NETWORK):
		return d.dispatchIAmRouterToNetwork(
			ctx,
			source,
			npdu,
			data,
		)

	default:
		return nil
	}
}

func (d *Device) dispatchWhoIsRouterToNetwork(
	ctx context.Context,
	source Address,
	npdu *bacnet.NPDU,
	data []byte,
) error {
	request := bacnet.NewWhoIsRouterToNetwork(
		data,
		nil,
	).Decode()

	if request.Length < 0 {
		return errors.New(
			"malformed Who-Is-Router-To-Network message",
		)
	}

	if request.NetworkNumber == nil {
		d.logger.Debugf(
			"Who-Is-Router-To-Network from %v for all networks raw=% X",
			source,
			data,
		)
	} else {
		d.logger.Debugf(
			"Who-Is-Router-To-Network from %v for network %d raw=% X",
			source,
			*request.NetworkNumber,
			data,
		)
	}

	return nil
}

func (d *Device) dispatchIAmRouterToNetwork(ctx context.Context, source Address, npdu *bacnet.NPDU, data []byte) error {
	d.logger.Debugf("Received an I-Am-Router-To-Network message; ignoring it")
	return nil
}

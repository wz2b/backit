// decode.go
package backit

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"

	bacnet "github.com/wz2b/go-bacnet/src"
)

func decodePacket(
	packet []byte,
	sender *net.UDPAddr,
) (*APDUContext, error) {
	if sender == nil {
		return nil, errors.New("decode request: nil UDP sender")
	}

	if len(packet) < 4 {
		return nil, errors.New("packet too short for BVLC")
	}

	if packet[0] != byte(bacnet.BVLCTypeBACnetIP) {
		return nil, errors.New("not BACnet/IP")
	}

	declaredLength := int(binary.BigEndian.Uint16(packet[2:4]))
	if declaredLength != len(packet) {
		return nil, fmt.Errorf(
			"BVLC length mismatch: declared=%d actual=%d",
			declaredLength,
			len(packet),
		)
	}

	ctx := &APDUContext{
		RawPacket: append([]byte(nil), packet...),

		UDPSender: &net.UDPAddr{
			IP:   append(net.IP(nil), sender.IP...),
			Port: sender.Port,
			Zone: sender.Zone,
		},

		OriginalSender: &net.UDPAddr{
			IP:   append(net.IP(nil), sender.IP...),
			Port: sender.Port,
			Zone: sender.Zone,
		},

		BVLCFunction: bacnet.BVLCFunction(packet[1]),
	}

	var npduBytes []byte

	switch ctx.BVLCFunction {
	case bacnet.ForwardedNPDU:
		// Four-byte BVLC header plus six-byte original source address.
		if len(packet) < 10 {
			return nil, errors.New("truncated Forwarded-NPDU")
		}

		ctx.OriginalSender = &net.UDPAddr{
			IP: net.IPv4(
				packet[4],
				packet[5],
				packet[6],
				packet[7],
			),
			Port: int(binary.BigEndian.Uint16(packet[8:10])),
		}

		npduBytes = packet[10:]

	case bacnet.OriginalUnicastNPDU,
		bacnet.OriginalBroadcastNPDU:
		npduBytes = packet[4:]

	default:
		// BVLC Result, Register-Foreign-Device, management messages, etc.
		// These are not BACnet application requests.
		return nil, nil
	}

	if len(npduBytes) == 0 {
		return nil, errors.New("packet contains no NPDU")
	}

	ctx.NPDUData = append([]byte(nil), npduBytes...)

	npdu := bacnet.NewNPDU(
		ctx.NPDUData,
		nil,
		nil,
		false,
		0,
	).Decode()

	if npdu == nil {
		return nil, errors.New("failed to decode NPDU")
	}

	ctx.NPDU = npdu

	if npdu.NetworkLayer {
		// Who-Is-Router-To-Network, I-Am-Router-To-Network, etc.
		// Network-layer messages do not contain an APDU.
		return nil, nil
	}

	if npdu.Length < 0 || npdu.Length >= len(ctx.NPDUData) {
		return nil, fmt.Errorf(
			"NPDU contains no APDU: NPDU length=%d packet length=%d",
			npdu.Length,
			len(ctx.NPDUData),
		)
	}

	ctx.APDU = append(
		[]byte(nil),
		ctx.NPDUData[npdu.Length:]...,
	)

	if len(ctx.APDU) < 1 {
		return nil, errors.New("APDU too short")
	}

	// Upper nibble is the APDU type. Lower bits contain flags.
	ctx.PDUType = ctx.APDU[0] & 0xF0

	switch ctx.PDUType {
	case bacnet.PDU_TYPE_UNCONFIRMED_SERVICE_REQUEST:
		if len(ctx.APDU) < 2 {
			return nil, errors.New(
				"unconfirmed-request APDU too short",
			)
		}

		ctx.ServiceChoice = ctx.APDU[1]
		ctx.ServiceData = append(
			[]byte(nil),
			ctx.APDU[2:]...,
		)

	case bacnet.PDU_TYPE_CONFIRMED_SERVICE_REQUEST:
		if len(ctx.APDU) < 4 {
			return nil, errors.New(
				"confirmed-request APDU too short",
			)
		}

		ctx.Segmented = ctx.APDU[0]&0x08 != 0
		ctx.InvokeID = ctx.APDU[2]

		if ctx.Segmented {
			/*
				byte 0: PDU type and flags
				byte 1: max segments / max APDU
				byte 2: invoke ID
				byte 3: sequence number
				byte 4: proposed window size
				byte 5: service choice
				byte 6+: service data
			*/
			if len(ctx.APDU) < 6 {
				return nil, errors.New(
					"segmented confirmed-request APDU too short",
				)
			}

			ctx.ServiceChoice = ctx.APDU[5]
			ctx.ServiceData = append(
				[]byte(nil),
				ctx.APDU[6:]...,
			)
		} else {
			/*
				byte 0: PDU type and flags
				byte 1: max segments / max APDU
				byte 2: invoke ID
				byte 3: service choice
				byte 4+: service data
			*/
			ctx.ServiceChoice = ctx.APDU[3]
			ctx.ServiceData = append(
				[]byte(nil),
				ctx.APDU[4:]...,
			)
		}

	default:
		// SimpleACK, ComplexACK, Error, Reject, Abort, SegmentACK, etc.
		// They are legitimate APDUs, but not incoming service requests.
		return nil, nil
	}

	return ctx, nil
}

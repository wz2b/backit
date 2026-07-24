// apdu.go
package backit

import (
	"net"

	bacnet "github.com/wz2b/go-bacnet/src"
)

type APDUContext struct {
	RawPacket []byte

	UDPSender      *net.UDPAddr
	OriginalSender *net.UDPAddr

	BVLCFunction bacnet.BVLCFunction

	NPDUData []byte
	NPDU     *bacnet.NPDU

	APDU []byte

	PDUType       byte
	Segmented     bool
	InvokeID      byte
	ServiceChoice byte
	ServiceData   []byte
}

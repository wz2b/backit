// listener.go
package backit

import (
	"time"
)

type Address struct {
	Network uint16
	MAC     []byte
}

type APDU struct {
	// Temporary placeholder until the APDU model settles.
	Data []byte
}

type APDUEvent struct {
	Source      Address
	Destination Address
	APDU        APDU
	ReceivedAt  time.Time
}

type APDUListener func(source Address, apdu APDU)

//
// This function returns a remove function - the user can ignore this if
// they want, but it's recommended they do this:
//
// remove := device.AddAPDUListener(func(event backit.APDUEvent) {
//	log.Printf("APDU from %v", event.Source)
//})
//defer remove()
//

func (d *Device) notifyAPDU(
	source Address,
	apdu APDU,
) {
	if d.config.OnAPDU != nil {
		d.config.OnAPDU(source, apdu)
	}
}

// errors.go
package backit

type ErrorHandler func(error)

func (d *Device) reportError(err error) {
	if err == nil {
		return
	}

	if d.config.OnError != nil {
		d.config.OnError(err)
	}
}

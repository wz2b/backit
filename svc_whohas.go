package backit

import (
	"context"
	"errors"
	"fmt"

	bacnet "github.com/wz2b/go-bacnet/src"
)

type WhoHasHandler func(
	ctx context.Context,
	source Address,
	request *bacnet.WhoHas,
) (*bacnet.IHave, error)

func (d *Device) dispatchWhoHas(
	ctx context.Context,
	source Address,
	request *bacnet.WhoHas,
) {
	d.dispatchWG.Add(1)

	go func() {
		defer d.dispatchWG.Done()

		handler := d.config.OnWhoHas
		if handler == nil {
			return
		}

		iHave, err := handler(ctx, source, request)
		if err != nil {
			//d.logger.Printf(
			//	"handle Who-Has from %v: %v",
			//	source,
			//	err,
			//)
			return
		}

		// The requested object is not present, so Who-Has receives
		// no response.
		if iHave == nil {
			return
		}

		//if err := d.sendIHave(source, iHave); err != nil {
		//	d.logger.Printf(
		//		"send I-Have to %v: %v",
		//		source,
		//		err,
		//	)
		//}
	}()
}

func decodeWhoHas(
	requestContext *APDUContext,
) (*bacnet.WhoHas, error) {
	if requestContext == nil {
		return nil, errors.New("decode Who-Has: nil request context")
	}

	request := &bacnet.WhoHas{
		PDU: append([]byte(nil), requestContext.APDU...),
	}

	service := request.Decode()

	decoded, ok := service.(*bacnet.WhoHas)
	if !ok {
		return nil, fmt.Errorf(
			"decode Who-Has returned %T",
			service,
		)
	}

	return decoded, nil
}

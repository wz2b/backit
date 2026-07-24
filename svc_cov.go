package backit

import (
	"context"

	bacnet "github.com/wz2b/go-bacnet/src"
)

type COVTarget struct {
	Object   bacnet.BACNET_OBJECT_ID
	Property *bacnet.PropertyReference // nil for SubscribeCOV
}

type COVUpdate struct {
	Values []bacnet.PropertyValue
}

type COVPublisher func(update COVUpdate) error

type COVHandler func(
	ctx context.Context,
	target COVTarget,
	publish COVPublisher,
) (initial COVUpdate, err error)

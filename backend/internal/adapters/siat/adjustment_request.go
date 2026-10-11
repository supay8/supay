package siat

import "github.com/ron86i/go-siat/v2/pkg/models"

// go-siat v2.1.1 omits WithCodigoModalidad on adjustment lifecycle builders.
// Infer the SDK's internal request type from its public wrapper to set the
// exported field before transport, without reflection or changing the SDK.
func unwrapAdjustmentRequest[T any](request models.RequestWrapper[T]) *T {
	return models.UnwrapInternalRequest[T](request)
}

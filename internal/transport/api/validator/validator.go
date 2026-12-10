// Package validator configures gin's request binding.
package validator

import (
	"reflect"
	"strings"

	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
)

// Setup makes validation errors name fields as the client sent them
// ("service_id", not "ServiceID"), and rejects JSON fields the request type
// does not declare, so a typo in a field name is an error, not a silent drop.
// It changes gin's global binding engine: call it once, before serving.
func Setup() {
	binding.EnableDecoderDisallowUnknownFields = true
	if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
		v.RegisterTagNameFunc(jsonName)
	}
}

func jsonName(field reflect.StructField) string {
	name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
	if name == "-" || name == "" {
		return field.Name
	}
	return name
}

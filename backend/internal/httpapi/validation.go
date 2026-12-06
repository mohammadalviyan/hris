package httpapi

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
)

// Field error codes. Clients may switch on them; the list is mirrored in
// docs/04-api.md.
const (
	FieldCodeRequired      = "required"
	FieldCodeInvalidType   = "invalid_type"
	FieldCodeTooShort      = "too_short"
	FieldCodeTooLong       = "too_long"
	FieldCodeTooSmall      = "too_small"
	FieldCodeTooLarge      = "too_large"
	FieldCodeInvalidEnum   = "invalid_enum"
	FieldCodeInvalidFormat = "invalid_format"
	FieldCodeUnknownField  = "unknown_field"
	FieldCodeInvalid       = "invalid"
	// FieldCodeDuplicate marks a value that must be unique and is taken
	// (set by services, never by the schema validator).
	FieldCodeDuplicate = "duplicate"
)

// classifyOpenAPIError maps a kin-openapi request validation error to a
// problem, or returns nil when err is not one.
func classifyOpenAPIError(err error) *Error {
	var multi openapi3.MultiError
	var reqErr *openapi3filter.RequestError
	if !errors.As(err, &multi) && !errors.As(err, &reqErr) {
		return nil
	}

	var fields []FieldError
	for _, re := range requestErrors(err) {
		switch {
		case re.Parameter != nil:
			fields = append(fields, schemaFieldErrors(re.Parameter.Name, re.Err)...)
		case re.RequestBody != nil && errors.Is(re.Err, openapi3filter.ErrInvalidRequired):
			return newBadRequestError("Body request wajib diisi.", err)
		case re.RequestBody != nil && re.Err == nil:
			// Content-Type not declared for this operation.
			return newBadRequestError("Content-Type request tidak didukung endpoint ini.", err)
		case re.RequestBody != nil:
			if _, ok := errors.AsType[*openapi3filter.ParseError](re.Err); ok {
				return newBadRequestError("Body request bukan JSON yang valid.", err)
			}
			if _, ok := errors.AsType[*openapi3.SchemaError](re.Err); !ok {
				// Reading the body failed (e.g. *http.MaxBytesError).
				if e := classify(re.Err); e != nil {
					return e
				}
				return newBadRequestError("Body request tidak dapat dibaca.", err)
			}
			fields = append(fields, schemaFieldErrors("", re.Err)...)
		default:
			// Security requirement errors and the like: not a field error.
			return newBadRequestError("Request tidak sesuai kontrak API.", err)
		}
	}
	if len(fields) == 0 {
		return newBadRequestError("Request tidak sesuai kontrak API.", err)
	}
	e := NewValidationError(fields...)
	e.Err = err
	return e
}

// requestErrors flattens the MultiError tree ValidateRequest returns with
// Options.MultiError into its RequestErrors.
func requestErrors(err error) []*openapi3filter.RequestError {
	if multi, ok := err.(openapi3.MultiError); ok { //nolint:errorlint // walking the tree level by level.
		var out []*openapi3filter.RequestError
		for _, e := range multi {
			out = append(out, requestErrors(e)...)
		}
		return out
	}
	if re, ok := errors.AsType[*openapi3filter.RequestError](err); ok {
		return []*openapi3filter.RequestError{re}
	}
	return nil
}

// schemaFieldErrors converts the errors under one parameter or body into
// field errors. prefix is the parameter name, or "" for the body.
func schemaFieldErrors(prefix string, err error) []FieldError {
	switch {
	case err == nil:
		return []FieldError{newFieldError(prefix, FieldCodeInvalid, nil)}
	case errors.Is(err, openapi3filter.ErrInvalidRequired), errors.Is(err, openapi3filter.ErrInvalidEmptyValue):
		return []FieldError{newFieldError(prefix, FieldCodeRequired, nil)}
	}

	if multi, ok := err.(openapi3.MultiError); ok { //nolint:errorlint // walking the tree level by level.
		var out []FieldError
		for _, e := range multi {
			out = append(out, schemaFieldErrors(prefix, e)...)
		}
		return out
	}

	se, ok := errors.AsType[*openapi3.SchemaError](err)
	if !ok {
		// A parameter that could not be parsed, e.g. limit=abc.
		if _, ok := errors.AsType[*openapi3filter.ParseError](err); ok {
			return []FieldError{newFieldError(prefix, FieldCodeInvalidType, nil)}
		}
		return []FieldError{newFieldError(prefix, FieldCodeInvalid, nil)}
	}

	// A wrapper error (allOf, $ref, the root object) carries its causes in
	// Origin; report the causes, not the wrapper.
	if se.Origin != nil {
		var sub openapi3.MultiError
		if errors.As(se.Origin, &sub) {
			return schemaFieldErrors(prefix, sub)
		}
	}

	path := joinField(prefix, se.JSONPointer())

	// The JSON Schema 2020-12 validator (used for OpenAPI 3.1) reports a
	// missing or unknown property on its parent object; name each property.
	if verr, ok := errors.AsType[*jsonschema.ValidationError](se); ok {
		switch k := verr.ErrorKind.(type) {
		case *kind.Required:
			return propertyFieldErrors(path, k.Missing, FieldCodeRequired)
		case *kind.AdditionalProperties:
			return propertyFieldErrors(path, k.Properties, FieldCodeUnknownField)
		}
	}

	// kin-openapi's own validator reports an unknown property of an object
	// with additionalProperties: false on the object, as the "properties"
	// keyword with the reason `property "x" is unsupported`.
	if se.SchemaField == "properties" {
		if name, ok := unsupportedProperty(se.Reason); ok {
			return propertyFieldErrors(path, []string{name}, FieldCodeUnknownField)
		}
	}

	return []FieldError{newFieldError(path, fieldCode(se), se.Schema)}
}

// unsupportedProperty extracts x from `property "x" is unsupported`.
func unsupportedProperty(reason string) (string, bool) {
	rest, ok := strings.CutPrefix(reason, `property "`)
	if !ok {
		return "", false
	}
	name, ok := strings.CutSuffix(rest, `" is unsupported`)
	return name, ok && name != ""
}

func propertyFieldErrors(parent string, names []string, code string) []FieldError {
	out := make([]FieldError, 0, len(names))
	for _, name := range names {
		out = append(out, newFieldError(joinField(parent, []string{name}), code, nil))
	}
	return out
}

// fieldCode maps the failing JSON Schema keyword to a field error code.
func fieldCode(se *openapi3.SchemaError) string {
	switch se.SchemaField {
	case "required":
		return FieldCodeRequired
	case "type", "nullable":
		return FieldCodeInvalidType
	case "minLength", "minItems", "minProperties":
		return FieldCodeTooShort
	case "maxLength", "maxItems", "maxProperties":
		return FieldCodeTooLong
	case "minimum", "exclusiveMinimum":
		return FieldCodeTooSmall
	case "maximum", "exclusiveMaximum":
		return FieldCodeTooLarge
	case "enum", "const":
		return FieldCodeInvalidEnum
	case "format", "pattern":
		return FieldCodeInvalidFormat
	case "additionalProperties", "unevaluatedProperties":
		return FieldCodeUnknownField
	default:
		return FieldCodeInvalid
	}
}

// newFieldError builds a field error with its Indonesian message. schema,
// when known, supplies the limit the message names.
func newFieldError(field, code string, schema *openapi3.Schema) FieldError {
	return FieldError{Field: field, Code: code, Message: fieldMessage(code, schema)}
}

func fieldMessage(code string, s *openapi3.Schema) string {
	isArray := s != nil && s.Type != nil && s.Type.Is("array")
	switch code {
	case FieldCodeRequired:
		return "Wajib diisi."
	case FieldCodeInvalidType:
		return "Jenis nilai tidak sesuai."
	case FieldCodeTooShort:
		switch {
		case s != nil && isArray && s.MinItems > 0:
			return fmt.Sprintf("Minimal %d item.", s.MinItems)
		case s != nil && !isArray && s.MinLength > 0:
			return fmt.Sprintf("Minimal %d karakter.", s.MinLength)
		case s != nil && s.Type != nil && s.Type.Is("object") && s.MinProps == 1:
			return "Kirim minimal satu perubahan."
		case s != nil && s.Type != nil && s.Type.Is("object") && s.MinProps > 1:
			return fmt.Sprintf("Kirim minimal %d field.", s.MinProps)
		}
		return "Terlalu pendek."
	case FieldCodeTooLong:
		switch {
		case s != nil && isArray && s.MaxItems != nil:
			return fmt.Sprintf("Maksimal %d item.", *s.MaxItems)
		case s != nil && !isArray && s.MaxLength != nil:
			return fmt.Sprintf("Maksimal %d karakter.", *s.MaxLength)
		}
		return "Terlalu panjang."
	case FieldCodeTooSmall:
		if s != nil && s.Min != nil {
			return "Minimal " + formatNumber(*s.Min) + "."
		}
		return "Nilai terlalu kecil."
	case FieldCodeTooLarge:
		if s != nil && s.Max != nil {
			return "Maksimal " + formatNumber(*s.Max) + "."
		}
		return "Nilai terlalu besar."
	case FieldCodeInvalidEnum:
		return "Pilihan tidak dikenal."
	case FieldCodeInvalidFormat:
		return "Format tidak valid."
	case FieldCodeUnknownField:
		return "Field tidak dikenal."
	default:
		return "Nilai tidak valid."
	}
}

func formatNumber(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// joinField joins a field prefix and JSON pointer tokens with dots, the
// path syntax React Hook Form uses (items.0.name).
func joinField(prefix string, tokens []string) string {
	parts := make([]string, 0, len(tokens)+1)
	if prefix != "" {
		parts = append(parts, prefix)
	}
	parts = append(parts, tokens...)
	return strings.Join(parts, ".")
}

// classifyBindingError maps the parameter errors of the generated chi
// wrapper. The validator middleware catches these first; this covers routes
// it does not validate.
func classifyBindingError(err error) *Error {
	var param string
	code := FieldCodeInvalidType
	if e, ok := errors.AsType[*InvalidParamFormatError](err); ok {
		param = e.ParamName
	} else if e, ok := errors.AsType[*UnmarshalingParamError](err); ok {
		param = e.ParamName
	} else if e, ok := errors.AsType[*TooManyValuesForParamError](err); ok {
		param, code = e.ParamName, FieldCodeInvalid
	} else if e, ok := errors.AsType[*RequiredParamError](err); ok {
		param, code = e.ParamName, FieldCodeRequired
	} else if e, ok := errors.AsType[*RequiredHeaderError](err); ok {
		param, code = e.ParamName, FieldCodeRequired
	} else {
		return nil
	}
	e := NewValidationError(newFieldError(param, code, nil))
	e.Err = err
	return e
}

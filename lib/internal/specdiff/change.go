// SPDX-License-Identifier: Apache-2.0

package specdiff

import "strings"

// Severity says what a change does to someone who calls the API.
const (
	Breaking = "breaking" // a caller written for the old description can stop working
	Safe     = "safe"     // it can keep working as it is
	Info     = "info"     // worth knowing, never a break (a deprecation)
)

// The kinds of change. Each names one thing that differs, the part of the operation it is in and whose side it is on: a
// request side change breaks a caller by what it must send, a response side one by what it can no longer rely on reading.
const (
	OperationAdded        = "operation_added"
	OperationRemoved      = "operation_removed"
	OperationMoved        = "operation_moved" // the same operationId at another method or path
	OperationDeprecated   = "operation_deprecated"
	OperationUndeprecated = "operation_undeprecated"

	ParamAddedRequired = "param_added_required"
	ParamAddedOptional = "param_added_optional"
	ParamRemoved       = "param_removed"
	ParamNowRequired   = "param_now_required"
	ParamNowOptional   = "param_now_optional"
	ParamTypeChanged   = "param_type_changed"
	ParamEnumRemoved   = "param_enum_value_removed"
	ParamEnumAdded     = "param_enum_value_added"

	BodyAddedRequired      = "body_added_required"
	BodyAddedOptional      = "body_added_optional"
	BodyRemoved            = "body_removed"
	BodyNowRequired        = "body_now_required"
	BodyNowOptional        = "body_now_optional"
	BodyMediaRemoved       = "body_media_removed"
	BodyMediaAdded         = "body_media_added"
	BodyFieldAddedRequired = "body_field_added_required"
	BodyFieldAddedOptional = "body_field_added_optional"
	BodyFieldRemoved       = "body_field_removed"
	BodyFieldNowRequired   = "body_field_now_required"
	BodyFieldNowOptional   = "body_field_now_optional"
	BodyFieldTypeChanged   = "body_field_type_changed"
	BodyFieldNowNullable   = "body_field_now_nullable"
	BodyFieldNotNullable   = "body_field_not_nullable"
	BodyEnumRemoved        = "body_enum_value_removed"
	BodyEnumAdded          = "body_enum_value_added"

	ResponseAdded            = "response_added"
	ResponseRemoved          = "response_removed"
	ResponseMediaRemoved     = "response_media_removed"
	ResponseMediaAdded       = "response_media_added"
	ResponseFieldAdded       = "response_field_added"
	ResponseFieldRemoved     = "response_field_removed"
	ResponseFieldNowOptional = "response_field_now_optional"
	ResponseFieldNowRequired = "response_field_now_required"
	ResponseFieldTypeChanged = "response_field_type_changed"
	ResponseFieldNowNullable = "response_field_now_nullable"
	ResponseFieldNotNullable = "response_field_not_nullable"
	ResponseEnumAdded        = "response_enum_value_added"
	ResponseEnumRemoved      = "response_enum_value_removed"

	SecurityAdded   = "security_added"
	SecurityRemoved = "security_removed"
	SecurityChanged = "security_changed"
)

// Parts of an operation a change is in.
const (
	PartOperation = "operation"
	PartParam     = "param"
	PartBody      = "body"
	PartResponse  = "response"
	PartSecurity  = "security"
)

// Change is one thing that differs between two descriptions.
type Change struct {
	Kind      string
	Severity  string
	Operation string // "GET /pets/{id}" as the new description has it; for a removal, as the old one had it
	ID        string // the operationId, when there is one
	Part      string
	Name      string // the parameter ("query:limit"), the response status, the security way in
	Field     string // the body or response field path, "items[].price"
	From, To  string // what it was and is, where that is one value: a type, a required flag, a path
	Text      string // a sentence for a person

	payload any // what Apply needs to make the change: the object added, or the value
}

// Is says the change is of one of the kinds.
func (c Change) Is(kinds ...string) bool {
	for _, k := range kinds {
		if c.Kind == k {
			return true
		}
	}
	return false
}

// Counts of changes by severity.
func Counts(changes []Change) (breaking, safe, info int) {
	for _, c := range changes {
		switch c.Severity {
		case Breaking:
			breaking++
		case Safe:
			safe++
		default:
			info++
		}
	}
	return
}

// isSuccess says a status is a 2xx one ("200", "2XX").
func isSuccess(status string) bool { return strings.HasPrefix(status, "2") }

// Kinds lists every kind of change there is, so a test can say each one has a case.
func Kinds() []string {
	return []string{
		OperationAdded, OperationRemoved, OperationMoved, OperationDeprecated, OperationUndeprecated,
		ParamAddedRequired, ParamAddedOptional, ParamRemoved, ParamNowRequired, ParamNowOptional, ParamTypeChanged, ParamEnumRemoved, ParamEnumAdded,
		BodyAddedRequired, BodyAddedOptional, BodyRemoved, BodyNowRequired, BodyNowOptional, BodyMediaRemoved, BodyMediaAdded,
		BodyFieldAddedRequired, BodyFieldAddedOptional, BodyFieldRemoved, BodyFieldNowRequired, BodyFieldNowOptional, BodyFieldTypeChanged,
		BodyFieldNowNullable, BodyFieldNotNullable, BodyEnumRemoved, BodyEnumAdded,
		ResponseAdded, ResponseRemoved, ResponseMediaRemoved, ResponseMediaAdded, ResponseFieldAdded, ResponseFieldRemoved,
		ResponseFieldNowOptional, ResponseFieldNowRequired, ResponseFieldTypeChanged, ResponseFieldNowNullable, ResponseFieldNotNullable,
		ResponseEnumAdded, ResponseEnumRemoved,
		SecurityAdded, SecurityRemoved, SecurityChanged,
	}
}

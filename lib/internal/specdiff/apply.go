// SPDX-License-Identifier: Apache-2.0

package specdiff

import (
	"fmt"
	"slices"
	"strings"
)

// Apply makes the surface the changes lead to: the old surface and Diff(old, new) give new again. It is how the tests
// check that a diff says everything that differs, no more and no less. It never changes s; a change that does not fit
// (an operation that is not there) is an error, because the changes were not made from this surface.
func Apply(s Surface, changes []Change) (Surface, error) {
	out := Surface{Operations: make(map[string]Operation, len(s.Operations))}
	for k, op := range s.Operations {
		out.Operations[k] = cloneOperation(op)
	}
	for _, c := range changes {
		if err := applyOne(out, c); err != nil {
			return Surface{}, fmt.Errorf("%s: %w", c.Kind, err)
		}
	}
	return out, nil
}

func applyOne(s Surface, c Change) error {
	switch c.Kind {
	case OperationAdded:
		op, ok := c.payload.(Operation)
		if !ok {
			return fmt.Errorf("no operation to add for %s", c.Operation)
		}
		s.Operations[c.Operation] = cloneOperation(op)
		return nil
	case OperationRemoved:
		if _, ok := s.Operations[c.Operation]; !ok {
			return fmt.Errorf("%s is not there to remove", c.Operation)
		}
		delete(s.Operations, c.Operation)
		return nil
	case OperationMoved:
		op, ok := s.Operations[c.From]
		if !ok {
			return fmt.Errorf("%s is not there to move", c.From)
		}
		delete(s.Operations, c.From)
		method, path, _ := strings.Cut(c.To, " ")
		op.Method, op.Path = method, path
		s.Operations[c.To] = op
		return nil
	}
	op, ok := s.Operations[c.Operation]
	if !ok {
		return fmt.Errorf("%s is not there", c.Operation)
	}
	if err := applyToOperation(&op, c); err != nil {
		return err
	}
	s.Operations[c.Operation] = op
	return nil
}

func applyToOperation(op *Operation, c Change) error {
	switch c.Part {
	case PartOperation:
		op.Deprecated = c.Kind == OperationDeprecated
	case PartSecurity:
		op.Security = slices.Clone(sliceOf(c.payload))
	case PartParam:
		return applyParam(op, c)
	case PartBody:
		return applyBody(op, c)
	case PartResponse:
		return applyResponse(op, c)
	default:
		return fmt.Errorf("unknown part %q", c.Part)
	}
	return nil
}

func sliceOf(v any) []string {
	l, _ := v.([]string)
	return l
}

func applyParam(op *Operation, c Change) error {
	p, had := op.Params[c.Name]
	switch c.Kind {
	case ParamAddedRequired, ParamAddedOptional:
		added, ok := c.payload.(Param)
		if !ok {
			return fmt.Errorf("no parameter to add")
		}
		op.Params[c.Name] = added
		return nil
	case ParamRemoved:
		delete(op.Params, c.Name)
		return nil
	}
	if !had {
		return fmt.Errorf("parameter %s is not there", c.Name)
	}
	switch c.Kind {
	case ParamNowRequired:
		p.Required = true
	case ParamNowOptional:
		p.Required = false
	case ParamTypeChanged:
		p.Type = c.To
	case ParamEnumRemoved:
		p.Enum = without(p.Enum, c.From)
	case ParamEnumAdded:
		p.Enum = with(p.Enum, c.To)
	default:
		return fmt.Errorf("unknown kind")
	}
	op.Params[c.Name] = p
	return nil
}

func without(l []string, v string) []string {
	out := slices.DeleteFunc(slices.Clone(l), func(x string) bool { return x == v })
	if len(out) == 0 {
		return nil
	}
	return out
}

func with(l []string, v string) []string {
	if slices.Contains(l, v) {
		return l
	}
	out := append(slices.Clone(l), v)
	slices.Sort(out)
	return out
}

func applyBody(op *Operation, c Change) error {
	switch c.Kind {
	case BodyAddedRequired, BodyAddedOptional:
		b, ok := c.payload.(*Body)
		if !ok {
			return fmt.Errorf("no body to add")
		}
		op.Body = cloneBody(b)
		return nil
	case BodyRemoved:
		op.Body = nil
		return nil
	}
	if op.Body == nil {
		return fmt.Errorf("there is no body")
	}
	switch c.Kind {
	case BodyNowRequired:
		op.Body.Required = true
	case BodyNowOptional:
		op.Body.Required = false
	case BodyMediaRemoved:
		op.Body.Media = without(op.Body.Media, c.From)
	case BodyMediaAdded:
		op.Body.Media = with(op.Body.Media, c.To)
	default:
		return applyField(op.Body.Fields, c)
	}
	return nil
}

func applyResponse(op *Operation, c Change) error {
	switch c.Kind {
	case ResponseAdded:
		r, ok := c.payload.(Response)
		if !ok {
			return fmt.Errorf("no response to add")
		}
		op.Responses[c.Name] = cloneResponse(r)
		return nil
	case ResponseRemoved:
		delete(op.Responses, c.Name)
		return nil
	}
	status, _, _ := strings.Cut(c.Name, ":") // a media change is named "status:media"
	r, ok := op.Responses[status]
	if !ok {
		return fmt.Errorf("response %s is not there", status)
	}
	switch c.Kind {
	case ResponseMediaRemoved:
		r.Media = without(r.Media, c.From)
	case ResponseMediaAdded:
		r.Media = with(r.Media, c.To)
	default:
		if err := applyField(r.Fields, c); err != nil {
			return err
		}
	}
	op.Responses[status] = r
	return nil
}

func applyField(fields map[string]Field, c Change) error {
	switch c.Kind {
	case BodyFieldAddedRequired, BodyFieldAddedOptional, ResponseFieldAdded:
		sub, ok := c.payload.(map[string]Field)
		if !ok {
			return fmt.Errorf("no field to add")
		}
		for p, f := range sub {
			f.Enum = slices.Clone(f.Enum)
			fields[p] = f
		}
		return nil
	case BodyFieldRemoved, ResponseFieldRemoved:
		for p := range subtree(fields, c.Field) {
			delete(fields, p)
		}
		return nil
	}
	f, ok := fields[c.Field]
	if !ok {
		return fmt.Errorf("field %s is not there", c.Field)
	}
	switch c.Kind {
	case BodyFieldNowRequired, ResponseFieldNowRequired:
		f.Required = true
	case BodyFieldNowOptional, ResponseFieldNowOptional:
		f.Required = false
	case BodyFieldTypeChanged, ResponseFieldTypeChanged:
		f.Type = c.To
	case BodyFieldNowNullable, ResponseFieldNowNullable:
		f.Nullable = true
	case BodyFieldNotNullable, ResponseFieldNotNullable:
		f.Nullable = false
	case BodyEnumRemoved, ResponseEnumRemoved:
		f.Enum = without(f.Enum, c.From)
	case BodyEnumAdded, ResponseEnumAdded:
		f.Enum = with(f.Enum, c.To)
	default:
		return fmt.Errorf("unknown kind")
	}
	fields[c.Field] = f
	return nil
}

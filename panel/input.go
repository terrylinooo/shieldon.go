package panel

import (
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/terrylinooo/shieldon.go/internal/phpstr"
)

// maxBody is the largest request body read; the API's bodies are a few
// fields.
const maxBody = 1 << 20

// untrimmed are the inputs Laravel's TrimStrings leaves as they come: a
// password may start or end with a space.
var untrimmed = map[string]bool{"password": true, "password_confirmation": true, "current_password": true}

// readInput returns the request's input as Laravel's $request->all() reads
// it: the query, then the body (JSON, or a form) over it; strings trimmed
// but passwords (TrimStrings) and an empty string as no value
// (ConvertEmptyStringsToNull). A body that cannot be read or parsed is no
// input, so the validation says what is missing.
func readInput(r *http.Request) map[string]any {
	in := map[string]any{}
	for name, values := range r.URL.Query() {
		in[name] = values[len(values)-1]
	}
	data, _ := io.ReadAll(io.LimitReader(r.Body, maxBody))
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	switch {
	case strings.HasSuffix(media, "/json") || strings.HasSuffix(media, "+json"):
		var body map[string]any
		if json.Unmarshal(data, &body) == nil {
			for name, value := range body {
				in[name] = value
			}
		}
	case media == "application/x-www-form-urlencoded":
		form, _ := url.ParseQuery(string(data))
		for name, values := range form {
			in[name] = values[len(values)-1]
		}
	}
	for name, value := range in {
		s, ok := value.(string)
		if !ok {
			continue
		}
		if !untrimmed[name] {
			s = phpstr.Trim(s)
		}
		if s == "" {
			in[name] = nil
		} else {
			in[name] = s
		}
	}
	return in
}

// field is how one input is validated, as Laravel's rules for it: every
// input of this API is a string.
type field struct {
	name string
	// required, or requiredWithout another input.
	required        bool
	requiredWithout string
	// maxLength is in characters; 0 for none.
	maxLength int
	// confirmed: name + "_confirmation" must be the same.
	confirmed bool
}

// fieldErrors are a 422's errors, by input, in the order checked.
type fieldErrors struct {
	names    []string
	messages map[string][]string
}

func (e *fieldErrors) add(name, message string) {
	if e.messages == nil {
		e.messages = map[string][]string{}
	}
	if _, found := e.messages[name]; !found {
		e.names = append(e.names, name)
	}
	e.messages[name] = append(e.messages[name], message)
}

func (e *fieldErrors) empty() bool { return len(e.names) == 0 }

// label is an input's name as Laravel's messages say it.
func label(name string) string { return strings.ReplaceAll(name, "_", " ") }

// validate checks in against fields, in order, as Laravel's validator
// does (one message per input: the first rule it fails).
func validate(in map[string]any, fields ...field) *fieldErrors {
	errs := &fieldErrors{}
	for _, f := range fields {
		value := in[f.name]
		if value == nil {
			switch {
			case f.required:
				errs.add(f.name, fmt.Sprintf("The %s field is required.", label(f.name)))
			case f.requiredWithout != "" && in[f.requiredWithout] == nil:
				errs.add(f.name, fmt.Sprintf("The %s field is required when %s is not present.", label(f.name), label(f.requiredWithout)))
			}
			continue
		}
		s, ok := value.(string)
		switch {
		case !ok:
			errs.add(f.name, fmt.Sprintf("The %s field must be a string.", label(f.name)))
		case f.maxLength > 0 && utf8.RuneCountInString(s) > f.maxLength:
			errs.add(f.name, fmt.Sprintf("The %s field must not be greater than %d characters.", label(f.name), f.maxLength))
		case f.confirmed && in[f.name+"_confirmation"] != value:
			errs.add(f.name, fmt.Sprintf("The %s field confirmation does not match.", label(f.name)))
		}
	}
	return errs
}

// invalid is a 422 with errs, Laravel's ValidationException: the first
// message, with "(and N more errors)" when there are more.
func invalid(errs *fieldErrors) reply {
	first := errs.messages[errs.names[0]][0]
	more := -1
	for _, name := range errs.names {
		more += len(errs.messages[name])
	}
	message := first
	switch {
	case more == 1:
		message += " (and 1 more error)"
	case more > 1:
		message += fmt.Sprintf(" (and %d more errors)", more)
	}
	return jsonReply(http.StatusUnprocessableEntity, map[string]any{"message": message, "errors": errs.messages})
}

// invalidField is a 422 for one input.
func invalidField(name, message string) reply {
	errs := &fieldErrors{}
	errs.add(name, message)
	return invalid(errs)
}

// inputText returns the string input name, validated before.
func inputText(in map[string]any, name string) string {
	s, _ := in[name].(string)
	return s
}

package api

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/format"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/say"
)

// What went wrong, as a person and their agent read it (E-519).

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var apiErr *Error
	if !errors.As(err, &apiErr) {
		// Whoever asked may have gone meanwhile, by closing the page: no error.
		if gone := r.Context().Err(); gone == nil || !errors.Is(err, gone) {
			s.log().Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		}
		if apiErr = unexpected(err); errors.Is(err, keycloak.ErrAway) {
			apiErr = signInAway(err)
		} else if errors.Is(err, format.ErrHeld) {
			apiErr = updating()
		}
		if apiErr.Retry > 0 && r.Method != http.MethodGet {
			apiErr.Code = "" // it had begun, so it is not repeated blindly
		}
	}
	writeError(w, apiErr)
}

// unexpected is an error the API did not expect, as people read it
// (E-519): a fixed headline, what to do, and the Go error as the evidence.
func unexpected(err error) *Error {
	return &Error{
		Status: http.StatusInternalServerError,
		Msg:    "That did not work",
		Detail: "A part of the platform failed, not you. What was there before is still there.",
		Next:   []Step{{Text: "Try again in a minute."}, {Text: "If it stays like this, let the Ops agent look into it."}},
		Raw:    err.Error(),
	}
}

// Error is an API error with its HTTP status, in the shape every failure
// takes (E-519).
type Error struct {
	Status int
	// Code is stable and kebab-case; empty takes the status's (codeOf).
	Code string
	// Msg is the headline: what failed, with its subject, in one sentence.
	Msg string
	// Detail is the cause in plain words.
	Detail string
	// Next are the steps to take, the most likely first.
	Next []Step
	// Evidence is the API path of the record that holds the proof.
	Evidence string
	// Raw is the technical text: an upstream's answer, a Go error.
	Raw string
	// Retry is how long a refused caller waits (Retry-After); 0 for none.
	Retry time.Duration
	// SignedInFor is how long ago the person may have signed in for this, on
	// sign-in-again (max_age of RFC 9470).
	SignedInFor time.Duration
	// Ways are what makes room, on no-room (E-791).
	Ways []roomWay
}

// Step is a next step: text, and the operation that does it if one does.
type Step struct {
	Text string `json:"text" said:"platform"`
	// Operation is the OpenAPI operationId that does the step.
	Operation string `json:"operation,omitempty"`
	// Link is the page outside the cell where the person does the step, such
	// as their account at a provider (E-1138).
	Link string `json:"link,omitempty"`
	// People are who else can do it, by the names people have.
	People []string `json:"people,omitempty"`
}

// Error is all of it but the technical text, for whoever passes it on as
// one text.
func (e *Error) Error() string {
	if e.Detail == "" && len(e.Next) == 0 {
		return e.Msg
	}
	return failureText(e)
}

// errorf is a failure in one line, its parts in the order a person asks
// (E-730): "What happened | Why | What to do (operationId) | raw: technical
// text"; a step done outside the cell ends in its page instead,
// "(https://…)". Ids of tasks, deploys and the like, status codes and an upstream's
// words belong into raw. What only a program can cause may stay one sentence
// that names the field.
func errorf(status int, format string, args ...any) *Error {
	asked := strings.Split(format, " | ")
	return inParts(status, asked, strings.SplitN(fmt.Sprintf(format, args...), " | ", len(asked)))
}

// unfit is a value a person entered that does not fit. The check that
// refused it (such as cell.TargetRequest.Check) writes the parts itself, in
// the form errorf reads.
func unfit(err error) *Error {
	parts := strings.Split(err.Error(), " | ")
	return inParts(http.StatusBadRequest, parts, parts)
}

// unfitAs is unfit with a code of its own.
func unfitAs(code string, err error) *Error {
	e := unfit(err)
	e.Code = code
	return e
}

// notTaken is what the cluster refused to store, as its rules for the
// object say: they are written for whoever writes one, so they are the
// evidence.
func notTaken(err error) *Error {
	return errorf(http.StatusBadRequest, "This cannot be saved as it is | One of the entries does not fit. Nothing was changed. | Check what you entered and try again. | raw: %v", err)
}

// inParts reads the parts of a text; asked is each before its arguments
// went in.
func inParts(status int, asked, parts []string) *Error {
	e := &Error{Status: status, Msg: parts[0]}
	for i, p := range parts[1:] {
		if raw, ok := strings.CutPrefix(p, "raw: "); ok {
			e.Raw = raw
		} else if e.Detail == "" {
			if causeGiven.MatchString(asked[i+1]) {
				p = strings.ToUpper(p[:1]) + strings.ReplaceAll(p[1:], "..", ".")
			}
			e.Detail = p
		} else {
			e.Next = append(e.Next, stepOf(p))
		}
	}
	return e
}

// causeGiven is a cause whose first sentence is an argument: it may start
// small and bring its own full stop.
var causeGiven = regexp.MustCompile(`^%(\[\d\])?[sv]\.( |$)`)

var (
	stepOperation = regexp.MustCompile(` \(([a-z][A-Za-z]+)\)$`)
	stepLink      = regexp.MustCompile(` \((https://[^ ()]+)\)$`)
)

// stepOf reads a step that may end in the operation that does it, or in the
// page outside the cell where the person does.
func stepOf(text string) Step {
	if m := stepOperation.FindStringSubmatchIndex(text); m != nil {
		return Step{Text: strings.TrimSuffix(text[:m[0]], ".") + ".", Operation: text[m[2]:m[3]]}
	}
	if m := stepLink.FindStringSubmatchIndex(text); m != nil {
		return Step{Text: strings.TrimSuffix(text[:m[0]], ".") + ".", Link: text[m[2]:m[3]]}
	}
	return Step{Text: text}
}

// upstream is a request that a part of the cell or an outside service
// failed (E-519): the headline says which, the next step is to try again,
// and the part's own error is the evidence.
func upstream(status int, err error, format string, args ...any) *Error {
	return &Error{Status: status, Msg: fmt.Sprintf(format, args...), Raw: err.Error(),
		Next: []Step{{Text: "Try again in a minute."}, {Text: "If it stays like this, let the Ops agent look into it."}}}
}

// codeOf is the code of an error without one of its own: its status's.
func codeOf(e *Error) string {
	if e.Code != "" {
		return e.Code
	}
	switch e.Status {
	case http.StatusBadRequest:
		return "invalid"
	case http.StatusUnauthorized:
		return "signed-out"
	case http.StatusForbidden:
		return "forbidden"
	case http.StatusNotFound:
		return "not-found"
	case http.StatusConflict:
		return "conflict"
	case http.StatusRequestEntityTooLarge:
		return "too-large"
	case http.StatusTooManyRequests:
		return "rate-limited"
	case http.StatusBadGateway:
		return "upstream"
	case http.StatusServiceUnavailable:
		return "unavailable"
	case http.StatusGatewayTimeout:
		return "timeout"
	case http.StatusInternalServerError:
		return "internal"
	}
	return strings.ToLower(strings.ReplaceAll(http.StatusText(e.Status), " ", "-"))
}

// errorBody is an error as the API answers it (Error in openapi.yaml).
type errorBody struct {
	Error    string    `json:"error" said:"platform"`
	Code     string    `json:"code"`
	Detail   string    `json:"detail,omitempty" said:"platform"`
	Next     []Step    `json:"next,omitempty"`
	Evidence string    `json:"evidence,omitempty"`
	Raw      string    `json:"raw,omitempty"`
	Ways     []roomWay `json:"ways,omitempty"`
}

func writeError(w http.ResponseWriter, e *Error) {
	if e.Retry > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(e.Retry.Seconds()))))
	}
	if e.SignedInFor > 0 {
		w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer error="insufficient_user_authentication", max_age="%.0f"`, e.SignedInFor.Seconds()))
	}
	b := errorBody{Error: e.Msg, Code: codeOf(e), Detail: e.Detail, Next: e.Next, Evidence: e.Evidence, Raw: e.Raw, Ways: e.Ways}
	lang := saysIn(w)
	in := saidIn(w, b.wholly(lang))
	if in == "" && !say.Knows(lang, b.Error) {
		lang = "" // as with a letter: what happened decides for all of it
	}
	encode(w, e.Status, say.Answer(lang, b))
}

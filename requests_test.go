package bannerify

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// testdata/requests.json holds the requests that every SDK must send, made from
// the OpenAPI spec. generatedCalls, in client_gen_test.go, calls the methods.

type requestCases struct {
	APIKey             string        `json:"apiKey"`
	ModificationFields []string      `json:"modificationFields"`
	Cases              []requestCase `json:"cases"`
}

type requestCase struct {
	OperationID string                     `json:"operationId"`
	Name        string                     `json:"name"`
	Arguments   map[string]json.RawMessage `json:"arguments"`
	Options     map[string]json.RawMessage `json:"options"`
	Request     struct {
		Method   string            `json:"method"`
		Path     string            `json:"path"`
		Query    map[string]string `json:"query"`
		Body     map[string]any    `json:"body"`
		Defaults map[string]any    `json:"defaults"`
	} `json:"request"`
	Response struct {
		Status      int             `json:"status"`
		ContentType string          `json:"contentType"`
		Body        json.RawMessage `json:"body"`
	} `json:"response"`
}

// requestArguments are the values of a case, by their name in the API.
type requestArguments struct {
	arguments, options map[string]json.RawMessage
}

func fromJSON[T any](raw []byte) T {
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		panic(err)
	}
	return value
}

// argument is a value that a method takes as a positional argument.
func argument[T any](args requestArguments, name string) T {
	if raw, ok := args.arguments[name]; ok {
		return fromJSON[T](raw)
	}
	if raw, ok := args.options[name]; ok {
		return fromJSON[T](raw)
	}
	var zero T
	return zero
}

// optionsOf is the options struct of a method, nil when the case leaves all out.
func optionsOf[T any](args requestArguments) *T {
	if len(args.options) == 0 {
		return nil
	}
	raw, err := json.Marshal(args.options)
	if err != nil {
		panic(err)
	}
	options := fromJSON[T](raw)
	return &options
}

func responseError(response *Response) error {
	if response.Error != nil {
		return response.Error
	}
	return nil
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func loadRequestCases(t *testing.T) requestCases {
	t.Helper()
	raw, err := os.ReadFile("testdata/requests.json")
	if err != nil {
		t.Fatal(err)
	}
	return fromJSON[requestCases](raw)
}

func TestRequests(t *testing.T) {
	data := loadRequestCases(t)

	for _, testCase := range data.Cases {
		t.Run(testCase.OperationID+"/"+testCase.Name, func(t *testing.T) {
			call, ok := generatedCalls[testCase.OperationID]
			if !ok {
				t.Fatalf("no method for the operation %s", testCase.OperationID)
			}

			sent := 0
			transport := roundTripper(func(req *http.Request) (*http.Response, error) {
				sent++
				checkRequest(t, req, testCase)
				body := []byte(testCase.Response.Body)
				if testCase.Response.ContentType != "application/json" {
					body = []byte("file")
				}
				return &http.Response{
					StatusCode: testCase.Response.Status,
					Header:     http.Header{"Content-Type": {testCase.Response.ContentType}},
					Body:       io.NopCloser(strings.NewReader(string(body))),
				}, nil
			})

			client := NewClient(data.APIKey, WithBaseURL("https://api.test/v1"), WithHTTPClient(&http.Client{Transport: transport}))
			args := requestArguments{testCase.Arguments, testCase.Options}
			if err := call(context.Background(), client, args); err != nil {
				t.Fatal(err)
			}
			if sent != 1 {
				t.Fatalf("sent %d requests", sent)
			}
		})
	}
}

func checkRequest(t *testing.T, req *http.Request, testCase requestCase) {
	t.Helper()
	want := testCase.Request

	if req.Method != want.Method || req.URL.EscapedPath() != want.Path {
		t.Errorf("request = %s %s, want %s %s", req.Method, req.URL.EscapedPath(), want.Method, want.Path)
	}

	query := map[string]string{}
	for key, values := range req.URL.Query() {
		query[key] = strings.Join(values, ",")
	}
	if !reflect.DeepEqual(query, want.Query) {
		t.Errorf("query = %v, want %v", query, want.Query)
	}

	var body map[string]any
	if req.Body != nil {
		raw, err := io.ReadAll(req.Body)
		if err != nil {
			t.Fatal(err)
		}
		body = fromJSON[map[string]any](raw)
	}
	for key, value := range body {
		if _, given := want.Body[key]; given {
			continue
		}
		if fallback, ok := want.Defaults[key]; ok && reflect.DeepEqual(value, fallback) {
			delete(body, key)
		}
	}
	if !reflect.DeepEqual(body, want.Body) {
		t.Errorf("body = %v, want %v", body, want.Body)
	}
}

func TestModificationFields(t *testing.T) {
	var fields, unsent []string
	modification := reflect.TypeFor[Modification]()
	for i := range modification.NumField() {
		field := modification.Field(i)
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name == "-" {
			unsent = append(unsent, field.Name)
			continue
		}
		fields = append(fields, name)
	}

	want := slices.Clone(loadRequestCases(t).ModificationFields)
	slices.Sort(want)
	slices.Sort(fields)
	if !slices.Equal(fields, want) {
		t.Errorf("Modification has the fields %v, want %v", fields, want)
	}
	// TableColumns is the second form of columns: see modification.go.
	if !slices.Equal(unsent, []string{"TableColumns"}) {
		t.Errorf("Modification has the second forms %v, want TableColumns", unsent)
	}
}

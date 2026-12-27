package bannerify

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
)

type signedURLVectors struct {
	APIKey  string `json:"apiKey"`
	BaseURL string `json:"baseUrl"`
	Encoded []struct {
		Input   string `json:"input"`
		Encoded string `json:"encoded"`
	} `json:"encoded"`
	Golden []struct {
		Name          string `json:"name"`
		TemplateID    string `json:"templateId"`
		Format        string `json:"format"`
		Quality       *int   `json:"quality"`
		Frame         *int   `json:"frame"`
		NoCache       bool   `json:"nocache"`
		Modifications []struct {
			Name string `json:"name"`
			Text string `json:"text"`
		} `json:"modifications"`
		URL string `json:"url"`
	} `json:"golden"`
	VideoGolden []struct {
		Name          string `json:"name"`
		TemplateID    string `json:"templateId"`
		Format        string `json:"format"`
		NoCache       bool   `json:"nocache"`
		Modifications []struct {
			Name string `json:"name"`
			Text string `json:"text"`
		} `json:"modifications"`
		URL string `json:"url"`
	} `json:"videoGolden"`
}

// The vectors come from the JavaScript URLSearchParams, which the server uses to
// verify a signed URL.
func loadVectors(t *testing.T) signedURLVectors {
	t.Helper()

	raw, err := os.ReadFile("testdata/signed-url-vectors.json")
	if err != nil {
		t.Fatal(err)
	}

	var vectors signedURLVectors
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatal(err)
	}

	return vectors
}

func queryPair(rawURL, key string) string {
	query := rawURL[strings.Index(rawURL, "?")+1:]
	for _, pair := range strings.Split(query, "&") {
		if strings.HasPrefix(pair, key+"=") {
			return pair
		}
	}

	return ""
}

func TestEncodeFormMatchesURLSearchParams(t *testing.T) {
	for _, vector := range loadVectors(t).Encoded {
		if got := encodeForm(vector.Input); got != vector.Encoded {
			t.Errorf("encodeForm(%q) = %q, want %q", vector.Input, got, vector.Encoded)
		}
	}
}

func TestGenerateImageSignedURLEncodesValuesLikeURLSearchParams(t *testing.T) {
	vectors := loadVectors(t)
	client := NewClient(vectors.APIKey, WithBaseURL(vectors.BaseURL))

	for _, vector := range vectors.Encoded {
		signedURL, err := client.GenerateImageSignedURL(vector.Input, nil)
		if err != nil {
			t.Fatal(err)
		}

		if got, want := queryPair(signedURL, "templateId"), "templateId="+vector.Encoded; got != want {
			t.Errorf("templateId for %q = %q, want %q", vector.Input, got, want)
		}
	}
}

func TestGenerateImageSignedURLMatchesGoldenURLs(t *testing.T) {
	vectors := loadVectors(t)
	client := NewClient(vectors.APIKey, WithBaseURL(vectors.BaseURL))

	for _, golden := range vectors.Golden {
		opts := &ImageSignedURLOptions{
			Format:  golden.Format,
			Quality: golden.Quality,
			Frame:   golden.Frame,
			NoCache: golden.NoCache,
		}
		for _, modification := range golden.Modifications {
			text := modification.Text
			opts.Modifications = append(opts.Modifications, Modification{Name: modification.Name, Text: &text})
		}

		got, err := client.GenerateImageSignedURL(golden.TemplateID, opts)
		if err != nil {
			t.Fatal(err)
		}

		if got != golden.URL {
			t.Errorf("%s:\n got  %s\n want %s", golden.Name, got, golden.URL)
		}
	}
}

func TestGenerateVideoSignedURLMatchesGoldenURLs(t *testing.T) {
	vectors := loadVectors(t)
	client := NewClient(vectors.APIKey, WithBaseURL(vectors.BaseURL))

	for _, golden := range vectors.VideoGolden {
		opts := &VideoSignedURLOptions{Format: golden.Format, NoCache: golden.NoCache}
		for _, modification := range golden.Modifications {
			text := modification.Text
			opts.Modifications = append(opts.Modifications, Modification{Name: modification.Name, Text: &text})
		}

		got, err := client.GenerateVideoSignedURL(golden.TemplateID, opts)
		if err != nil {
			t.Fatal(err)
		}

		if got != golden.URL {
			t.Errorf("%s:\n got  %s\n want %s", golden.Name, got, golden.URL)
		}
	}
}

func TestGenerateVideoSignedURLRejectsAnUnsupportedFormat(t *testing.T) {
	client := NewClient("test-key")
	if _, err := client.GenerateVideoSignedURL("tpl_x", &VideoSignedURLOptions{Format: "gif"}); err == nil {
		t.Fatal("expected an error")
	}
}

func TestGenerateImageSignedURLSignsTheSortedQuery(t *testing.T) {
	client := NewClient("test-key", WithBaseURL("https://api.example.test/v1"))
	text := "A*B~C"

	signedURL, err := client.GenerateImageSignedURL("tpl_x", &ImageSignedURLOptions{
		Format:        "jpeg",
		Modifications: []Modification{{Name: "title", Text: &text}},
	})
	if err != nil {
		t.Fatal(err)
	}

	query := strings.SplitN(signedURL, "?", 2)[1]
	pairs := strings.Split(query, "&")
	last := len(pairs) - 1
	if !strings.HasPrefix(pairs[last], "sign=") {
		t.Fatalf("sign is not the last parameter: %s", query)
	}

	signed := pairs[:last]
	if !sort.StringsAreSorted(signed) {
		t.Errorf("parameters are not sorted by name: %v", signed)
	}

	mac := hmac.New(sha256.New, []byte("test-key"))
	mac.Write([]byte(strings.Join(signed, "&")))
	if want := hex.EncodeToString(mac.Sum(nil)); pairs[last] != "sign="+want {
		t.Errorf("sign = %s, want sign=%s", pairs[last], want)
	}
}

func TestGenerateImageSignedURLRejectsAnUnsupportedFormat(t *testing.T) {
	client := NewClient("test-key")

	if _, err := client.GenerateImageSignedURL("tpl_x", &ImageSignedURLOptions{Format: "gif"}); err == nil {
		t.Fatal("expected an error for the gif format")
	}
}

func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	return NewClient("test-key", WithBaseURL(server.URL))
}

func TestCreateImageSendsNoThumbnail(t *testing.T) {
	var body map[string]interface{}
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/templates/createImage" {
			t.Errorf("path = %s", r.URL.Path)
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		_, _ = w.Write([]byte("image"))
	})

	response := client.CreateImage(context.Background(), "tpl_x", &CreateImageOptions{Format: "webp"})

	if response.Error != nil {
		t.Fatalf("unexpected error: %v", response.Error)
	}
	if string(response.Result) != "image" {
		t.Errorf("result = %q", response.Result)
	}

	keys := make([]string, 0, len(body))
	for key := range body {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	if got := strings.Join(keys, ","); got != "apiKey,format,templateId" {
		t.Errorf("request fields = %s", got)
	}
}

func TestCreateImageReturnsTheWarnings(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Bannerify-Warnings", `[{"code":"LAYER_NOT_FOUND","name":"Ti\u00eau","message":"No layer"}]`)
		_, _ = w.Write([]byte("image"))
	})

	response := client.CreateImage(context.Background(), "tpl_x", nil)

	want := []ModificationWarning{{Code: "LAYER_NOT_FOUND", Name: "Tiêu", Message: "No layer"}}
	if response.Error != nil || !reflect.DeepEqual(response.Warnings, want) {
		t.Errorf("response = %+v", response)
	}
}

const badRequestBody = `{"error":{"code":"BAD_REQUEST","message":"Invalid api key","docs":"https://bannerify.co/docs/api-reference/errors/code/BAD_REQUEST","requestId":"req:abc123"}}`

func TestRequestsReturnTheAPIError(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(badRequestBody))
	})

	responses := map[string]*Response{
		"CreateImage": client.CreateImage(context.Background(), "tpl_x", nil),
		"CreatePDF":   client.CreatePDF(context.Background(), "tpl_x", nil),
	}

	for name, response := range responses {
		if response.Error == nil {
			t.Fatalf("%s: expected an error", name)
		}

		want := ErrorResponse{
			Code:      "BAD_REQUEST",
			Message:   "Invalid api key",
			Docs:      "https://bannerify.co/docs/api-reference/errors/code/BAD_REQUEST",
			RequestID: "req:abc123",
		}
		if *response.Error != want {
			t.Errorf("%s: error = %+v, want %+v", name, *response.Error, want)
		}

		var asError error = response.Error
		var apiError *ErrorResponse
		if !errors.As(asError, &apiError) || apiError.Code != "BAD_REQUEST" {
			t.Errorf("%s: errors.As did not find the API error", name)
		}
		if got := asError.Error(); got != "BAD_REQUEST: Invalid api key (request req:abc123)" {
			t.Errorf("%s: Error() = %q", name, got)
		}
	}
}

func TestRequestsReturnHTTPErrorWhenTheBodyIsNotAnAPIError(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("Bad Gateway"))
	})

	response := client.CreatePDF(context.Background(), "tpl_x", nil)

	if response.Error == nil {
		t.Fatal("expected an error")
	}
	if response.Error.Code != "HTTP_ERROR" || response.Error.Message != "HTTP 502: Bad Gateway" {
		t.Errorf("error = %+v", *response.Error)
	}
}

func TestCreateImageRejectsAnUnsupportedFormatWithoutARequest(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("the client sent a request")
	})

	response := client.CreateImage(context.Background(), "tpl_x", &CreateImageOptions{Format: "gif"})

	if response.Error == nil || response.Error.Code != "INVALID_FORMAT" {
		t.Errorf("error = %+v", response.Error)
	}
}

func sseBody(events ...string) string {
	var body strings.Builder
	for _, event := range events {
		body.WriteString("data: " + event + "\n\n")
	}
	return body.String()
}

const doneEvent = `{"type":"done","url":"https://images.bannerify.co/files/a.mp4"}`

func TestRenderVideoStreamsTheEventsOfTheRender(t *testing.T) {
	var body map[string]interface{}
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/templates/renderVideo" || r.URL.Query().Get("stream") != "true" {
			t.Errorf("url = %s", r.URL)
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte(sseBody(
			`{"type":"queued","ahead":1}`,
			`{"type":"progress","frame":30,"totalFrames":60,"progress":0.5}`,
			doneEvent,
		)))
	})

	title := "Hi"
	var events []RenderVideoEvent
	for event := range client.RenderVideo(context.Background(), "tpl_x", []Modification{{Name: "Title", Text: &title}}) {
		events = append(events, event)
	}

	want := []RenderVideoEvent{
		{Type: "queued", Ahead: 1},
		{Type: "progress", Frame: 30, TotalFrames: 60, Progress: 0.5},
		{Type: "done", URL: "https://images.bannerify.co/files/a.mp4"},
	}
	if len(events) != len(want) {
		t.Fatalf("events = %+v", events)
	}
	for i := range want {
		if !reflect.DeepEqual(events[i], want[i]) {
			t.Errorf("event %d = %+v, want %+v", i, events[i], want[i])
		}
	}
	modifications, _ := json.Marshal(body["modifications"])
	if body["templateId"] != "tpl_x" || string(modifications) != `[{"name":"Title","text":"Hi"}]` {
		t.Errorf("body = %v", body)
	}
}

func TestRenderVideoTurnsARefusedRequestIntoOneErrorEvent(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusPreconditionFailed)
		_, _ = w.Write([]byte(`{"error":{"code":"PRECONDITION_FAILED","message":"Video rendering is not available yet.","docs":"","requestId":"req_1"}}`))
	})

	var events []RenderVideoEvent
	for event := range client.RenderVideo(context.Background(), "tpl_x", nil) {
		events = append(events, event)
	}

	if len(events) != 1 || events[0].Type != "error" || events[0].Error.Code != "PRECONDITION_FAILED" || events[0].Error.RequestID != "req_1" {
		t.Errorf("events = %+v", events)
	}
}

func TestRenderVideoReadsTheSameVideoAgainByItsIDWhenTheStreamDrops(t *testing.T) {
	var requests []string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.Path)
		if r.Method == http.MethodPost {
			_, _ = w.Write([]byte(sseBody(`{"type":"created","id":"vid_1"}`, `{"type":"queued","ahead":0}`)))
			w.(http.Flusher).Flush()
			// Drop the connection like a lost network.
			panic(http.ErrAbortHandler)
		}
		if r.URL.Query().Get("stream") != "true" || r.URL.Query().Get("apiKey") != "test-key" {
			t.Errorf("url = %s", r.URL)
		}
		_, _ = w.Write([]byte(sseBody(`{"type":"progress","frame":60,"totalFrames":60,"progress":1}`, doneEvent)))
	})

	var types []string
	for event := range client.RenderVideo(context.Background(), "tpl_x", nil) {
		types = append(types, event.Type)
	}

	if strings.Join(types, ",") != "created,queued,progress,done" {
		t.Errorf("events = %v", types)
	}
	if strings.Join(requests, ",") != "POST /templates/renderVideo,GET /videos/vid_1" {
		t.Errorf("requests = %v", requests)
	}
}

func TestRenderVideoDoesNotSendTheRenderAgainWhenItFailsBeforeTheVideoHasAnID(t *testing.T) {
	requests := 0
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"code":"INTERNAL_SERVER_ERROR","message":"Refused.","docs":"","requestId":"r"}}`))
	})

	var events []RenderVideoEvent
	for event := range client.RenderVideo(context.Background(), "tpl_x", nil) {
		events = append(events, event)
	}

	if len(events) != 1 || events[0].Type != "error" || events[0].Error.Code != "INTERNAL_SERVER_ERROR" {
		t.Errorf("events = %+v", events)
	}
	if requests != 1 {
		t.Errorf("requests = %d", requests)
	}
}

func TestGetVideoReturnsTheStatusAndTheURLOfAVideo(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/videos/vid_1" || r.URL.Query().Get("apiKey") != "test-key" {
			t.Errorf("url = %s", r.URL)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"vid_1","status":"done","url":"https://images.bannerify.co/files/a.mp4"}`))
	})

	video, err := client.GetVideo(context.Background(), "vid_1")
	if err != nil || *video != (Video{ID: "vid_1", Status: "done", URL: "https://images.bannerify.co/files/a.mp4"}) {
		t.Errorf("video = %+v, err = %v", video, err)
	}
}

func TestGetVideoReturnsTheAPIError(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":"NOT_FOUND","message":"Video not found","docs":"","requestId":"req_3"}}`))
	})

	_, err := client.GetVideo(context.Background(), "vid_x")
	var apiError *ErrorResponse
	if !errors.As(err, &apiError) || apiError.Code != "NOT_FOUND" {
		t.Errorf("err = %v", err)
	}
}

func TestCreateVideoReturnsTheIDOfTheVideoAtOnce(t *testing.T) {
	requests := 0
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Method != http.MethodPost || r.URL.Path != "/templates/renderVideo" || r.URL.Query().Get("wait") != "false" {
			t.Errorf("request = %s %s", r.Method, r.URL)
		}
		var body struct {
			TemplateID    string         `json:"templateId"`
			Modifications []Modification `json:"modifications"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.TemplateID != "tpl_x" || len(body.Modifications) != 1 {
			t.Errorf("body = %+v, err = %v", body, err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"id":"vid_1","status":"queued"}`))
	})

	text := "Hi"
	created, err := client.CreateVideo(context.Background(), "tpl_x", []Modification{{Name: "title", Text: &text}})
	if err != nil || !reflect.DeepEqual(*created, CreatedVideo{ID: "vid_1", Status: "queued"}) {
		t.Errorf("created = %+v, err = %v", created, err)
	}
	if requests != 1 {
		t.Errorf("requests = %d", requests)
	}
}

func TestRenderAndWaitVideoReturnsTheURLOrTheError(t *testing.T) {
	waited := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(sseBody(`{"type":"queued","ahead":0}`, doneEvent)))
	})
	url, err := waited.RenderAndWaitVideo(context.Background(), "tpl_x", nil)
	if err != nil || url != "https://images.bannerify.co/files/a.mp4" {
		t.Errorf("url = %q, err = %v", url, err)
	}

	failed := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(sseBody(`{"type":"error","error":{"code":"INTERNAL_SERVER_ERROR","message":"Could not download a clip.","requestId":"req_2"}}`)))
	})
	_, err = failed.RenderAndWaitVideo(context.Background(), "tpl_x", nil)
	var apiError *ErrorResponse
	if !errors.As(err, &apiError) || apiError.Message != "Could not download a clip." {
		t.Errorf("err = %v", err)
	}
}

// recorded is what the server got from one call.
type recorded struct {
	method, path, query, body string
}

func recordingClient(t *testing.T, got *recorded, answer string) *Client {
	t.Helper()

	return newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		*got = recorded{r.Method, r.URL.EscapedPath(), r.URL.RawQuery, string(raw)}
		_, _ = w.Write([]byte(answer))
	})
}

func ptr[T any](value T) *T { return &value }

func TestCreateStoredImageSendsEveryOptionWithItsWireName(t *testing.T) {
	var got recorded
	client := recordingClient(t, &got, `{"url":"https://images.bannerify.co/files/a.png"}`)

	stored, err := client.CreateStoredImage(context.Background(), "tpl_x", &CreateStoredImageOptions{
		Format:  "webp",
		Quality: ptr(80),
		S3Config: &S3Config{
			EndPoint:  "s3.example.test",
			Port:      ptr(9000.0),
			UseSSL:    ptr(false),
			Region:    "auto",
			Bucket:    "b",
			PathStyle: ptr(false),
			AccessKey: "a",
			SecretKey: "s",
			CustomURL: "https://cdn.example.test/{key}",
		},
		Modifications: []Modification{{Name: "title", Visible: ptr(false)}},
	})

	if err != nil || stored.URL != "https://images.bannerify.co/files/a.png" {
		t.Fatalf("stored = %+v, err = %v", stored, err)
	}
	want := `{"apiKey":"test-key","format":"webp","modifications":[{"name":"title","visible":false}],"quality":80,` +
		`"s3Config":{"endPoint":"s3.example.test","port":9000,"useSSL":false,"region":"auto","bucket":"b",` +
		`"pathStyle":false,"accessKey":"a","secretKey":"s","customUrl":"https://cdn.example.test/{key}"},"templateId":"tpl_x"}`
	if got != (recorded{"POST", "/templates/createStoredImage", "", want}) {
		t.Errorf("request = %+v", got)
	}
}

func TestCreatePDFAndCreateStoredPDFSendOnlyWhatIsSet(t *testing.T) {
	var got recorded
	client := recordingClient(t, &got, `{"url":"https://images.bannerify.co/files/a.pdf"}`)
	body := `{"apiKey":"test-key","templateId":"tpl_x"}`

	if response := client.CreatePDF(context.Background(), "tpl_x", nil); response.Error != nil {
		t.Fatal(response.Error)
	}
	if got != (recorded{"POST", "/templates/createPdf", "", body}) {
		t.Errorf("request = %+v", got)
	}

	stored, err := client.CreateStoredPDF(context.Background(), "tpl_x", nil)
	if err != nil || stored.URL != "https://images.bannerify.co/files/a.pdf" {
		t.Errorf("stored = %+v, err = %v", stored, err)
	}
	if got != (recorded{"POST", "/templates/createStoredPdf", "", body}) {
		t.Errorf("request = %+v", got)
	}
}

func TestGetInfoAndGetTemplateReadTheAnswer(t *testing.T) {
	var got recorded
	client := recordingClient(t, &got, `{"id":"tpl_x","name":"Card","createdAt":"2026-01-01T00:00:00Z","layers":[{"id":"l","name":"Title","type":"text","fields":["text","visible"],"value":"Hello","isField":true}]}`)

	info, err := client.GetInfo(context.Background())
	if err != nil || info.Name != "Card" || info.CreatedAt != "2026-01-01T00:00:00Z" {
		t.Errorf("info = %+v, err = %v", info, err)
	}
	if got != (recorded{"GET", "/info", "apiKey=test-key", ""}) {
		t.Errorf("request = %+v", got)
	}

	template, err := client.GetTemplate(context.Background(), "a/b")
	if err != nil || len(template.Layers) != 1 || template.Layers[0].Fields[0] != "text" || template.Layers[0].Value != "Hello" || !template.Layers[0].IsField {
		t.Errorf("template = %+v, err = %v", template, err)
	}
	if got != (recorded{"GET", "/templates/a%2Fb", "apiKey=test-key", ""}) {
		t.Errorf("request = %+v", got)
	}
}

func TestListTemplatesSendsItsOptionsInTheQuery(t *testing.T) {
	var got recorded
	client := recordingClient(t, &got, `[{"id":"tpl_x","name":"Card"}]`)

	templates, err := client.ListTemplates(context.Background(), &ListTemplatesOptions{IncludeLayers: ptr(true), EmbedUserID: "user 1"})
	if err != nil || len(templates) != 1 {
		t.Errorf("templates = %+v, err = %v", templates, err)
	}
	if got != (recorded{"GET", "/templates", "apiKey=test-key&embedUserId=user+1&includeLayers=true", ""}) {
		t.Errorf("request = %+v", got)
	}
}

func TestMethodsWithAJSONAnswerReturnTheAPIError(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(badRequestBody))
	})
	ctx := context.Background()

	_, infoErr := client.GetInfo(ctx)
	_, listErr := client.ListTemplates(ctx, nil)
	_, storedErr := client.CreateStoredImage(ctx, "tpl_x", nil)
	_, formatErr := client.CreateStoredImage(ctx, "tpl_x", &CreateStoredImageOptions{Format: "gif"})

	for want, errs := range map[string][]error{
		"BAD_REQUEST":    {infoErr, listErr, storedErr},
		"INVALID_FORMAT": {formatErr},
	} {
		for _, err := range errs {
			var apiError *ErrorResponse
			if !errors.As(err, &apiError) || apiError.Code != want {
				t.Errorf("err = %v, want %s", err, want)
			}
		}
	}
}

func TestModificationSendsTableColumnsAsColumns(t *testing.T) {
	for want, modification := range map[string]Modification{
		`{"name":"t","columns":["Item"]}`: {Name: "t", Columns: &[]string{"Item"}},
		`{"name":"t","columns":[{"key":"qty","header":"Qty","align":"right","width":80}]}`: {
			Name:         "t",
			TableColumns: []TableColumn{{Key: "qty", Header: "Qty", Align: "right", Width: 80}},
		},
	} {
		got, err := json.Marshal(modification)
		if err != nil || string(got) != want {
			t.Errorf("json = %s, err = %v, want %s", got, err, want)
		}
	}
}

func TestGenerateImageSignedURLSendsTheQuality(t *testing.T) {
	signedURL, err := NewClient("test-key").GenerateImageSignedURL("tpl_x", &ImageSignedURLOptions{Quality: ptr(80)})
	if err != nil || queryPair(signedURL, "quality") != "quality=80" {
		t.Errorf("url = %s, err = %v", signedURL, err)
	}
}

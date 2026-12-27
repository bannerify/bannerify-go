# Bannerify Go SDK

Official Go SDK for [Bannerify](https://bannerify.co) - Generate images and PDFs at scale via API.

[![Go Reference](https://pkg.go.dev/badge/github.com/bannerify/bannerify-go.svg)](https://pkg.go.dev/github.com/bannerify/bannerify-go)
[![Go Report Card](https://goreportcard.com/badge/github.com/bannerify/bannerify-go)](https://goreportcard.com/report/github.com/bannerify/bannerify-go)

## Installation

```bash
go get github.com/bannerify/bannerify-go
```

## Quick Start

```go
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/bannerify/bannerify-go"
)

func ptr[T any](value T) *T { return &value }

func main() {
	client := bannerify.NewClient("your-api-key")

	result := client.CreateImage(context.Background(), "tpl_xxxxxxxxx", &bannerify.CreateImageOptions{
		Modifications: []bannerify.Modification{
			{Name: "title", Text: ptr("Hello World")},
			{Name: "subtitle", Text: ptr("From Go SDK")},
		},
	})

	if result.Error != nil {
		fmt.Printf("Error: %s\n", result.Error.Message)
		return
	}

	if err := os.WriteFile("output.png", result.Result, 0644); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Image created successfully!")
}
```

Every `Modification` field except `Name` and `Value` is a pointer, so the examples below build them with the `ptr` helper from this program.

`Value` sets the main value of a layer, whatever its type: `{Name: "photo", Value: "https://example.com/photo.png"}`.

`result.Warnings` has what the render did not use of the modifications, for example a layer name that the template does not have.

## Features

- 🚀 Simple, idiomatic Go API
- 🔒 Type-safe with full type definitions
- ⚡ Efficient with minimal dependencies
- 🎯 Result/Error pattern for explicit error handling
- 📝 Comprehensive documentation
- ✅ Well-tested

## Usage

### Creating Images

```go
// Generate PNG
png := client.CreateImage(ctx, "tpl_xxxxxxxxx", &bannerify.CreateImageOptions{
	Modifications: []bannerify.Modification{
		{Name: "title", Text: ptr("My Title")},
		{Name: "image", Src: ptr("https://example.com/image.jpg")},
	},
})

// Generate WebP
webp := client.CreateImage(ctx, "tpl_xxxxxxxxx", &bannerify.CreateImageOptions{
	Format: "webp",
	Modifications: []bannerify.Modification{
		{Name: "title", Text: ptr("My Title")},
	},
})

if png.Error == nil && webp.Error == nil {
	os.WriteFile("image.png", png.Result, 0644)
	os.WriteFile("image.webp", webp.Result, 0644)
}
```

### Creating PDFs

```go
result := client.CreatePDF(ctx, "tpl_xxxxxxxxx", []bannerify.Modification{
	{Name: "title", Text: ptr("Invoice #123")},
})

if result.Error == nil {
	os.WriteFile("invoice.pdf", result.Result, 0644)
}
```

### Storing Files

`CreateStoredImage` and `CreateStoredPDF` save the file and return its public URL. The error is an `*ErrorResponse`.

```go
stored, err := client.CreateStoredImage(ctx, "tpl_xxxxxxxxx", &bannerify.CreateStoredImageOptions{
	Format:  "jpeg",
	Quality: ptr(80),
})
if err == nil {
	fmt.Println(stored.URL)
}

// Save to your own S3-compatible bucket (Scale and Enterprise plans)
pdf, err := client.CreateStoredPDF(ctx, "tpl_xxxxxxxxx", &bannerify.CreateStoredPDFOptions{
	S3Config: &bannerify.S3Config{
		EndPoint:  "s3.amazonaws.com",
		Region:    "us-east-1",
		Bucket:    "my-bucket",
		AccessKey: os.Getenv("S3_ACCESS_KEY"),
		SecretKey: os.Getenv("S3_SECRET_KEY"),
	},
})
```

### Templates and Workspace

```go
info, err := client.GetInfo(ctx) // info.ID, info.Name: a check that the key works

templates, err := client.ListTemplates(ctx, &bannerify.ListTemplatesOptions{IncludeLayers: ptr(true)})

template, err := client.GetTemplate(ctx, "tpl_xxxxxxxxx")
if err == nil {
	for _, layer := range template.Layers {
		fmt.Println(layer.Name, layer.Type) // the Name of a Modification
	}
}
```

### Table Columns

`Columns` takes column names. `TableColumns` takes a header, alignment, and width for each column, and is sent instead when set.

```go
table := bannerify.Modification{
	Name: "items",
	TableColumns: []bannerify.TableColumn{
		{Key: "item", Header: "Item"},
		{Key: "total", Header: "Total", Align: "right", Width: 120},
	},
	Rows: &[]any{map[string]any{"item": "Seat", "total": "$9"}},
}
```

### Generating Signed URLs

```go
signedURL, err := client.GenerateImageSignedURL("tpl_xxxxxxxxx", &bannerify.ImageSignedURLOptions{
	Modifications: []bannerify.Modification{
		{Name: "title", Text: ptr("Dynamic Title")},
	},
	Format: "png",
})

if err == nil {
	fmt.Printf("<img src='%s' alt='Generated Image' />", signedURL)
}
```

### Rendering Videos

A video template renders as an MP4. Each second of the video counts as one generation, and as two at 60 fps.

```go
// Follow the render: created, queued, progress, then done or error
for event := range client.RenderVideo(ctx, "tpl_xxxxxxxxx", []bannerify.Modification{
	{Name: "title", Text: ptr("Hi")},
}) {
	switch event.Type {
	case "progress":
		fmt.Printf("%.0f%%\n", event.Progress*100)
	case "done":
		fmt.Println(event.URL)
	case "error":
		fmt.Println(event.Error)
	}
}

// Or wait for the URL of the MP4
url, err := client.RenderAndWaitVideo(ctx, "tpl_xxxxxxxxx", nil)
```

The client timeout does not apply to a render, because a video can wait in line for minutes. Cancel `ctx` to stop.

The `created` event gives the `ID` of the video. The video renders to its end even when the connection drops. Then `RenderVideo` reads the same video again by its ID: it waits 1, 2, 4 and 8 seconds before each of 4 attempts, and it never sends the render again. When the attempts run out, the last event is an `error` with the code `TIMEOUT_ERROR`.

```go
// Start the video and get its ID at once, without waiting
created, err := client.CreateVideo(ctx, "tpl_xxxxxxxxx", nil) // created.ID, created.Status == "queued"
```

`CreateVideo` sends the render once and never again, because a second request renders a second video.

```go
// Read the video later by its ID
video, err := client.GetVideo(ctx, "vid_xxx") // video.Status, video.URL

// Follow its events again, from the latest one
for event := range client.WatchVideo(ctx, "vid_xxx") {
	fmt.Println(event.Type)
}
```

### Video Links

A signed URL of a video template plays the video without a request from your server. The video link (`m3u8`, the default) is an HLS playlist: it starts to play while the video renders, and plays at once when the same video rendered before. An edit renders again only the seconds it changes. `mp4` redirects to the MP4 once it rendered, for videos of up to 15 seconds. Video links are for the Scale and Enterprise plans.

```go
videoURL, err := client.GenerateVideoSignedURL("tpl_xxxxxxxxx", &bannerify.VideoSignedURLOptions{
	Modifications: []bannerify.Modification{
		{Name: "title", Text: ptr("Dynamic Title")},
	},
})

// Safari plays HLS in a <video>; other browsers need an HLS player such as hls.js
if err == nil {
	fmt.Printf("<video src='%s' controls></video>", videoURL)
}

mp4URL, err := client.GenerateVideoSignedURL("tpl_xxxxxxxxx", &bannerify.VideoSignedURLOptions{Format: "mp4"})
```

### Error Handling

```go
result := client.CreateImage(ctx, "tpl_xxxxxxxxx", nil)

if result.Error != nil {
	fmt.Printf("Error Code: %s\n", result.Error.Code)
	fmt.Printf("Message: %s\n", result.Error.Message)
	fmt.Printf("Docs: %s\n", result.Error.Docs)
	fmt.Printf("Request ID: %s\n", result.Error.RequestID)
} else {
	os.WriteFile("output.png", result.Result, 0644)
}
```

When the API answers with an error, `result.Error` holds the `code`, `message`, `docs`, and `requestId` of its error object. Send the request id when you report a problem. `*ErrorResponse` also implements `error`, so `fmt.Println(result.Error)` prints `BAD_REQUEST: Invalid api key (request req:abc123)`.

The methods that return `(value, error)` give the same `*ErrorResponse` as their error. The SDK creates a few errors itself: `INVALID_FORMAT`, `JSON_ERROR`, `REQUEST_ERROR`, `READ_ERROR`, and `HTTP_ERROR` for a failed connection or for a response that holds no API error.

### Custom Configuration

```go
client := bannerify.NewClient("your-api-key",
	bannerify.WithTimeout(30*time.Second),
	bannerify.WithBaseURL("https://api.bannerify.co/v1"),
)
```

## API Reference

### NewClient

```go
func NewClient(apiKey string, opts ...Option) *Client
```

### Methods of the API endpoints

<!-- methods:start -->
| Method | Description | Result |
| --- | --- | --- |
| `CreateImage(ctx context.Context, templateID string, opts *CreateImageOptions)` | Render a template as an image and return the image file in the response body. | `*Response` |
| `CreatePDF(ctx context.Context, templateID string, modifications []Modification)` | Render a template as a PDF and return the PDF file in the response body. | `*Response` |
| `CreateStoredImage(ctx context.Context, templateID string, opts *CreateStoredImageOptions)` | Render a template as an image, save the file, and return its URL. | `(*CreateStoredImageResponse, error)` |
| `CreateStoredPDF(ctx context.Context, templateID string, opts *CreateStoredPDFOptions)` | Render a template as a PDF, save the file, and return its URL. | `(*CreateStoredPDFResponse, error)` |
| `GetInfo(ctx context.Context)` | Return the id, name, and creation date of the workspace that owns the API key. | `(*GetInfoResponse, error)` |
| `GetTemplate(ctx context.Context, id string)` | Return one template with its layers: the name, the fields that a modification can change, and the value of each. | `(*GetTemplateResponse, error)` |
| `GetVideo(ctx context.Context, id string)` | Read a video of `POST /v1/templates/renderVideo` by its id: its status, and its URL once it is done. | `(*Video, error)` |
| `ListTemplates(ctx context.Context, opts *ListTemplatesOptions)` | List the templates of the workspace that owns the API key. | `([]ListTemplatesItem, error)` |
<!-- methods:end -->

### RenderVideo

```go
func (c *Client) RenderVideo(ctx context.Context, templateID string, modifications []Modification) iter.Seq[RenderVideoEvent]
```

### RenderAndWaitVideo

```go
func (c *Client) RenderAndWaitVideo(ctx context.Context, templateID string, modifications []Modification) (string, error)
```

### WatchVideo

```go
func (c *Client) WatchVideo(ctx context.Context, id string) iter.Seq[RenderVideoEvent]
```

Yields the events of `RenderVideo` again, from the latest one, without `created`.

### CreateVideo

```go
func (c *Client) CreateVideo(ctx context.Context, templateID string, modifications []Modification) (*CreatedVideo, error)
```

Starts the video and returns its `ID` at once. `CreatedVideo.Status` is `queued`. The error is an `*ErrorResponse`.

### GenerateImageSignedURL

```go
func (c *Client) GenerateImageSignedURL(templateID string, opts *ImageSignedURLOptions) (string, error)
```

### GenerateVideoSignedURL

```go
func (c *Client) GenerateVideoSignedURL(templateID string, opts *VideoSignedURLOptions) (string, error)
```

## Examples

### Generate Multiple Images

```go
products := []struct {
	Name  string
	Price string
}{
	{"Product A", "$29.99"},
	{"Product B", "$39.99"},
}

for i, product := range products {
	result := client.CreateImage(ctx, "tpl_product_banner", &bannerify.CreateImageOptions{
		Modifications: []bannerify.Modification{
			{Name: "product_name", Text: ptr(product.Name)},
			{Name: "price", Text: ptr(product.Price)},
		},
	})
	
	if result.Error == nil {
		os.WriteFile(fmt.Sprintf("banner_%d.png", i), result.Result, 0644)
	}
}
```

### Email Campaigns

```go
recipients := []struct{ Name string }{{"Ada"}, {"Linus"}}

for _, recipient := range recipients {
	signedURL, err := client.GenerateImageSignedURL("tpl_email_header", &bannerify.ImageSignedURLOptions{
		Modifications: []bannerify.Modification{
			{Name: "name", Text: ptr(fmt.Sprintf("Hi, %s!", recipient.Name))},
		},
	})
	if err != nil {
		continue
	}
	// Use signedURL in email HTML
	fmt.Println(signedURL)
}
```

## Development

`types_gen.go`, `client_gen.go`, `client_gen_test.go` and the method table above come from the OpenAPI spec of the API. Do not edit them: in the Bannerify repository, `bun run sdks:generate` writes them.

```bash
# Run tests
go test ./...

# Format code
go fmt ./...

# Lint
golangci-lint run
```

## Documentation

Full documentation available at [https://bannerify.co/docs/sdk/go/overview](https://bannerify.co/docs/sdk/go/overview)

## Support

- Documentation: https://bannerify.co/docs
- Issues: https://github.com/bannerify/bannerify-go/issues
- Email: support@bannerify.co

## License

MIT License - see LICENSE file for details

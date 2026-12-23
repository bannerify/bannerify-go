package bannerify

import (
	"context"
	"strings"
	"testing"
)

func TestNetworkErrorHidesTheAPIKey(t *testing.T) {
	for _, baseURL := range []string{"http://127.0.0.1:1", "http://bad host"} {
		client := NewClient("secret_key", WithBaseURL(baseURL))
		_, err := client.GetVideo(context.Background(), "vid_x")
		if err == nil {
			t.Fatal("expected an error")
		}
		if strings.Contains(err.Error(), "secret_key") {
			t.Errorf("the error shows the API key: %s", err)
		}
	}
}

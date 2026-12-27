package fcm

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func resetFCM() {
	httpClient = nil
	projectID = ""
	enabled = false
	fcmURL = ""
}

func TestInitDisabledWithoutConfig(t *testing.T) {
	resetFCM()
	t.Cleanup(resetFCM)

	if err := Init("", ""); err != nil {
		t.Fatalf("Init with empty config returned error: %v", err)
	}
	if IsEnabled() {
		t.Fatal("FCM should be disabled without credentials and project ID")
	}
	if code, err := Push(&PushMessage{DeviceToken: "token"}); err == nil || code != 0 {
		t.Fatalf("Push while disabled = (%d, %v), want (0, error)", code, err)
	}
}

func TestInitFailsOnMissingCredentialsFile(t *testing.T) {
	resetFCM()
	t.Cleanup(resetFCM)

	if err := Init("/nonexistent/firebase-service-account.json", "demo-project"); err == nil {
		t.Fatal("Init with missing credentials file should fail")
	}
	if IsEnabled() {
		t.Fatal("FCM must stay disabled when credentials cannot be read")
	}
}

func TestPushSendsHTTPv1Payload(t *testing.T) {
	resetFCM()
	t.Cleanup(resetFCM)

	enabled = true
	fcmURL = "https://fcm.example.test/v1/projects/demo/messages:send"

	var gotBody string
	httpClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", req.Method)
		}
		if req.URL.String() != fcmURL {
			t.Fatalf("url = %s, want %s", req.URL.String(), fcmURL)
		}
		if got := req.Header.Get("Content-Type"); got != "application/json" {
			t.Fatalf("Content-Type = %q, want application/json", got)
		}
		body, err := io.ReadAll(req.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		gotBody = string(body)
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"name":"projects/demo/messages/1"}`)),
			Header:     make(http.Header),
		}, nil
	})}

	code, err := Push(&PushMessage{
		DeviceToken: "fcm-token",
		Title:       "Build complete",
		Body:        "The Android artifact is ready",
		ExtParams: map[string]interface{}{
			"url":   "https://example.com/release",
			"badge": 1,
		},
	})
	if err != nil || code != http.StatusOK {
		t.Fatalf("Push = (%d, %v), want (200, nil)", code, err)
	}

	for _, want := range []string{
		`"token":"fcm-token"`,
		`"title":"Build complete"`,
		`"body":"The Android artifact is ready"`,
		`"url":"https://example.com/release"`,
		`"badge":"1"`,
		`"priority":"high"`,
		`"ttl":"86400s"`,
	} {
		if !strings.Contains(gotBody, want) {
			t.Fatalf("FCM request body missing %s: %s", want, gotBody)
		}
	}
}

func TestPushUnregisteredTokenReturns404(t *testing.T) {
	resetFCM()
	t.Cleanup(resetFCM)

	enabled = true
	fcmURL = "https://fcm.example.test/v1/projects/demo/messages:send"
	httpClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusNotFound,
			Body: io.NopCloser(strings.NewReader(
				`{"error":{"code":404,"message":"Requested entity was not found.","status":"NOT_FOUND"}}`,
			)),
			Header: make(http.Header),
		}, nil
	})}

	code, err := Push(&PushMessage{DeviceToken: "stale-token", Title: "Title", Body: "Body"})
	if err == nil || code != http.StatusNotFound {
		t.Fatalf("Push = (%d, %v), want (404, error)", code, err)
	}
}
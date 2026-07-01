package fcm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/mritd/logger"
	"golang.org/x/oauth2/google"
)

type PushMessage struct {
	DeviceToken string
	Title       string
	Body        string
	Sound       string
	ExtParams   map[string]interface{}
}

type fcmRequest struct {
	Message fcmMessage `json:"message"`
}

type fcmMessage struct {
	Token   string            `json:"token"`
	Data    map[string]string `json:"data,omitempty"`
	Android *fcmAndroidConfig `json:"android,omitempty"`
}

type fcmAndroidConfig struct {
	Priority string `json:"priority"`
	TTL      string `json:"ttl"`
}

type fcmResponse struct {
	Name  string    `json:"name"`
	Error *fcmError `json:"error,omitempty"`
}

type fcmError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Status  string `json:"status"`
}

var (
	httpClient *http.Client
	projectID  string
	enabled    bool
	fcmURL     string
)

func Init(credentialsPath, projectID string) error {
	if credentialsPath == "" || projectID == "" {
		logger.Warn("FCM not configured (credentials or project ID missing), FCM push disabled")
		enabled = false
		return nil
	}

	data, err := os.ReadFile(credentialsPath)
	if err != nil {
		return fmt.Errorf("failed to read FCM credentials: %w", err)
	}

	config, err := google.JWTConfigFromJSON(data, "https://www.googleapis.com/auth/firebase.messaging")
	if err != nil {
		return fmt.Errorf("failed to parse FCM credentials: %w", err)
	}

	httpClient = config.Client(context.Background())
	fcmURL = fmt.Sprintf("https://fcm.googleapis.com/v1/projects/%s/messages:send", projectID)
	enabled = true

	logger.Info("FCM initialized successfully")
	return nil
}

func IsEnabled() bool {
	return enabled
}

func Push(msg *PushMessage) (int, error) {
	if !enabled {
		return 0, fmt.Errorf("FCM is not enabled")
	}

	data := make(map[string]string)
	if msg.Title != "" {
		data["title"] = msg.Title
	}
	if msg.Body != "" {
		data["body"] = msg.Body
	}
	for k, v := range msg.ExtParams {
		data[k] = fmt.Sprintf("%v", v)
	}

	reqBody := fcmRequest{
		Message: fcmMessage{
			Token: msg.DeviceToken,
			Data:  data,
			Android: &fcmAndroidConfig{
				Priority: "high",
				TTL:      "86400s",
			},
		},
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return 500, fmt.Errorf("failed to marshal FCM request: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, "POST", fcmURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return 500, fmt.Errorf("failed to create FCM request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return 500, fmt.Errorf("FCM request failed: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return 500, fmt.Errorf("failed to read FCM response: %w", err)
	}

	if resp.StatusCode == 200 {
		return 200, nil
	}

	var fcmResp fcmResponse
	if err := json.Unmarshal(respBytes, &fcmResp); err == nil && fcmResp.Error != nil {
		errCode := fcmResp.Error.Code
		if errCode == 0 {
			errCode = resp.StatusCode
		}
		// HTTP 404 / UNREGISTERED means token is no longer valid
		if resp.StatusCode == 404 || fcmResp.Error.Status == "NOT_FOUND" || fcmResp.Error.Status == "UNREGISTERED" {
			return 404, fmt.Errorf("FCM token unregistered: %s", fcmResp.Error.Message)
		}
		return errCode, fmt.Errorf("FCM error: %s", fcmResp.Error.Message)
	}

	return resp.StatusCode, fmt.Errorf("FCM unexpected response: %s", string(respBytes))
}

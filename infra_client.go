package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"
)

type apiEnvelope struct {
	OK       bool            `json:"ok"`
	Data     json.RawMessage `json:"data"`
	Error    json.RawMessage `json:"error"`
	Metadata json.RawMessage `json:"metadata"`
}

type apiRejection struct{ message string }

func (e *apiRejection) Error() string { return e.message }

type InfraiClient struct {
	baseURL string
	key     string
	http    *http.Client
	sleep   func(time.Duration)
}

func NewInfraiClient(baseURL string) (*InfraiClient, error) {
	key := os.Getenv("INFRAI_API_KEY")
	if key == "" {
		return nil, fmt.Errorf("INFRAI_API_KEY is required")
	}
	return &InfraiClient{baseURL: baseURL, key: key, http: &http.Client{Timeout: 10 * time.Second}, sleep: time.Sleep}, nil
}

func (c *InfraiClient) post(ctx context.Context, path string, body any, out any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	for attempt := 0; attempt < 4; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+c.key)
		req.Header.Set("Content-Type", "application/json")
		res, err := c.http.Do(req)
		if err != nil {
			return err
		}
		raw, readErr := io.ReadAll(res.Body)
		res.Body.Close()
		if readErr != nil {
			return readErr
		}
		var env apiEnvelope
		if err := json.Unmarshal(raw, &env); err != nil {
			return fmt.Errorf("decode envelope: %w", err)
		}
		if res.StatusCode == http.StatusTooManyRequests && attempt < 3 {
			delay := time.Duration(1<<attempt) * 100 * time.Millisecond
			if seconds, parseErr := strconv.Atoi(res.Header.Get("Retry-After")); parseErr == nil && seconds > 0 {
				delay = time.Duration(seconds) * time.Second
			}
			c.sleep(delay)
			continue
		}
		if res.StatusCode >= 500 {
			return fmt.Errorf("infrai transport response: %s", res.Status)
		}
		if res.StatusCode == http.StatusTooManyRequests {
			return fmt.Errorf("infrai request retry limit reached: %s", string(env.Error))
		}
		if !env.OK {
			return &apiRejection{message: fmt.Sprintf("infrai request rejected (%d): %s", res.StatusCode, string(env.Error))}
		}
		if out != nil && len(env.Data) > 0 {
			return json.Unmarshal(env.Data, out)
		}
		return nil
	}
	return fmt.Errorf("infrai request retry limit reached")
}

func (c *InfraiClient) VerifyCaptcha(ctx context.Context, widgetRecordID, token, ip string) error {
	// captcha.verify is the admission decision.
	return c.post(ctx, "/v1/captcha/verify", map[string]any{"widget_record_id": widgetRecordID, "token": token, "ip": ip, "action": "legal_signup", "score_threshold": 0.5}, nil)
}

func (c *InfraiClient) CreateUser(ctx context.Context, email, password, name, requestID string) (string, error) {
	var data struct {
		UserID string `json:"user_id"`
	}
	body := map[string]any{"email": email, "password": password, "name": name, "metadata": map[string]string{"workflow": "matter_intake"}, "idempotency_key": requestID}
	if err := c.post(ctx, "/v1/auth/user/create", body, &data); err != nil {
		return "", err
	}
	return data.UserID, nil
}

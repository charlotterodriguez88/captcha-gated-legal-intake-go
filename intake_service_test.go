package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestSignupDecision(t *testing.T) {
	tests := []struct {
		name       string
		captchaOK  bool
		wantStatus int
	}{{"accepted token creates intake", true, http.StatusOK}, {"rejected token stops signup", false, http.StatusUnprocessableEntity}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			os.Setenv("INFRAI_API_KEY", "test-key")
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]any
				json.NewDecoder(r.Body).Decode(&body)
				if r.URL.Path == "/v1/captcha/verify" {
					if body["widget_record_id"] != "widget-1" || body["token"] != "token" {
						t.Fatalf("invalid captcha body: %v", body)
					}
					if _, exists := body["vendor"]; exists {
						t.Fatalf("unexpected vendor: %v", body)
					}
				}
				if r.URL.Path == "/v1/captcha/verify" && !tt.captchaOK {
					w.WriteHeader(http.StatusUnprocessableEntity)
					json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": map[string]string{"code": "captcha_rejected"}})
					return
				}
				if r.URL.Path == "/v1/auth/user/create" {
					if !tt.captchaOK {
						t.Error("rejected captcha reached user creation")
					}
					for _, field := range []string{"vendor", "mode"} {
						if _, exists := body[field]; exists {
							t.Errorf("unexpected %s", field)
						}
					}
					json.NewEncoder(w).Encode(map[string]any{"ok": true, "data": map[string]string{"user_id": "user-1"}})
					return
				}
				json.NewEncoder(w).Encode(map[string]any{"ok": true, "data": map[string]string{}})
			}))
			defer api.Close()
			client, err := NewInfraiClient(api.URL)
			if err != nil {
				t.Fatal(err)
			}
			client.sleep = func(_ time.Duration) {}
			service := IntakeService{client: client}
			result, err := service.Signup(context.Background(), Signup{WidgetRecordID: "widget-1", Email: "law@example.com", Password: "secret", Name: "A Lawyer", CaptchaToken: "token", RequestID: "req-1"}, "127.0.0.1")
			if tt.wantStatus == http.StatusOK && (err != nil || result.Status != "matter_intake_open") {
				t.Fatalf("got result=%+v err=%v", result, err)
			}
			if tt.wantStatus != http.StatusOK {
				if err == nil || err.(*clientError).status != tt.wantStatus {
					t.Fatalf("got err=%v", err)
				}
			}
		})
	}
}

func TestCaptchaFailures(t *testing.T) {
	for _, tc := range []struct {
		name       string
		status     int
		body       string
		wantCalls  int
		wantStatus int
	}{
		{"rate limit recovers", 429, `{"ok":false,"error":{"code":"RATE_LIMITED"}}`, 2, 200},
		{"rate limit exhausted", 429, `{"ok":false,"error":{"code":"RATE_LIMITED"}}`, 4, 502},
		{"server failure", 503, `{"ok":false,"error":{"code":"UNAVAILABLE"}}`, 1, 502},
		{"invalid response", 200, `invalid`, 1, 502},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls, sleeps, creates := 0, 0, 0
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/v1/auth/user/create" {
					creates++
					w.Write([]byte(`{"ok":true,"data":{"user_id":"user-1"}}`))
					return
				}
				calls++
				if tc.name == "rate limit recovers" && calls == 2 {
					w.Write([]byte(`{"ok":true,"data":{}}`))
					return
				}
				w.Header().Set("Retry-After", "2")
				w.WriteHeader(tc.status)
				w.Write([]byte(tc.body))
			}))
			defer api.Close()
			client := &InfraiClient{baseURL: api.URL, key: "test", http: api.Client(), sleep: func(d time.Duration) {
				sleeps++
				if d != 2*time.Second {
					t.Errorf("delay = %s", d)
				}
			}}
			_, err := (IntakeService{client: client}).Signup(context.Background(), Signup{WidgetRecordID: "widget-1", Email: "test@example.com", Password: "secret", CaptchaToken: "token", RequestID: "req"}, "127.0.0.1")
			status := 200
			if err != nil {
				status = err.(*clientError).status
			}
			if status != tc.wantStatus || calls != tc.wantCalls || sleeps != tc.wantCalls-1 {
				t.Fatalf("status=%d calls=%d sleeps=%d", status, calls, sleeps)
			}
			if tc.wantStatus != 200 && creates != 0 {
				t.Fatal("failure created a user")
			}
		})
	}
}

func TestCaptchaConnectionFailure(t *testing.T) {
	api := httptest.NewServer(http.NotFoundHandler())
	api.Close()
	client := &InfraiClient{baseURL: api.URL, key: "test", http: api.Client()}
	_, err := (IntakeService{client: client}).Signup(context.Background(), Signup{WidgetRecordID: "widget", Email: "test@example.com", Password: "secret", CaptchaToken: "token", RequestID: "req"}, "127.0.0.1")
	if err == nil || err.(*clientError).status != 502 {
		t.Fatalf("got %v", err)
	}
}

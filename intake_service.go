package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

type Signup struct {
	WidgetRecordID string `json:"widget_record_id"`
	Email          string `json:"email"`
	Password       string `json:"password"`
	Name           string `json:"name"`
	CaptchaToken   string `json:"captcha_token"`
	RequestID      string `json:"request_id"`
}
type IntakeResult struct {
	UserID string `json:"user_id"`
	Status string `json:"status"`
}

type IntakeService struct{ client *InfraiClient }

func (s IntakeService) Signup(ctx context.Context, input Signup, ip string) (IntakeResult, error) {
	if input.WidgetRecordID == "" || input.Email == "" || input.Password == "" || input.CaptchaToken == "" || input.RequestID == "" {
		return IntakeResult{}, &clientError{status: http.StatusBadRequest, message: "widget record ID, email, password, captcha token, and request ID are required"}
	}
	if err := s.client.VerifyCaptcha(ctx, input.WidgetRecordID, input.CaptchaToken, ip); err != nil {
		status := http.StatusBadGateway
		var rejection *apiRejection
		if errors.As(err, &rejection) {
			status = http.StatusUnprocessableEntity
		}
		return IntakeResult{}, &clientError{status: status, message: err.Error()}
	}
	userID, err := s.client.CreateUser(ctx, input.Email, input.Password, input.Name, input.RequestID)
	if err != nil {
		return IntakeResult{}, &clientError{status: http.StatusBadGateway, message: err.Error()}
	}
	return IntakeResult{UserID: userID, Status: "matter_intake_open"}, nil
}

type clientError struct {
	status  int
	message string
}

func (e *clientError) Error() string { return e.message }

func (s IntakeService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.URL.Path != "/signup" {
		http.NotFound(w, r)
		return
	}
	var input Signup
	if json.NewDecoder(r.Body).Decode(&input) != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	result, err := s.Signup(r.Context(), input, strings.Split(r.RemoteAddr, ":")[0])
	if err != nil {
		if ce, ok := err.(*clientError); ok {
			http.Error(w, ce.Error(), ce.status)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

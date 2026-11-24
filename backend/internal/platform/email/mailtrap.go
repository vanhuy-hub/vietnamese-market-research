package email

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"time"
)

type MailtrapSender struct {
	apiURL    string
	apiToken  string
	fromName  string
	fromEmail string
	client    *http.Client
}

type mailtrapAddress struct {
	Email string `json:"email"`
	Name  string `json:"name,omitempty"`
}

type mailtrapRequest struct {
	From     mailtrapAddress   `json:"from"`
	To       []mailtrapAddress `json:"to"`
	Subject  string            `json:"subject"`
	Text     string            `json:"text"`
	HTML     string            `json:"html"`
	Category string            `json:"category,omitempty"`
}

func NewMailtrapSender(
	apiURL string,
	apiToken string,
	fromName string,
	fromEmail string,
	timeout time.Duration,
) *MailtrapSender {
	return &MailtrapSender{
		apiURL:    apiURL,
		apiToken:  apiToken,
		fromName:  fromName,
		fromEmail: fromEmail,
		client: &http.Client{
			Timeout: timeout,
		},
	}
}

func (sender *MailtrapSender) SendRegistrationOTP(
	ctx context.Context,
	recipientEmail string,
	recipientName string,
	otp string,
	expiresIn time.Duration,
) error {
	expiryMinutes := int(expiresIn.Round(time.Minute) / time.Minute)
	if expiryMinutes < 1 {
		expiryMinutes = 1
	}

	payload := mailtrapRequest{
		From: mailtrapAddress{
			Email: sender.fromEmail,
			Name:  sender.fromName,
		},
		To: []mailtrapAddress{
			{
				Email: recipientEmail,
				Name:  recipientName,
			},
		},
		Subject: "Mã xác thực đăng ký tài khoản",
		Text: fmt.Sprintf(
			"Mã xác thực của bạn là %s. Mã có hiệu lực trong %d phút.",
			otp,
			expiryMinutes,
		),
		HTML: fmt.Sprintf(
			"<p>Xin chào %s,</p>"+
				"<p>Mã xác thực của bạn là <strong>%s</strong>.</p>"+
				"<p>Mã có hiệu lực trong %d phút.</p>"+
				"<p>Nếu bạn không thực hiện đăng ký, hãy bỏ qua email này.</p>",
			html.EscapeString(recipientName),
			html.EscapeString(otp),
			expiryMinutes,
		),
		Category: "registration_otp",
	}

	requestBody, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode Mailtrap request: %w", err)
	}

	httpRequest, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		sender.apiURL,
		bytes.NewReader(requestBody),
	)
	if err != nil {
		return fmt.Errorf("create Mailtrap request: %w", err)
	}

	httpRequest.Header.Set("Content-Type", "application/json")
	httpRequest.Header.Set("Accept", "application/json")
	httpRequest.Header.Set("Api-Token", sender.apiToken)

	httpResponse, err := sender.client.Do(httpRequest)
	if err != nil {
		return fmt.Errorf("send Mailtrap request: %w", err)
	}
	defer httpResponse.Body.Close()

	if httpResponse.StatusCode >= 200 &&
		httpResponse.StatusCode < 300 {
		_, _ = io.Copy(io.Discard, httpResponse.Body)
		return nil
	}

	_, _ = io.Copy(io.Discard, io.LimitReader(httpResponse.Body, 4*1024))

	return fmt.Errorf(
		"Mailtrap returned HTTP status %d",
		httpResponse.StatusCode,
	)
}

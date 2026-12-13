package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/koliader/booking-api/internal/domain"
)

const (
	headerID        = "X-Webhook-Id"
	headerTimestamp = "X-Webhook-Timestamp"
	headerSignature = "X-Webhook-Signature"

	// maxResponseBytes is how much of a response is read, only so that the
	// connection can be reused. The content is ignored.
	maxResponseBytes = 64 << 10
)

// Sender makes one signed request per event.
type Sender struct {
	url    string
	secret []byte
	client *http.Client
}

func NewSender(url, secret string, timeout time.Duration) *Sender {
	return &Sender{
		url:    url,
		secret: []byte(secret),
		client: &http.Client{
			Timeout: timeout,
			// A redirect is an answer other than 2xx: following it would send a
			// client's details to an address nobody configured.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// Send posts the event and succeeds only on a 2xx answer. Every call signs
// anew with the current time, so a late retry is not refused as a replay.
// Errors carry neither the URL nor anything from the body.
func (s *Sender) Send(ctx context.Context, event domain.Event) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url, bytes.NewReader(event.Payload))
	if err != nil {
		return withoutURL(err)
	}
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "booking-api")
	req.Header.Set(headerID, event.ID.String())
	req.Header.Set(headerTimestamp, timestamp)
	req.Header.Set(headerSignature, sign(s.secret, timestamp, event.Payload))

	resp, err := s.client.Do(req)
	if err != nil {
		return withoutURL(err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBytes)) // the status has decided already

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return nil
}

// sign returns the hex HMAC-SHA256 of "<timestamp>.<body>".
func sign(secret []byte, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

// withoutURL drops the URL that net/http puts into its errors, leaving the
// cause: a webhook's path often serves as its password.
func withoutURL(err error) error {
	if netErr, ok := errors.AsType[net.Error](err); ok && netErr.Timeout() {
		return errors.New("timeout")
	}
	if urlErr, ok := errors.AsType[*url.Error](err); ok {
		return urlErr.Err
	}
	return err
}

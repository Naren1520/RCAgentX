// Package pairing is the daemon side of the device pairing flow.
package pairing

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Start is the server's answer to a pairing request.
type Start struct {
	Code      string `json:"code"`
	PollToken string `json:"poll_token"`
	VerifyURL string `json:"verify_url"`
	// VerifyURLComplete opens the website with the code already filled in.
	VerifyURLComplete string `json:"verify_url_complete"`
	ExpiresIn         int    `json:"expires_in"`
	Interval          int    `json:"interval"`
}

// ErrExpired means the code ran out before anyone approved it.
var ErrExpired = errors.New("the code expired before it was approved; start again")

// Approved carries the device token, delivered once.
type Approved struct {
	Status      string `json:"status"`
	DeviceID    string `json:"device_id"`
	DeviceToken string `json:"device_token"`
}

// APIError is an error body returned by the API.
type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string { return e.Message }

type Client struct {
	baseURL string
	http    *http.Client
}

func NewClient(baseURL string) *Client {
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), http: &http.Client{Timeout: 15 * time.Second}}
}

func (c *Client) post(ctx context.Context, path string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("cannot reach the RCAgentX server: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return fmt.Errorf("read server response: %w", err)
	}

	if resp.StatusCode >= 400 {
		var e struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(data, &e) != nil || e.Error.Message == "" {
			e.Error.Message = fmt.Sprintf("server returned HTTP %d", resp.StatusCode)
		}
		return &APIError{Status: resp.StatusCode, Code: e.Error.Code, Message: e.Error.Message}
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("unexpected server response: %w", err)
	}
	return nil
}

// RevokeSelf ends this laptop's access on the server, using its own token.
func (c *Client) RevokeSelf(ctx context.Context, deviceToken string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, c.baseURL+"/v1/device", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+deviceToken)
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("cannot reach the RCAgentX server: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode >= 400 {
		return &APIError{Status: resp.StatusCode, Message: fmt.Sprintf("server returned HTTP %d", resp.StatusCode)}
	}
	return nil
}

// Begin asks the server for a pairing code.
func (c *Client) Begin(ctx context.Context, deviceName, platform string) (Start, error) {
	var s Start
	err := c.post(ctx, "/v1/pairing/start", map[string]string{"device_name": deviceName, "platform": platform}, &s)
	return s, err
}

// Wait polls until the user approves the code, it expires, or ctx ends.
// Network blips are retried; a definite refusal from the server is not.
func (c *Client) Wait(ctx context.Context, s Start) (Approved, error) {
	interval := time.Duration(max(s.Interval, 2)) * time.Second
	deadline := time.Now().Add(time.Duration(s.ExpiresIn) * time.Second)

	for {
		select {
		case <-ctx.Done():
			return Approved{}, ctx.Err()
		case <-time.After(interval):
		}
		if time.Now().After(deadline) {
			return Approved{}, ErrExpired
		}

		var res Approved
		err := c.post(ctx, "/v1/pairing/poll", map[string]string{"poll_token": s.PollToken}, &res)
		var apiErr *APIError
		switch {
		case err == nil && res.Status == "approved":
			return res, nil
		case err == nil:
			continue
		case errors.As(err, &apiErr) && apiErr.Status == http.StatusTooManyRequests:
			interval += 2 * time.Second
		case errors.As(err, &apiErr):
			return Approved{}, apiErr
		case ctx.Err() != nil:
			return Approved{}, ctx.Err()
		default:
			// Transient network failure: keep trying until the deadline.
		}
	}
}

package bot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// Client is a minimal Telegram Bot API client (only the methods we use).
type Client struct {
	Token   string
	BaseURL string // https://api.telegram.org by default; overridable for tests
	HTTP    *http.Client
}

func NewClient(token, baseURL string) *Client {
	if baseURL == "" {
		baseURL = "https://api.telegram.org"
	}
	return &Client{Token: token, BaseURL: baseURL, HTTP: &http.Client{Timeout: 70 * time.Second}}
}

type APIError struct {
	Code        int
	Description string
}

func (e *APIError) Error() string { return fmt.Sprintf("telegram api %d: %s", e.Code, e.Description) }

// IsForbidden reports that the bot cannot write to the user (blocked or never started).
func IsForbidden(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Code == http.StatusForbidden
}

func (c *Client) call(ctx context.Context, method string, params, result any) error {
	body, err := json.Marshal(params)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.BaseURL+"/bot"+c.Token+"/"+method, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		// Do not leak the token that is part of the URL.
		var urlErr interface{ Unwrap() error }
		if errors.As(err, &urlErr) {
			return fmt.Errorf("telegram %s: %w", method, urlErr.Unwrap())
		}
		return fmt.Errorf("telegram %s: request failed", method)
	}
	defer resp.Body.Close()

	var out struct {
		OK          bool            `json:"ok"`
		Result      json.RawMessage `json:"result"`
		ErrorCode   int             `json:"error_code"`
		Description string          `json:"description"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return fmt.Errorf("telegram %s: decode: %w", method, err)
	}
	if !out.OK {
		return &APIError{Code: out.ErrorCode, Description: out.Description}
	}
	if result != nil {
		return json.Unmarshal(out.Result, result)
	}
	return nil
}

type User struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Username  string `json:"username"`
}

type Update struct {
	UpdateID int64 `json:"update_id"`
	Message  *struct {
		From *User `json:"from"`
		Chat struct {
			ID   int64  `json:"id"`
			Type string `json:"type"`
		} `json:"chat"`
		Text string `json:"text"`
	} `json:"message"`
	MyChatMember *struct {
		From          User `json:"from"`
		NewChatMember struct {
			Status string `json:"status"`
		} `json:"new_chat_member"`
	} `json:"my_chat_member"`
}

func (c *Client) GetUpdates(ctx context.Context, offset int64, timeoutSec int) ([]Update, error) {
	var updates []Update
	err := c.call(ctx, "getUpdates", map[string]any{
		"offset":          offset,
		"timeout":         timeoutSec,
		"allowed_updates": []string{"message", "my_chat_member"},
	}, &updates)
	return updates, err
}

// WebAppKeyboard is an inline keyboard with a single button that opens the Mini App.
func WebAppKeyboard(text, url string) map[string]any {
	return map[string]any{
		"inline_keyboard": [][]map[string]any{{
			{"text": text, "web_app": map[string]string{"url": url}},
		}},
	}
}

func (c *Client) SendMessage(ctx context.Context, chatID int64, text string, markup any) error {
	params := map[string]any{"chat_id": chatID, "text": text}
	if markup != nil {
		params["reply_markup"] = markup
	}
	return c.call(ctx, "sendMessage", params, nil)
}

// SetMenuButton sets the default menu button (next to the input field) to open the Mini App.
func (c *Client) SetMenuButton(ctx context.Context, text, url string) error {
	return c.call(ctx, "setChatMenuButton", map[string]any{
		"menu_button": map[string]any{"type": "web_app", "text": text, "web_app": map[string]string{"url": url}},
	}, nil)
}

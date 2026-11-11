package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"
)

// HTTPClient is shared by providers. Per-call deadlines come from ctx.
var HTTPClient = &http.Client{Timeout: 5 * time.Minute} // backstop only; must exceed localai.PreloadTimeout

// PostJSON sends body as JSON and decodes the response into out,
// translating failures into *Error.
func PostJSON(ctx context.Context, provider, url string, headers map[string]string, body, out any) error {
	return DoJSON(ctx, provider, http.MethodPost, url, headers, body, out)
}

func DoJSON(ctx context.Context, provider, method, url string, headers map[string]string, body, out any) error {
	var reader io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return &Error{Kind: ErrBadRequest, Provider: provider, Message: err.Error()}
		}
		reader = bytes.NewReader(buf)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return &Error{Kind: ErrBadRequest, Provider: provider, Message: err.Error()}
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := HTTPClient.Do(req)
	if err != nil {
		return AsError(provider, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return AsError(provider, err)
	}
	if resp.StatusCode/100 != 2 {
		return HTTPError(provider, resp, data)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return &Error{Kind: ErrBadRequest, Provider: provider, Message: "unexpected response: " + err.Error()}
	}
	return nil
}

package mihomo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

type Proxy struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Now     string   `json:"now"`
	All     []string `json:"all"`
	TestURL string   `json:"testUrl"`
	ProxyState
	Extra map[string]ProxyState `json:"extra"`
}

type ProxyState struct {
	Alive   *bool   `json:"alive"`
	History []Delay `json:"history"`
}

type Delay struct {
	Time  time.Time `json:"time"`
	Delay uint16    `json:"delay"`
}

const maxProxyBody = 8 << 20

// Proxies reads existing results only. Keep transport and decoder details
// out of errors: both can contain private controller data.
func (c *Client) Proxies(ctx context.Context) (map[string]Proxy, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/proxies", nil)
	if err != nil {
		return nil, errors.New("invalid proxy request")
	}
	c.authorize(req.Header)
	resp, err := c.rest.Do(req)
	if err != nil {
		return nil, errors.New("proxy request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("proxy request returned HTTP %d", resp.StatusCode)
	}
	var result struct {
		Proxies map[string]Proxy `json:"proxies"`
	}
	body := &io.LimitedReader{R: resp.Body, N: maxProxyBody + 1}
	dec := json.NewDecoder(body)
	if dec.Decode(&result) != nil || result.Proxies == nil || dec.Decode(new(struct{})) != io.EOF || body.N == 0 {
		return nil, errors.New("invalid or oversized proxy response")
	}
	return result.Proxies, nil
}

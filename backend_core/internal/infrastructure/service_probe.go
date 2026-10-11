package infrastructure

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

// HTTPServiceProbe gọi GET <url>/health của 1 service để trang quản trị biết service đó còn sống không.
type HTTPServiceProbe struct {
	Name   string
	URL    string
	client *http.Client
}

func NewHTTPServiceProbe(name, baseURL string) *HTTPServiceProbe {
	return &HTTPServiceProbe{Name: name, URL: strings.TrimSuffix(baseURL, "/"), client: &http.Client{Timeout: 3 * time.Second}}
}

func (p *HTTPServiceProbe) Probe(ctx context.Context) domain.ServiceStatus {
	status := domain.ServiceStatus{Name: p.Name, URL: p.URL}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.URL+"/health", nil)
	if err != nil {
		status.Error = err.Error()
		return status
	}
	started := time.Now()
	resp, err := p.client.Do(req)
	status.LatencyMs = time.Since(started).Milliseconds()
	if err != nil {
		status.Error = err.Error()
		return status
	}
	defer resp.Body.Close()

	var detail map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&detail); err == nil {
		status.Detail = detail
	}
	status.Up = resp.StatusCode < 400
	if !status.Up {
		status.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
	}
	return status
}

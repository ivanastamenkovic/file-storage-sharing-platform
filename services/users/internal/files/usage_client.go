package files

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const maxUsageResponse = 10 << 20

type UsageClient struct {
	baseURL string
	client  *http.Client
}

func NewUsageClient(filesURL string, timeout time.Duration) *UsageClient {
	return &UsageClient{
		baseURL: strings.TrimRight(filesURL, "/"),
		client:  &http.Client{Timeout: timeout},
	}
}

func (c *UsageClient) UsageByUser(ctx context.Context) (map[string]int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/internal/usage", nil)
	if err != nil {
		return nil, err
	}
	res, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("files service answered %d", res.StatusCode)
	}
	var body struct {
		Usage []struct {
			UserID    string `json:"userId"`
			UsedBytes int64  `json:"usedBytes"`
		} `json:"usage"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxUsageResponse)).Decode(&body); err != nil {
		return nil, err
	}
	if body.Usage == nil {
		return nil, errors.New("files service answer has no usage field")
	}

	usage := make(map[string]int64, len(body.Usage))
	for _, item := range body.Usage {
		usage[item.UserID] = item.UsedBytes
	}
	return usage, nil
}

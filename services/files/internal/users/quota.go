package users

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/files/internal/model"
)

type QuotaClient struct {
	baseURL string
	client  *http.Client
}

func NewQuotaClient(usersURL string, timeout time.Duration) *QuotaClient {
	return &QuotaClient{
		baseURL: strings.TrimRight(usersURL, "/"),
		client:  &http.Client{Timeout: timeout},
	}
}

func (c *QuotaClient) QuotaBytes(ctx context.Context, userID string) (int64, error) {
	quota, err := c.fetch(ctx, userID)
	if err != nil {
		log.Printf("event=quota_check_failed at=%s user_id=%q error=%q",
			time.Now().UTC().Format(time.RFC3339), userID, err)
		return 0, model.ErrQuotaUnavailable
	}
	return quota, nil
}

func (c *QuotaClient) fetch(ctx context.Context, userID string) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		c.baseURL+"/internal/users/"+url.PathEscape(userID)+"/quota", nil)
	if err != nil {
		return 0, err
	}
	res, err := c.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("users service answered %d", res.StatusCode)
	}
	var body struct {
		StorageQuotaBytes *int64 `json:"storageQuotaBytes"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<10)).Decode(&body); err != nil {
		return 0, err
	}
	if body.StorageQuotaBytes == nil {
		return 0, errors.New("users service answer has no storageQuotaBytes field")
	}
	return *body.StorageQuotaBytes, nil
}

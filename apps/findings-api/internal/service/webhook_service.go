// Package service contains the application orchestration layer.
package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/appsec-incident-lab/findings-api/internal/domain"
	"github.com/appsec-incident-lab/findings-api/internal/repository"
	"github.com/google/uuid"
)

// WebhookService handles webhook delivery with HMAC signatures and retry.
type WebhookService struct {
	repo   *repository.WebhookRepo
	client *http.Client
	log    *slog.Logger
}

// NewWebhookService creates a webhook service.
func NewWebhookService(repo *repository.WebhookRepo, log *slog.Logger) *WebhookService {
	return &WebhookService{
		repo: repo,
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
		log: log,
	}
}

// CreateWebhook registers a new webhook.
func (s *WebhookService) CreateWebhook(ctx context.Context, tenantID, url, secret string, events []string) (*domain.Webhook, error) {
	w := &domain.Webhook{
		TenantID: tenantID,
		URL:      url,
		Secret:   secret,
		Events:   events,
		Status:   domain.WebhookActive,
		RetryCount: 3,
	}
	if err := s.repo.CreateWebhook(ctx, w); err != nil {
		return nil, err
	}
	return w, nil
}

// ListWebhooks returns webhooks for a tenant.
func (s *WebhookService) ListWebhooks(ctx context.Context, tenantID string) ([]domain.Webhook, error) {
	return s.repo.ListWebhooks(ctx, tenantID)
}

// GetWebhook retrieves a webhook.
func (s *WebhookService) GetWebhook(ctx context.Context, tenantID, id string) (*domain.Webhook, error) {
	return s.repo.GetWebhook(ctx, tenantID, id)
}

// DeleteWebhook removes a webhook.
func (s *WebhookService) DeleteWebhook(ctx context.Context, tenantID, id string) error {
	return s.repo.DeleteWebhook(ctx, tenantID, id)
}

// ListDeliveries returns delivery history for a webhook.
func (s *WebhookService) ListDeliveries(ctx context.Context, webhookID string, limit int64) ([]domain.WebhookDelivery, error) {
	return s.repo.ListDeliveries(ctx, webhookID, limit)
}

// DeliverEvent sends an event to all matching webhooks.
func (s *WebhookService) DeliverEvent(ctx context.Context, tenantID, eventType string, payload any) error {
	webhooks, err := s.repo.GetActiveWebhooksForEvent(ctx, tenantID, eventType)
	if err != nil {
		return err
	}
	if len(webhooks) == 0 {
		return nil
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal payload: %w", err)
	}

	for _, w := range webhooks {
		go func(webhook domain.Webhook) {
			deliveryCtx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			s.deliverWithRetry(deliveryCtx, webhook, eventType, body)
		}(w)
	}
	return nil
}

// deliverWithRetry attempts delivery with exponential backoff.
func (s *WebhookService) deliverWithRetry(ctx context.Context, webhook domain.Webhook, eventType string, body []byte) {
	var lastErr error
	for attempt := 1; attempt <= webhook.RetryCount+1; attempt++ {
		start := time.Now()
		delivery := &domain.WebhookDelivery{
			WebhookID: webhook.ID,
			TenantID:  webhook.TenantID,
			EventType: eventType,
			Payload:   body,
			Attempt:   attempt,
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhook.URL, bytes.NewReader(body))
		if err != nil {
			lastErr = err
			delivery.Error = err.Error()
			delivery.DurationMs = time.Since(start).Milliseconds()
			_ = s.repo.RecordDelivery(ctx, delivery)
			continue
		}

		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Webhook-ID", webhook.ID)
		req.Header.Set("X-Event-Type", eventType)
		req.Header.Set("X-Delivery-ID", uuid.NewString())
		req.Header.Set("X-Signature", s.signPayload(body, webhook.Secret))

		resp, err := s.client.Do(req)
		if err != nil {
			lastErr = err
			delivery.Error = err.Error()
			delivery.DurationMs = time.Since(start).Milliseconds()
			_ = s.repo.RecordDelivery(ctx, delivery)
			if attempt < webhook.RetryCount+1 {
				backoff := time.Duration(attempt) * time.Second
				time.Sleep(backoff)
			}
			continue
		}
		defer resp.Body.Close()

		// Read limited response body.
		respBody := make([]byte, 4096)
		n, _ := resp.Body.Read(respBody)
		respBodyStr := string(respBody[:n])

		delivery.StatusCode = resp.StatusCode
		delivery.ResponseBody = respBodyStr
		delivery.Success = resp.StatusCode >= 200 && resp.StatusCode < 300
		delivery.DurationMs = time.Since(start).Milliseconds()

		_ = s.repo.RecordDelivery(ctx, delivery)

		if delivery.Success {
			now := time.Now().UTC()
			_ = s.repo.UpdateWebhook(ctx, webhook.TenantID, webhook.ID, map[string]any{
				"last_delivered_at": now,
			})
			s.log.Info("webhook delivered",
				slog.String("webhook_id", webhook.ID),
				slog.String("event", eventType),
				slog.Int("attempt", attempt),
				slog.Int("status_code", resp.StatusCode),
			)
			return
		}

		lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
		if attempt < webhook.RetryCount+1 {
			backoff := time.Duration(attempt) * time.Second
			time.Sleep(backoff)
		}
	}

	s.log.Warn("webhook delivery failed after retries",
		slog.String("webhook_id", webhook.ID),
		slog.String("event", eventType),
		slog.String("error", lastErr.Error()),
	)
}

// signPayload creates an HMAC-SHA256 signature of the payload.
func (s *WebhookService) signPayload(payload []byte, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// VerifySignature validates an HMAC-SHA256 signature.
func VerifySignature(payload []byte, secret, signature string) bool {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(signature), []byte(expected))
}

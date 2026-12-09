// Package azjob starts an Azure Container Apps job: the video worker, run
// when there's a video to process (and not otherwise, so it costs nothing
// while there isn't). It signs in with the app's managed identity, which
// needs the right to start that one job.
package azjob

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
)

const apiVersion = "2024-03-01"

// Starter starts one job. A start soon after another is skipped: the run
// already going keeps on until nothing's left, so it picks the video up.
type Starter struct {
	job    string // its resource ID
	cred   azcore.TokenCredential
	client *http.Client
	gap    time.Duration

	mu   sync.Mutex
	last time.Time
}

// New: a Starter for the job with this resource ID
// (/subscriptions/…/resourceGroups/…/providers/Microsoft.App/jobs/…).
func New(job string) (*Starter, error) {
	if !strings.HasPrefix(job, "/subscriptions/") || !strings.Contains(job, "/providers/Microsoft.App/jobs/") {
		return nil, fmt.Errorf("azjob: want a job's resource ID, got %q", job)
	}
	cred, err := azidentity.NewDefaultAzureCredential(nil)
	if err != nil {
		return nil, err
	}
	return &Starter{job: job, cred: cred, client: &http.Client{Timeout: 30 * time.Second}, gap: 10 * time.Second}, nil
}

// Start starts a run, in the background (errors are logged: the hourly run
// catches anything missed).
func (s *Starter) Start() {
	s.mu.Lock()
	if time.Since(s.last) < s.gap {
		s.mu.Unlock()
		return
	}
	s.last = time.Now()
	s.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if err := s.start(ctx); err != nil {
			slog.Error("start video worker", "error", err)
		}
	}()
}

func (s *Starter) start(ctx context.Context) error {
	tok, err := s.cred.GetToken(ctx, policy.TokenRequestOptions{Scopes: []string{"https://management.azure.com/.default"}})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://management.azure.com"+s.job+"/start?api-version="+apiVersion, strings.NewReader("{}"))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+tok.Token)
	req.Header.Set("Content-Type", "application/json")
	res, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 2<<10))
		return fmt.Errorf("azjob: %s: %s", res.Status, b)
	}
	slog.Info("video worker started")
	return nil
}

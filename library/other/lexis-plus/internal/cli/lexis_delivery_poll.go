// Hand-written: waits for a Lexis+ delivery (download) job to finish.
//
// Lexis+ originally exposed GET /f/delivery/{id}/status (status 6 = success).
// In December 2026 that address began returning HTTP 404 for freshly created
// jobs, while the job itself still rendered. The job-detail record
// GET /f/delivery/{id} carries the same progress (courierJobStatus,
// courierJobStatusMsg) and, once rendered, the downloadUri. So: try the status
// address first; on 404 switch to polling the job-detail record.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// deliveryPollLimit bounds how many times a job is polled (about 75 seconds at the default interval).
const deliveryPollLimit = 60

// waitForDelivery polls job jobID until it has rendered and returns the
// job-detail JSON (which carries downloadUri).
func (s *lexisSession) waitForDelivery(ctx context.Context, jobID string, every time.Duration) ([]byte, error) {
	useStatus := true
	for i := 0; i <= deliveryPollLimit; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(every):
			}
		}
		if useStatus {
			done, err := s.pollStatusAddress(ctx, jobID)
			if err == errStatusGone {
				useStatus = false // Lexis retired the status address; use the job record from now on
			} else if err != nil {
				return nil, err
			} else if !done {
				continue
			} else {
				jb, _, err := s.do(ctx, "GET", "/f/delivery/"+jobID, nil, nil, "")
				return jb, err
			}
		}
		jb, done, err := s.pollJobRecord(ctx, jobID)
		if err != nil {
			return nil, err
		}
		if done {
			return jb, nil
		}
	}
	return nil, fmt.Errorf("delivery job %s did not finish in time", jobID)
}

var errStatusGone = fmt.Errorf("delivery status address not found")

// pollStatusAddress reads the original status address. errStatusGone means it 404'd.
func (s *lexisSession) pollStatusAddress(ctx context.Context, jobID string) (bool, error) {
	st, resp, err := s.do(ctx, "GET", "/f/delivery/"+jobID+"/status", nil, nil, "")
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusNotFound {
			return false, errStatusGone
		}
		return false, err
	}
	var sv struct {
		Status int    `json:"status"`
		Text   string `json:"statusText"`
	}
	_ = json.Unmarshal(st, &sv)
	if sv.Status == 6 || strings.EqualFold(sv.Text, "success") {
		return true, nil
	}
	if t := strings.ToLower(sv.Text); strings.Contains(t, "fail") || strings.Contains(t, "error") {
		return false, fmt.Errorf("Lexis+ delivery job %s failed: %s%s", jobID, sv.Text, s.deliveryFailureDetail(ctx, jobID))
	}
	return false, nil
}

// pollJobRecord reads the job-detail record. Done once downloadUri is present.
func (s *lexisSession) pollJobRecord(ctx context.Context, jobID string) ([]byte, bool, error) {
	jb, _, err := s.do(ctx, "GET", "/f/delivery/"+jobID, nil, nil, "")
	if err != nil {
		return nil, false, err
	}
	var d struct {
		DownloadURI string          `json:"downloadUri"`
		Msg         json.RawMessage `json:"courierJobStatusMsg"`
	}
	if json.Unmarshal(jb, &d) != nil {
		return nil, false, fmt.Errorf("Lexis+ delivery job %s returned an unreadable job record: %s", jobID, snippet(jb))
	}
	if d.DownloadURI != "" {
		return jb, true, nil
	}
	if m := strings.ToLower(string(d.Msg)); strings.Contains(m, "fail") || strings.Contains(m, "error") {
		return nil, false, fmt.Errorf("Lexis+ delivery job %s failed:%s", jobID, s.deliveryFailureDetail(ctx, jobID))
	}
	return nil, false, nil
}

func (s *lexisSession) deliveryFailureDetail(ctx context.Context, jobID string) string {
	jb, _, err := s.do(ctx, "GET", "/f/delivery/"+jobID, nil, nil, "")
	if err != nil {
		return ""
	}
	var d struct {
		Msg    json.RawMessage `json:"courierJobStatusMsg"`
		Reason json.RawMessage `json:"reasonCode"`
		Items  []struct {
			Text json.RawMessage `json:"itemStatusText"`
		} `json:"courierItem"`
	}
	_ = json.Unmarshal(jb, &d)
	detail := fmt.Sprintf(" (msg=%s reason=%s", d.Msg, d.Reason)
	if len(d.Items) > 0 {
		detail += fmt.Sprintf(" item=%s", d.Items[0].Text)
	}
	return detail + ")"
}

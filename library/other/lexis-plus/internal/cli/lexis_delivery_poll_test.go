package cli

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// fakeLexis serves the delivery addresses. statusGone makes /status return 404
// (Lexis+ as of December 2026); readyAfter is how many job-record reads pass
// before downloadUri appears.
func fakeLexis(t *testing.T, statusGone bool, readyAfter int, failMsg string) (*lexisSession, *int) {
	t.Helper()
	reads := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/status"):
			if statusGone {
				http.NotFound(w, r)
				return
			}
			fmt.Fprint(w, `{"status":6,"statusText":"Success"}`)
		case strings.HasPrefix(r.URL.Path, "/f/delivery/"):
			reads++
			if failMsg != "" {
				fmt.Fprintf(w, `{"jobId":"7","courierJobStatusMsg":%q}`, failMsg)
				return
			}
			if reads > readyAfter {
				fmt.Fprint(w, `{"jobId":"7","courierJobStatus":6,"downloadUri":"/ss/abc123"}`)
				return
			}
			fmt.Fprint(w, `{"jobId":"7","courierJobStatus":2,"downloadUri":""}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return &lexisSession{cookie: "c=1", http: srv.Client(), base: srv.URL}, &reads
}

func TestWaitForDeliveryFallsBackWhenStatusAddressIs404(t *testing.T) {
	s, reads := fakeLexis(t, true, 2, "")
	jb, err := s.waitForDelivery(context.Background(), "7", time.Millisecond)
	if err != nil {
		t.Fatalf("want fallback to job record, got error: %v", err)
	}
	if !strings.Contains(string(jb), "/ss/abc123") {
		t.Fatalf("want job record with downloadUri, got %s", jb)
	}
	if *reads != 3 {
		t.Fatalf("want 3 job-record reads, got %d", *reads)
	}
}

func TestWaitForDeliveryStillUsesStatusAddressWhenPresent(t *testing.T) {
	s, _ := fakeLexis(t, false, 0, "")
	jb, err := s.waitForDelivery(context.Background(), "7", time.Millisecond)
	if err != nil || !strings.Contains(string(jb), "downloadUri") {
		t.Fatalf("got %s, %v", jb, err)
	}
}

func TestWaitForDeliveryReportsFailedJob(t *testing.T) {
	s, _ := fakeLexis(t, true, 0, "Job failed to render")
	_, err := s.waitForDelivery(context.Background(), "7", time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "failed") {
		t.Fatalf("want failure error, got %v", err)
	}
}

func TestWaitForDeliveryGivesUp(t *testing.T) {
	s, _ := fakeLexis(t, true, 1<<30, "")
	_, err := s.waitForDelivery(context.Background(), "7", time.Microsecond)
	if err == nil || !strings.Contains(err.Error(), "did not finish") {
		t.Fatalf("want timeout error, got %v", err)
	}
}

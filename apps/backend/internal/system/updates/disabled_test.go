package updates

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/gin-gonic/gin"
	"testing"
)

func TestDisabledUpdatesNeverReachUpstream(t *testing.T) {
	ctx := context.Background()
	// No DB: a disabled service must neither read stale upstream state nor
	// persist fresh state, and must not inspect any installation metadata.
	s := NewService(nil, "0.1.0", nil, nil, WithUpdatesDisabled())
	s.SetFetcher(func(context.Context) (string, string, error) {
		t.Error("unexpected upstream fetch")
		return "", "", errors.New("unexpected fetch")
	})
	s.StartPoller(ctx)
	defer s.StopPoller()
	if s.pollerStarted {
		t.Fatal("disabled poller started")
	}
	got, err := s.Get(ctx)
	if err != nil || got.Current != "0.1.0" || got.DisabledReason == "" ||
		got.UpdateAvailable || got.ChannelEditable || got.ApplySupported ||
		got.Latest != "" || got.LatestURL != "" || len(got.ManualCommands) != 0 {
		t.Fatalf("unexpected disabled response: %+v, %v", got, err)
	}
	if _, err := s.Check(ctx); !errors.Is(err, ErrUpdatesDisabled) {
		t.Fatalf("Check: %v", err)
	}
	if _, err := s.SelectChannel(ctx, "nightly"); !errors.Is(err, ErrUpdatesDisabled) {
		t.Fatalf("SelectChannel: %v", err)
	}
	if _, err := s.Apply(ctx, "UPDATE", "999.0.0"); !errors.Is(err, ErrUpdatesDisabled) {
		t.Fatalf("Apply: %v", err)
	}
	if _, err := s.fetchAndPersist(ctx); !errors.Is(err, ErrUpdatesDisabled) {
		t.Fatalf("fetchAndPersist: %v", err)
	}
}

func TestDisabledUpdatesHTTP(t *testing.T) {
	svc := NewService(nil, "0.1.0", nil, nil, WithUpdatesDisabled())
	router := gin.New()
	router.GET("/updates", HandleGet(svc))
	router.POST("/updates/check", HandleCheck(svc))
	router.PATCH("/updates/channel", HandleSetChannel(svc))
	router.POST("/updates/apply", HandleApply(svc))
	for _, tc := range []struct {
		method, path, body string
		status             int
	}{
		{http.MethodGet, "/updates", "", http.StatusOK},
		{http.MethodPost, "/updates/check", "", http.StatusConflict},
		{http.MethodPatch, "/updates/channel", `{"channel":"nightly"}`, http.StatusConflict},
		{http.MethodPost, "/updates/apply", `{"confirm":"UPDATE","target_version":"9.9.9"}`, http.StatusConflict},
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)))
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), "AideWell does not use Kandev updates") {
			t.Fatalf("%s %s: status %d, body %s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}
}

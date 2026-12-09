package tests

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"tests/helpers"

	"github.com/roadrunner-server/pool/v2/payload"
	"github.com/roadrunner-server/pool/v2/pool"
	staticPool "github.com/roadrunner-server/pool/v2/pool/static_pool"
	"github.com/roadrunner-server/server/v6"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	workerDirectLogMsg = "worker-direct"
	workerPoolLogMsg   = "worker-pool-stderr"
)

type workerLogDriver struct {
	wf Server
}

func (d *workerLogDriver) Init(wf Server) error {
	d.wf = wf
	return nil
}

func (d *workerLogDriver) Serve() chan error {
	return make(chan error, 1)
}

func (d *workerLogDriver) Stop(context.Context) error {
	return nil
}

type captureHandler struct {
	mu      sync.Mutex
	entries []string
}

func (h *captureHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h *captureHandler) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.entries = append(h.entries, r.Message)
	return nil
}

func (h *captureHandler) WithAttrs([]slog.Attr) slog.Handler { return h }

func (h *captureHandler) WithGroup(string) slog.Handler { return h }

func (h *captureHandler) hasMessage(substr string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, entry := range h.entries {
		if strings.Contains(entry, substr) {
			return true
		}
	}
	return false
}

type workerLogCase struct {
	name               string
	useTCP             bool
	workerMode         string
	omitWorkerChannel  bool
	usePoolWithOptions bool
	overridePoolLogger bool
	checkNewWorker     bool
}

func assertAllJSONLines(t *testing.T, content string, wantLogger string) []map[string]any {
	t.Helper()

	var records []map[string]any
	for line := range strings.SplitSeq(strings.TrimSpace(content), "\n") {
		if line == "" {
			continue
		}
		var rec map[string]any
		require.NoErrorf(t, json.Unmarshal([]byte(line), &rec), "line is not valid JSON: %s", line)
		if wantLogger != "" {
			assert.Equal(t, wantLogger, rec["logger"])
			assert.NotEmpty(t, rec["level"])
		} else {
			assert.NotContains(t, rec, "logger")
		}
		records = append(records, rec)
	}
	require.NotEmpty(t, records)
	return records
}

func writeWorkerLogConfig(t *testing.T, workerScript string, tc workerLogCase) (string, string, string) {
	t.Helper()

	dir := t.TempDir()
	baseLogPath := filepath.Join(dir, "base.log")
	serverLogPath := filepath.Join(dir, "server.log")
	workerLogPath := filepath.Join(dir, "worker.log")
	cfgPath := filepath.Join(dir, ".rr.yaml")

	relay := "pipes"
	if tc.useTCP {
		var lc net.ListenConfig
		ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
		require.NoError(t, err)
		relay = "tcp://" + ln.Addr().String()
		require.NoError(t, ln.Close())
	}

	serverMode := "production"
	if tc.omitWorkerChannel {
		serverMode = "raw"
	}

	workerChannelCfg := ""
	if !tc.omitWorkerChannel {
		workerChannelCfg = fmt.Sprintf(`    worker:
      mode: %s
      level: info
      output:
        - %q
`, tc.workerMode, filepath.ToSlash(workerLogPath))
	}

	cfgYAML := fmt.Sprintf(`version: "3"

server:
  command: ["php", %q]
  relay: %q

logs:
  mode: production
  level: warn
  output:
    - %q
  channels:
    server:
      mode: %s
      level: info
      output:
        - %q
%s`, filepath.ToSlash(workerScript), relay, filepath.ToSlash(baseLogPath), serverMode, filepath.ToSlash(serverLogPath), workerChannelCfg)

	require.NoError(t, os.WriteFile(cfgPath, []byte(cfgYAML), 0o600))
	return cfgPath, serverLogPath, workerLogPath
}

func runNewWorkerStderrCheck(t *testing.T, wf Server) {
	t.Helper()

	w, err := wf.NewWorker(t.Context(), nil)
	require.NoError(t, err)
	waitDone := make(chan error, 1)
	go func() { waitDone <- w.Wait() }()

	rsp, err := w.Exec(t.Context(), &payload.Payload{Body: []byte(workerDirectLogMsg)})
	require.NoError(t, err)
	require.Equal(t, []byte("ok"), rsp.Body)
	require.NoError(t, w.Stop())
	require.NoError(t, <-waitDone)
}

func createWorkerLogPool(t *testing.T, wf Server, tc workerLogCase, customHandler *captureHandler) *staticPool.Pool {
	t.Helper()

	poolCfg := &pool.Config{
		NumWorkers:      1,
		MaxJobs:         10,
		AllocateTimeout: 10 * time.Second,
		DestroyTimeout:  10 * time.Second,
	}

	switch {
	case tc.overridePoolLogger:
		p, err := wf.NewPoolWithOptions(
			t.Context(),
			poolCfg,
			nil,
			nil,
			staticPool.WithStderrLogger(slog.New(customHandler)),
		)
		require.NoError(t, err)
		return p
	case tc.usePoolWithOptions:
		p, err := wf.NewPoolWithOptions(
			t.Context(),
			poolCfg,
			nil,
			nil,
			staticPool.WithQueueSize(10),
		)
		require.NoError(t, err)
		return p
	default:
		p, err := wf.NewPool(t.Context(), poolCfg, nil, nil)
		require.NoError(t, err)
		return p
	}
}

func waitForWorkerLogOutput(t *testing.T, tc workerLogCase, serverLogPath, workerLogPath string, customHandler *captureHandler) {
	t.Helper()

	switch {
	case tc.overridePoolLogger:
		require.Eventually(t, func() bool {
			return customHandler.hasMessage(workerPoolLogMsg)
		}, 5*time.Second, 10*time.Millisecond)
	case tc.omitWorkerChannel:
		require.Eventually(t, func() bool {
			data, readErr := os.ReadFile(serverLogPath)
			return readErr == nil && strings.Contains(string(data), workerPoolLogMsg)
		}, 5*time.Second, 10*time.Millisecond)
	case tc.workerMode != "off":
		require.Eventually(t, func() bool {
			data, readErr := os.ReadFile(workerLogPath)
			if readErr != nil {
				return false
			}
			s := string(data)
			if tc.checkNewWorker && !strings.Contains(s, workerDirectLogMsg) {
				return false
			}
			return strings.Contains(s, workerPoolLogMsg)
		}, 5*time.Second, 10*time.Millisecond)
	}
}

func assertWorkerLogFiles(t *testing.T, tc workerLogCase, serverLogPath, workerLogPath string, customHandler *captureHandler) {
	t.Helper()

	serverData, err := os.ReadFile(serverLogPath)
	require.NoError(t, err)
	serverText := string(serverData)
	assert.Contains(t, serverText, "destroy signal received")

	workerData, workerReadErr := os.ReadFile(workerLogPath)
	if workerReadErr != nil {
		require.ErrorIs(t, workerReadErr, os.ErrNotExist)
	}
	workerText := string(workerData)

	switch {
	case tc.omitWorkerChannel:
		assert.Contains(t, serverText, workerPoolLogMsg)
		assert.Empty(t, workerText)
	case tc.workerMode == "off":
		assertAllJSONLines(t, serverText, server.PluginName)
		assert.NotContains(t, serverText, workerPoolLogMsg)
		assert.Empty(t, workerText)
	case tc.overridePoolLogger:
		assertAllJSONLines(t, serverText, server.PluginName)
		assert.NotContains(t, serverText, workerPoolLogMsg)
		assert.NotContains(t, workerText, workerPoolLogMsg)
		assert.True(t, customHandler.hasMessage(workerPoolLogMsg))
	default:
		assertAllJSONLines(t, serverText, server.PluginName)
		assert.NotContains(t, serverText, workerPoolLogMsg)
		assert.NotContains(t, serverText, workerDirectLogMsg)

		records := assertAllJSONLines(t, workerText, "")
		assert.NotContains(t, workerText, "destroy signal received")
		assert.Contains(t, workerText, workerPoolLogMsg)
		if tc.checkNewWorker {
			assert.Contains(t, workerText, workerDirectLogMsg)
		}
		assert.Equal(t, "ERROR", records[0]["status"])
	}
}

func TestWorkerLogChannel(t *testing.T) {
	workerScript, err := filepath.Abs("php_test_files/stderr.php")
	require.NoError(t, err)

	cases := []workerLogCase{
		{
			name:           "pipes separates server production and worker raw",
			workerMode:     "raw",
			checkNewWorker: true,
		},
		{
			name:       "tcp separates server production and worker raw",
			useTCP:     true,
			workerMode: "raw",
		},
		{
			name:              "pipes omits worker channel falls back to server",
			omitWorkerChannel: true,
		},
		{
			name:       "pipes worker channel off silences worker stderr",
			workerMode: "off",
		},
		{
			name:               "NewPoolWithOptions keeps worker channel with other options",
			workerMode:         "raw",
			usePoolWithOptions: true,
		},
		{
			name:               "NewPoolWithOptions caller overrides worker channel",
			workerMode:         "raw",
			usePoolWithOptions: true,
			overridePoolLogger: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfgPath, serverLogPath, workerLogPath := writeWorkerLogConfig(t, workerScript, tc)

			drv := &workerLogDriver{}
			stop := helpers.Start(t, cfgPath, []any{&server.Plugin{}, drv})

			if tc.checkNewWorker {
				runNewWorkerStderrCheck(t, drv.wf)
			}

			customHandler := &captureHandler{}
			p := createWorkerLogPool(t, drv.wf, tc, customHandler)

			rs, execErr := p.Exec(t.Context(), &payload.Payload{Body: []byte(workerPoolLogMsg)}, make(chan struct{}))
			require.NoError(t, execErr)
			resp := <-rs
			require.NoError(t, resp.Error())
			require.Equal(t, []byte("ok"), resp.Body())

			waitForWorkerLogOutput(t, tc, serverLogPath, workerLogPath, customHandler)

			p.Destroy(t.Context())
			stop()

			assertWorkerLogFiles(t, tc, serverLogPath, workerLogPath, customHandler)
		})
	}
}

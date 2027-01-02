package telemetry

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/clocktower/clocktower/internal/api"
)

var extraFixedNow = time.Date(2026, 12, 28, 21, 35, 0, 0, time.UTC)

func extraFixturePath() string {
	return filepath.Join("..", "..", "..", "fixtures", "telemetry", "host-metrics-extra.json")
}

func baseJSONPath() string {
	return filepath.Join("..", "..", "..", "fixtures", "telemetry", "host-metrics.json")
}

func TestExtraMergeWithFallbackJSON(t *testing.T) {
	p := NewTelemetryProvider(TelemetryOptions{
		TelemetryJSONPath: baseJSONPath(),
		ExtraJSONPath:     extraFixturePath(),
		Now:               func() time.Time { return extraFixedNow },
	})
	resp := p.GetTelemetry(context.Background())
	if resp.SourceState != api.SourceStateOk || len(resp.DegradedReasons) != 0 {
		t.Fatalf("core vitals degraded: %q %v", resp.SourceState, resp.DegradedReasons)
	}
	if resp.SmartDisks == nil || len(*resp.SmartDisks) != 2 {
		t.Fatalf("expected 2 smart disks, got %+v", resp.SmartDisks)
	}
	d0 := (*resp.SmartDisks)[0]
	if d0.Device != "/dev/sda" || d0.Health != api.SmartDiskHealthPassed || d0.TempBand == nil || *d0.TempBand != api.Cool {
		t.Errorf("unexpected disk 0: %+v", d0)
	}
	d1 := (*resp.SmartDisks)[1]
	if d1.Health != api.SmartDiskHealthWarning || d1.TempBand == nil || *d1.TempBand != api.Warm {
		t.Errorf("unexpected disk 1: %+v", d1)
	}
	if resp.Gpu == nil || resp.Gpu.UtilizationPercent == nil || *resp.Gpu.UtilizationPercent != 12.5 {
		t.Fatalf("unexpected gpu: %+v", resp.Gpu)
	}
	if resp.Gpu.TempBand == nil || *resp.Gpu.TempBand != api.Cool {
		t.Errorf("unexpected gpu band: %v", resp.Gpu.TempBand)
	}
}

func TestExtraMergeWithDirectMode(t *testing.T) {
	proc := t.TempDir()
	mustWrite(t, filepath.Join(proc, "stat"), "cpu  100 0 100 800 0 0 0 0\n")
	mustWrite(t, filepath.Join(proc, "meminfo"), "MemTotal: 1000 kB\nMemAvailable: 500 kB\n")
	mustWrite(t, filepath.Join(proc, "uptime"), "100.0 1.0\n")
	p := NewTelemetryProvider(TelemetryOptions{
		ProcPath:          proc,
		StorageProbePath:  t.TempDir(),
		ThermalPath:       t.TempDir(),
		HwmonPath:         t.TempDir(),
		NetStatsPath:      t.TempDir(),
		CPUSampleInterval: -1,
		ExtraJSONPath:     extraFixturePath(),
		Now:               func() time.Time { return extraFixedNow },
	})
	resp := p.GetTelemetry(context.Background())
	if resp.SmartDisks == nil || resp.Gpu == nil {
		t.Fatalf("expected extra merge in direct mode: %+v", resp)
	}
}

func TestExtraGracefulDegradation(t *testing.T) {
	dir := t.TempDir()
	stalePath := filepath.Join(dir, "stale.json")
	mustWrite(t, stalePath, `{"collectedAt":"2026-12-28T10:00:00Z","gpu":{"utilizationPercent":5}}`)
	malformedPath := filepath.Join(dir, "bad.json")
	mustWrite(t, malformedPath, `{not json`)
	noTimePath := filepath.Join(dir, "notime.json")
	mustWrite(t, noTimePath, `{"gpu":{"utilizationPercent":5}}`)
	bigPath := filepath.Join(dir, "big.json")
	big := make([]byte, maxTelemetryJSONBytes+10)
	for i := range big {
		big[i] = ' '
	}
	mustWriteBytes(t, bigPath, big)

	cases := map[string]string{
		"missing":   filepath.Join(dir, "nope.json"),
		"stale":     stalePath,
		"malformed": malformedPath,
		"no time":   noTimePath,
		"oversized": bigPath,
		"unset":     "",
	}
	for name, path := range cases {
		t.Run(name, func(t *testing.T) {
			p := NewTelemetryProvider(TelemetryOptions{
				TelemetryJSONPath: baseJSONPath(),
				ExtraJSONPath:     path,
				Now:               func() time.Time { return extraFixedNow },
			})
			resp := p.GetTelemetry(context.Background())
			if resp.SourceState != api.SourceStateOk || len(resp.DegradedReasons) != 0 {
				t.Errorf("core vitals must be unaffected: %q %v", resp.SourceState, resp.DegradedReasons)
			}
			if resp.SmartDisks != nil || resp.Gpu != nil {
				t.Errorf("expected nil extras, got %+v %+v", resp.SmartDisks, resp.Gpu)
			}
		})
	}
}

func TestExtraInlineFieldsInFallbackJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "full.json")
	mustWrite(t, path, `{"collectedAt":"2026-12-28T21:30:00Z","cpuPercent":5,
"smartDisks":[{"device":"/dev/sdb","health":"FAILED","tempCelsius":60,"wearPercent":250},{"device":"  "}],
"gpu":{"label":"iGPU","utilizationPercent":150,"tempCelsius":80}}`)
	p := NewTelemetryProvider(TelemetryOptions{
		TelemetryJSONPath: path,
		Now:               func() time.Time { return extraFixedNow },
	})
	resp := p.GetTelemetry(context.Background())
	if resp.SmartDisks == nil || len(*resp.SmartDisks) != 1 {
		t.Fatalf("expected 1 valid disk, got %+v", resp.SmartDisks)
	}
	d := (*resp.SmartDisks)[0]
	if d.Health != api.SmartDiskHealthFailed || *d.TempBand != api.Hot || d.WearPercent == nil || *d.WearPercent != 100 {
		t.Errorf("unexpected normalization: %+v", d)
	}
	if resp.Gpu == nil || *resp.Gpu.UtilizationPercent != 100 || *resp.Gpu.TempBand != api.Hot {
		t.Errorf("unexpected gpu: %+v", resp.Gpu)
	}
}

func TestExtraConcurrentReads(t *testing.T) {
	p := NewTelemetryProvider(TelemetryOptions{
		TelemetryJSONPath: baseJSONPath(),
		ExtraJSONPath:     extraFixturePath(),
		Now:               func() time.Time { return extraFixedNow },
	})
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if resp := p.GetTelemetry(context.Background()); resp.SmartDisks == nil {
				t.Error("expected smart disks")
			}
		}()
	}
	wg.Wait()
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	mustWriteBytes(t, path, []byte(content))
}

func mustWriteBytes(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

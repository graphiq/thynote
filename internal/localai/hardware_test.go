package localai

import (
	"context"
	"testing"
)

// Calibration: an RTX 3060 Laptop (6 GB, 16 GB RAM) ran qwen3:8b (5.2 GB)
// 70% on the GPU at 4K and 63% at 8K. The estimate should be close.
func TestEstimateMatchesMeasuredSplit(t *testing.T) {
	hw := Hardware{VRAM: 6144 << 20, RAM: 16 * gb} // nvidia-smi: 6144 MiB
	for _, c := range []struct {
		ctx      int
		measured float64
	}{{4096, 0.70}, {8192, 0.63}} {
		f := Estimate(hw, ParseSize("5.2 GB"), c.ctx)
		if f.Level != "split" || f.GPUShare < c.measured-0.04 || f.GPUShare > c.measured+0.04 {
			t.Errorf("ctx %d: %s %.2f, measured %.2f", c.ctx, f.Level, f.GPUShare, c.measured)
		}
	}
	if f := Estimate(hw, ParseSize("2.0 GB"), 8192); f.Level != "gpu" {
		t.Errorf("llama3.2 should fit: %+v", f)
	}
	if f := Estimate(Hardware{RAM: 8 * gb}, ParseSize("40 GB"), 8192); f.Level != "too_big" {
		t.Errorf("a 40 GB model on 8 GB: %+v", f)
	}
	if f := Estimate(Hardware{RAM: 16 * gb}, ParseSize("2.0 GB"), 4096); f.Level != "cpu" {
		t.Errorf("no GPU: %+v", f)
	}
}

func TestDetectHardwareOnThisMachine(t *testing.T) {
	hw := DetectHardware(context.Background())
	t.Logf("%+v (VRAM %.1f GB, RAM %.1f GB)", hw, float64(hw.VRAM)/(1<<30), float64(hw.RAM)/(1<<30))
	if hw.RAM == 0 || hw.Cores == 0 {
		t.Fatalf("nothing detected: %+v", hw)
	}
}

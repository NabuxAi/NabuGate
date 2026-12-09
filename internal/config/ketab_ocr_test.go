package config

import "testing"

func TestShippedKetabOCRIsLocalOnly(t *testing.T) {
	t.Setenv("KETABOCR_BASE_URL", "http://ketabocr:8000/v1")
	for _, path := range []string{"../../config.default.yaml", "../../config.example.yaml"} {
		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		p, ok := cfg.Providers["ketabocr"]
		if !ok || p.Type != "openai" || p.Passthrough || p.BaseURL != "http://ketabocr:8000/v1" {
			t.Fatalf("%s: unexpected Ketab OCR provider: %+v", path, p)
		}
		r, ok := cfg.Models["nabu-ocr-fa"]
		if !ok || r.Primary.Provider != "ketabocr" || r.Primary.Model != "ketab-ocr" || len(r.Fallback) != 0 {
			t.Fatalf("%s: unexpected Persian OCR route: %+v", path, r)
		}
		adapters, warnings := cfg.BuildAdapters()
		if adapters["ketabocr"] == nil {
			t.Fatalf("%s: provider not built: %v", path, warnings)
		}
		t.Setenv("KETABOCR_BASE_URL", "")
		disabled, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		a, _ := disabled.BuildAdapters()
		if a["ketabocr"] != nil {
			t.Fatalf("%s: unset upstream must disable provider", path)
		}
		t.Setenv("KETABOCR_BASE_URL", "http://ketabocr:8000/v1")
	}
}

// modelbench evaluates only explicitly free or local configured candidates.
// It uses the same adapter path as the gateway, without touching live routing,
// customer balances, journals, message history or project credentials.
package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"nabugate/internal/config"
	"nabugate/internal/provider"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

type result struct {
	Provider string  `json:"provider"`
	Model    string  `json:"model"`
	Task     string  `json:"task"`
	Seconds  float64 `json:"seconds"`
	Output   string  `json:"output,omitempty"`
	Error    string  `json:"error,omitempty"`
	Correct  *bool   `json:"correct,omitempty"`
}

var printMu sync.Mutex

func report(r result) {
	printMu.Lock()
	defer printMu.Unlock()
	b, _ := json.Marshal(r)
	fmt.Println(string(b))
}
func chat(p string, a provider.Adapter, m, task, prompt string, raw map[string]json.RawMessage, check func(string) bool) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	max := 2048
	temp := 0.0
	start := time.Now()
	res, e := a.Chat(ctx, provider.ChatRequest{Model: m, Messages: []provider.Message{{Role: "user", Content: prompt}}, Raw: raw, MaxTokens: &max, Temperature: &temp})
	r := result{Provider: p, Model: m, Task: task, Seconds: time.Since(start).Seconds()}
	if e != nil {
		r.Error = classify(e)
		report(r)
		return false
	}
	r.Output = res.Content
	if strings.TrimSpace(res.Content) == "" {
		r.Error = "empty completion"
	}
	if check != nil {
		v := check(res.Content)
		r.Correct = &v
	}
	report(r)
	return strings.TrimSpace(res.Content) != ""
}
func classify(e error) string {
	// Avoid echoing arbitrary provider bodies, which can contain account data.
	s := strings.ToLower(e.Error())
	for _, v := range []string{"status 400", "status 401", "status 403", "status 404", "status 424", "status 429", "status 402", "status 500", "status 502", "status 503", "deadline exceeded", "empty completion", "context size"} {
		if strings.Contains(s, v) {
			return v
		}
	}
	return "upstream request failed"
}
func norm(s string) string {
	return strings.NewReplacer("-", "", "_", "", "/", "", ".", "", " ", "", ":", "").Replace(strings.ToLower(s))
}
func matches(ids []string, patterns []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, id := range ids {
		n := norm(id)
		for _, p := range patterns {
			if strings.HasSuffix(n, p) && !seen[id] {
				out = append(out, id)
				seen[id] = true
				break
			}
		}
	}
	sort.Strings(out)
	return out
}
func exactJSON(s string, expected map[string]any) bool {
	var got map[string]any
	if json.Unmarshal([]byte(s), &got) != nil {
		return false
	}
	for k, v := range expected {
		a, _ := json.Marshal(got[k])
		b, _ := json.Marshal(v)
		if string(a) != string(b) {
			return false
		}
	}
	return true
}
func analyzePrompt() (string, map[string]any) {
	var b strings.Builder
	b.WriteString("Return strict JSON only: net_revenue,total_cost,profit,eligible_ids,decision,reason. Analyze these fictional orders: ")
	type row struct {
		id string
		p  int
	}
	var eligible []row
	nr, cost, count := 0, 0, 0
	for i := 0; i < 24; i++ {
		id := fmt.Sprintf("O%02d", i+1)
		sale := 100 + i*10
		refund := 0
		if i%4 == 0 {
			refund = 20
		}
		c := 60 + i*5
		status := "paid"
		if i%5 == 0 {
			status = "cancelled"
		}
		fmt.Fprintf(&b, "Order %s: sale=%d, refund=%d, cost=%d, status=%s. ", id, sale, refund, c, status)
		if status == "paid" {
			count++
			nr += sale - refund
			cost += c
			p := sale - refund - c
			if p >= 90 {
				eligible = append(eligible, row{id, p})
			}
		}
	}
	sort.Slice(eligible, func(i, j int) bool {
		if eligible[i].p == eligible[j].p {
			return eligible[i].id < eligible[j].id
		}
		return eligible[i].p > eligible[j].p
	})
	ids := []string{}
	for _, r := range eligible {
		ids = append(ids, r.id)
	}
	b.WriteString("Exclude cancelled orders entirely. net_revenue=sum(sale-refund), total_cost=sum(cost), profit=net_revenue-total_cost. eligible_ids are paid orders with individual profit >=90 ordered descending by profit, ties by ascending id. decision=scale only if aggregate margin >=0.40 and >=15 paid orders, otherwise hold. No Markdown.")
	decision := "hold"
	if float64(nr-cost)/float64(nr) >= 0.4 && count >= 15 {
		decision = "scale"
	}
	return b.String(), map[string]any{"net_revenue": nr, "total_cost": cost, "profit": nr - cost, "eligible_ids": ids, "decision": decision}
}
func textSuite(p string, a provider.Adapter, m string) {
	translate := "Translate this legal text into natural Persian, keeping every condition, number and identifier. No other text. The tenant must pay OMR 440 by 31 December 2026 unless the landlord has confirmed the repair in writing. The deposit of OMR 880 is refundable, except for documented damage; ordinary wear is excluded. A delay of 48 hours does not automatically terminate agreement SH-17. The manager may, but is not obliged to, grant an extension. The offer is subject to final approval and does not guarantee an 8.8% annual return."
	chat(p, a, m, "translation_fa", translate, nil, nil)
	chat(p, a, m, "translation_ar", strings.Replace(translate, "Persian", "Arabic", 1), nil, nil)
	prompt, expected := analyzePrompt()
	chat(p, a, m, "analysis_json_decision", prompt, nil, func(s string) bool { return exactJSON(s, expected) })
	prompt2 := "Return JSON only, keys recommended, rejected, reason. Choose among fictional vendors A=quality 87/100, latency 12s, monthly cost 60; B=quality 93, latency 18s, cost 70; C=quality 91, latency 8s, cost 95; D=quality 86, latency 7s, cost 40. Hard constraints quality >=90, latency <=20s, cost <=80. Recommend one eligible vendor; rejected must be array of ineligible IDs sorted alphabetically. Do not invent factors."
	chat(p, a, m, "recommendation", prompt2, nil, func(s string) bool {
		return exactJSON(s, map[string]any{"recommended": "B", "rejected": []string{"A", "C", "D"}})
	})
}
func visionSuite(p string, a provider.Adapter, m string) {
	im := image.NewRGBA(image.Rect(0, 0, 320, 240))
	draw.Draw(im, im.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	for _, x := range []int{20, 110, 200} {
		draw.Draw(im, image.Rect(x, 30, x+50, 80), image.NewUniform(color.RGBA{R: 220, A: 255}), image.Point{}, draw.Src)
	}
	for _, x := range []int{20, 110} {
		draw.Draw(im, image.Rect(x, 130, x+50, 180), image.NewUniform(color.RGBA{B: 220, A: 255}), image.Point{}, draw.Src)
	}
	var buf bytes.Buffer
	png.Encode(&buf, im)
	prompt := "Count the red and blue squares. Which color is on the upper row? Return only JSON keys red,blue,upper."
	messages, _ := json.Marshal([]map[string]any{{"role": "user", "content": []map[string]any{{"type": "text", "text": prompt}, {"type": "image_url", "image_url": map[string]string{"url": "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())}}}}})
	raw := map[string]json.RawMessage{"messages": messages, "max_tokens": json.RawMessage("256"), "temperature": json.RawMessage("0")}
	chat(p, a, m, "vision", prompt, raw, func(s string) bool { return exactJSON(s, map[string]any{"red": 3, "blue": 2, "upper": "red"}) })
}
func main() {
	path := flag.String("config", "/app/config.yaml", "gateway config path")
	audioPath := flag.String("audio", "", "optional synthetic WAV fixture")
	focused := flag.Bool("focused", false, "test the exact Omni and Whisper IDs not covered in the first run")
	flag.Parse()
	cfg, err := config.Resolve(*path)
	if err != nil {
		fmt.Println("CONFIG_ERROR")
		os.Exit(1)
	}
	adapters, _ := cfg.BuildAdapters()
	p, ok := adapters["parspack"]
	if !ok {
		fmt.Println("PARSPACK_NOT_CONFIGURED")
		return
	}
	ids := []string{}
	if l, ok := p.(provider.ModelLister); ok {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		var e error
		ids, e = l.ListModels(ctx)
		cancel()
		if e != nil {
			fmt.Println("CATALOG_ERROR", classify(e))
		} else {
			fmt.Println("CATALOG_COUNT", len(ids))
		}
	}
	// The list is restricted to the free model names supplied by the operator.
	candidates := []string{"stealth/crouton-alpha", "stealth/space-bunny-alpha", "poolside/laguna-xs.2", "poolside/laguna-m.1", "inclusionai/ling-3.1-flash", "nvidia/nemotron-3-nano-omni-30b-a3b-reasoning", "nvidia/nemotron-nano-12b-v2-vl", "nvidia/nemotron-nano-9b-v2", "google/gemma-3n-e2b-it"}

	if *focused {
		candidates = []string{"nvidia/nemotron-3-nano-omni-30b-a3b-reasoning"}
	}
	var wg sync.WaitGroup
	sem := make(chan struct{}, 2)
	for _, m := range candidates {
		m := m
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if chat("parspack", p, m, "availability", "Reply with exactly READY.", nil, func(s string) bool { return strings.EqualFold(strings.TrimSpace(s), "READY") }) {
				if !*focused {
					textSuite("parspack", p, m)
				}
				if n := norm(m); strings.Contains(n, "omni") || strings.Contains(n, "12b") || strings.Contains(n, "gemma") {
					visionSuite("parspack", p, m)
				}
			}
		}()
	}
	if a, ok := adapters["ollama"]; ok && !*focused {
		wg.Add(1)
		go func() { defer wg.Done(); textSuite("ollama", a, "qwen3.5:4b"); visionSuite("ollama", a, "qwen3.5:4b") }()
	}
	if *audioPath != "" {
		if clip, e := os.ReadFile(*audioPath); e == nil && len(clip) <= 1000000 {
			stt := []string{"openai/gpt-transcribe", "openai/whisper-1"}
			if *focused {
				stt = []string{"openai/whisper-1"}
			}
			for _, m := range stt {
				m := m
				wg.Add(1)
				go func() {
					defer wg.Done()
					sem <- struct{}{}
					defer func() { <-sem }()
					a, ok := p.(provider.TranscriptionAdapter)
					if !ok {
						return
					}
					ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
					defer cancel()
					start := time.Now()
					res, e := a.Transcribe(ctx, provider.TranscriptionRequest{Model: m, Audio: clip, Filename: "synthetic.wav", Language: "en"})
					r := result{Provider: "parspack", Model: m, Task: "transcription", Seconds: time.Since(start).Seconds(), Output: res.Text}
					if e != nil {
						r.Error = classify(e)
					}
					report(r)
				}()
			}
		}
	}
	wg.Wait()
}

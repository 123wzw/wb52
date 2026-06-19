package crawler

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"

	"github.com/crawler/worker/internal/config"
	crawler "github.com/crawler/worker/proto"
)

type PhaseCallback func(taskID string, phase crawler.TaskPhase)

type Engine struct {
	cfg       *config.CrawlerConfig
	client    *http.Client
	onPhase   PhaseCallback
}

type Result struct {
	TaskID        string
	URL           string
	Success       bool
	HTTPStatus    int32
	Content       string
	ErrorMessage  string
	LatencyMs     int64
	ExtractedData map[string]string
	FollowedURLs  []string
}

func NewEngine(cfg *config.CrawlerConfig) *Engine {
	transport := &http.Transport{
		MaxIdleConns:        100,
		IdleConnTimeout:     90 * time.Second,
		DisableKeepAlives: false,
	}

	return &Engine{
		cfg: cfg,
		client: &http.Client{
			Timeout:   time.Duration(cfg.Timeout) * time.Second,
			Transport: transport,
		},
	}
}

func (e *Engine) Crawl(ctx context.Context, task *crawler.Task) *Result {
	start := time.Now()
	result := &Result{
		TaskID:  task.GetId(),
		URL:      task.GetUrl(),
		ExtractedData: make(map[string]string),
	}

	if !e.isAllowedDomain(task.GetUrl()) {
		result.Success = false
		result.ErrorMessage = "domain not allowed"
		result.LatencyMs = time.Since(start).Milliseconds()
		return result
	}

	req, err := http.NewRequestWithContext(ctx, "GET", task.GetUrl(), nil)
	if err != nil {
		result.Success = false
		result.ErrorMessage = fmt.Sprintf("create request: %v", err)
		result.LatencyMs = time.Since(start).Milliseconds()
		return result
	}

	req.Header.Set("User-Agent", e.cfg.UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")

	e.emitPhase(task.GetId(), crawler.TaskPhase_PHASE_DOWNLOADING)

	resp, err := e.client.Do(req)
	if err != nil {
		result.Success = false
		result.ErrorMessage = fmt.Sprintf("request failed: %v", err)
		result.LatencyMs = time.Since(start).Milliseconds()
		return result
	}
	defer resp.Body.Close()

	result.HTTPStatus = int32(resp.StatusCode)

	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		result.Success = false
		result.ErrorMessage = fmt.Sprintf("HTTP status: %d", resp.StatusCode)
		result.LatencyMs = time.Since(start).Milliseconds()
		return result
	}

	contentType := resp.Header.Get("Content-Type")
	if !strings.Contains(contentType, "text/html") && !strings.Contains(contentType, "application/xhtml") {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
		result.Success = true
		result.Content = string(body)
		result.LatencyMs = time.Since(start).Milliseconds()
		return result
	}

	doc, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
		result.Success = true
		result.Content = string(body)
		result.LatencyMs = time.Since(start).Milliseconds()
		return result
	}

	e.emitPhase(task.GetId(), crawler.TaskPhase_PHASE_PARSING)

	result.ExtractedData = e.extractData(doc)

	if e.cfg.FollowLinks {
		result.FollowedURLs = e.extractLinks(doc, task.GetUrl())
	}

	title := doc.Find("title").Text()
	if title != "" {
		result.ExtractedData["title"] = title
	}

	metaDesc, _ := doc.Find("meta[name=description]").Attr("content")
	if metaDesc != "" {
		result.ExtractedData["meta_description"] = metaDesc
	}

	body, _ := doc.Find("body").Text()
	if len(body) > 0 {
		if len(body) > 10000 {
			body = body[:10000]
		}
		result.Content = body
	}

	e.emitPhase(task.GetId(), crawler.TaskPhase_PHASE_WRITING)

	result.Success = true
	result.LatencyMs = time.Since(start).Milliseconds()
	return result
}

func (e *Engine) extractData(doc *goquery.Document) map[string]string {
	data := make(map[string]string)

	for i, pattern := range e.cfg.ExtractPatterns {
		selector := pattern
		doc.Find(selector).Each(func(_ int, s *goquery.Selection) {
			key := fmt.Sprintf("extract_%d", i)
			data[key] = strings.TrimSpace(s.Text())
		})
	}

	return data
}

func (e *Engine) extractLinks(doc *goquery.Document, baseURL string) []string {
	base, err := url.Parse(baseURL)
	if err != nil {
		return nil
	}

	var links []string
	seen := make(map[string]bool)

	doc.Find("a[href]").Each(func(_ int, s *goquery.Selection) {
		href, exists := s.Attr("href")
		if !exists {
			return
		}

		parsed, err := url.Parse(href)
		if err != nil {
			return
		}

		absolute := base.ResolveReference(parsed)
		absolute.Fragment = ""

		link := absolute.String()
		if !seen[link] {
			seen[link] = true
			if e.isAllowedDomain(link) {
				links = append(links, link)
			}
		}
	})

	return links
}

func (e *Engine) isAllowedDomain(rawURL string) bool {
	if len(e.cfg.AllowedDomains) == 0 {
		return true
	}

	parsed, err := url.Parse(rawURL)
	if err != nil {
		return false
	}

	host := parsed.Hostname()
	for _, domain := range e.cfg.AllowedDomains {
		matched, _ := regexp.MatchString(domain, []byte(host))
		if matched || strings.HasSuffix(host, domain) {
			return true
		}
	}

	return false
}

func (e *Engine) SetPhaseCallback(cb PhaseCallback) {
	e.onPhase = cb
}

func (e *Engine) emitPhase(taskID string, phase crawler.TaskPhase) {
	if e.onPhase != nil {
		e.onPhase(taskID, phase)
	}
}

func (e *Engine) Close() {
	e.client.CloseIdleConnections()
}

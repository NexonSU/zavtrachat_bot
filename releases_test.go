package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// The feed URL comes from the config (ZAVTRA_RELEASES_URL, default
// DefaultReleasesUrl), so the command can be pointed at a test server.
func TestReleases(t *testing.T) {
	bot, client := setupTestEnv(t)

	yesterday := time.Now().AddDate(0, 0, -1).Format("20060102")
	lastMonth := time.Now().AddDate(0, 0, -30).Format("20060102")
	feed := "BEGIN:VCALENDAR\n" +
		"BEGIN:VEVENT\nDTSTART:" + yesterday + "\nSUMMARY:Новая игра (PS5)\nEND:VEVENT\n" +
		"BEGIN:VEVENT\nDTSTART:" + lastMonth + "\nSUMMARY:Старая игра\nEND:VEVENT\n" +
		"END:VCALENDAR\n"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, feed)
	}))
	t.Cleanup(server.Close)
	Config.ReleasesUrl = server.URL

	if err := Releases(bot, testContext(bot, "/releases", testUser(42))); err != nil {
		t.Fatalf("Releases: %v", err)
	}

	texts := client.sentTexts()
	want := fmt.Sprintf("%v.%v.%v: Новая игра", yesterday[6:8], yesterday[4:6], yesterday[0:4])
	if len(texts) != 1 || !strings.Contains(texts[0], want) || strings.Contains(texts[0], "Старая игра") {
		t.Errorf("Releases sent %q, want %q and no event older than two days", texts, want)
	}
}

// A dead feed must produce a readable error, not an iCal parse failure.
func TestReleasesFeedError(t *testing.T) {
	bot, _ := setupTestEnv(t)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "cold start", http.StatusBadGateway)
	}))
	t.Cleanup(server.Close)
	Config.ReleasesUrl = server.URL

	err := Releases(bot, testContext(bot, "/releases", testUser(42)))
	if err == nil || !strings.Contains(err.Error(), "502") {
		t.Errorf("Releases err = %v, want the feed status", err)
	}
}

// ZAVTRA_PROXY is applied through httpClient(); the bare
// http.Get/http.Client calls used to ignore HTTPClientProxy entirely.
func TestHTTPClientUsesProxy(t *testing.T) {
	oldProxy := HTTPClientProxy
	t.Cleanup(func() { HTTPClientProxy = oldProxy })

	var mu sync.Mutex
	var seen string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = r.RequestURI
		mu.Unlock()
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(proxy.Close)

	proxyURL, err := url.Parse(proxy.URL)
	if err != nil {
		t.Fatalf("parse proxy url: %v", err)
	}
	HTTPClientProxy = func(*http.Request) (*url.URL, error) { return proxyURL, nil }

	resp, err := httpClient().Get("http://example.invalid/feed.ics")
	if err != nil {
		t.Fatalf("request through proxy: %v", err)
	}
	defer resp.Body.Close()

	mu.Lock()
	defer mu.Unlock()
	if seen != "http://example.invalid/feed.ics" {
		t.Errorf("proxy saw %q, want the absolute target URL", seen)
	}
}

// TestCountRune counts one rune in a string. The releases feed uses it to find
// the separators, so it must count runes and not bytes.
func TestCountRune(t *testing.T) {
	for _, c := range []struct {
		s    string
		r    rune
		want int
	}{
		{"", '•', 0},
		{"нет", '•', 0},
		{"•", '•', 1},
		{"•••", '•', 3},
		{"а•б•", '•', 2},
		{"abc", 'a', 1},
		{"😀😀x", '😀', 2},
		{"a😀b", '😀', 1},
	} {
		if got := countRune(c.s, c.r); got != c.want {
			t.Errorf("countRune(%q, %q) = %v, want %v", c.s, c.r, got, c.want)
		}
	}
}

func TestHTTPClientLeavesNoIdleConnection(t *testing.T) {
	oldProxy := HTTPClientProxy
	t.Cleanup(func() { HTTPClientProxy = oldProxy })
	HTTPClientProxy = nil

	closed := make(chan struct{}, 4)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "ok")
	}))
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateClosed {
			closed <- struct{}{}
		}
	}
	server.Start()
	t.Cleanup(server.Close)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	resp, err := httpClient().Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if _, err := io.Copy(io.Discard, resp.Body); err != nil {
		t.Fatalf("read body: %v", err)
	}
	resp.Body.Close()

	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("the connection of a finished request stayed open")
	}
}

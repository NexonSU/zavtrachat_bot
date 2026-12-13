package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"time"
)

// HTTPTimeout is how long the commands wait for an external service
// (advice, anekdot, the releases feed, file downloads).
const HTTPTimeout = 10 * time.Second

// httpClient builds the client used for outgoing HTTP requests.
// It applies the proxy from ZAVTRA_PROXY: the plain http.Get / &http.Client{}
// calls used to ignore HTTPClientProxy, so the proxy setting did nothing.
func httpClient() *http.Client {
	return &http.Client{
		Timeout: HTTPTimeout,
		Transport: &http.Transport{
			Proxy:               HTTPClientProxy,
			TLSHandshakeTimeout: HTTPTimeout,
			DisableKeepAlives:   true,
		},
	}
}

func DownloadFile(filepath string, rawURL string) (err error) {
	out, err := os.Create(filepath)
	if err != nil {
		return err
	}
	defer out.Close()

	resp, err := httpClient().Get(rawURL)
	if err != nil {
		if urlErr, ok := errors.AsType[*url.Error](err); ok {
			urlErr.URL = redactToken(urlErr.URL)
		}
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("bad status: %s", resp.Status)
	}

	_, err = io.Copy(out, resp.Body)
	if err != nil {
		return err
	}

	return nil
}

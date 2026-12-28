package webdriver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"sync"
	"time"
)

// Each isolated session owns one browser-level connection. Chrome also
// disposes the context if that connection disappears unexpectedly.
type browserContext struct {
	stopCancel func() bool
	browser    *directCDPConnection
	id         string
	socket     *url.URL
	once       sync.Once
	err        error
}

func checkIsolation(isolated, direct bool, address, sessionID, downloadDir string) error {
	if !isolated {
		if downloadDir != "" {
			return errors.New("downloadDir requires isolatedContext")
		}
		return nil
	}
	if !direct || address == "" || sessionID == "" {
		return errors.New("isolatedContext requires directCDP, debuggerAddress and a unique sessionID")
	}
	if downloadDir != "" && !filepath.IsAbs(downloadDir) {
		return errors.New("downloadDir must be an absolute resolved directory")
	}
	return nil
}

func (d *directCDPDriver) createContext(ctx context.Context, downloadDir string) error {
	endpoint, err := url.Parse(d.address)
	if err != nil || (endpoint.Scheme != "http" && endpoint.Scheme != "https") || endpoint.User != nil || (endpoint.Hostname() != "localhost" && !net.ParseIP(endpoint.Hostname()).IsLoopback()) {
		return errors.New("isolatedContext requires a loopback Chrome debugging address")
	}
	d.client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.address+"/json/version", nil)
	if err != nil {
		return err
	}
	res, err := d.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("Chrome browser discovery: %s", res.Status)
	}
	var version struct {
		WebSocket string `json:"webSocketDebuggerUrl"`
	}
	if err = json.NewDecoder(res.Body).Decode(&version); err != nil {
		return err
	}
	socket, err := url.Parse(version.WebSocket)
	if err != nil || socket.Host != endpoint.Host || (socket.Scheme != "ws" && socket.Scheme != "wss") || socket.User != nil {
		return errors.New("invalid Chrome browser socket")
	}
	browser, err := dialCDP(socket.String())
	if err != nil {
		return err
	}
	c := &browserContext{browser: browser, socket: socket}
	data, err := browser.command(ctx, "Target.createBrowserContext", map[string]bool{"disposeOnDetach": true})
	if err != nil {
		browser.close()
		return err
	}
	var created struct {
		ID string `json:"browserContextId"`
	}
	if json.Unmarshal(data, &created) != nil || created.ID == "" {
		browser.close()
		return errors.New("Chrome returned no browser context")
	}
	c.id = created.ID
	behavior := map[string]string{"browserContextId": c.id, "behavior": "deny"}
	if downloadDir != "" {
		behavior["behavior"] = "allow"
		behavior["downloadPath"] = downloadDir
	}
	if _, err = browser.command(ctx, "Browser.setDownloadBehavior", behavior); err != nil {
		_ = c.dispose()
		return err
	}
	id, err := c.openPage(ctx, "about:blank")
	if err != nil {
		_ = c.dispose()
		return err
	}
	d.isolated = c
	d.current = id
	c.stopCancel = context.AfterFunc(ctx, func() { _ = c.dispose() })
	return nil
}

func (c *browserContext) openPage(ctx context.Context, address string) (string, error) {
	data, err := c.browser.command(ctx, "Target.createTarget", map[string]string{"url": address, "browserContextId": c.id})
	if err != nil {
		return "", err
	}
	var page struct {
		ID string `json:"targetId"`
	}
	if json.Unmarshal(data, &page) != nil || page.ID == "" {
		return "", errors.New("Chrome returned no page target")
	}
	return page.ID, nil
}

func (c *browserContext) dispose() error {
	c.once.Do(func() {
		defer c.browser.close()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, c.err = c.browser.command(ctx, "Target.disposeBrowserContext", map[string]string{"browserContextId": c.id})
	})
	return c.err
}

// Chrome acknowledges closeTarget before the target disappears from getTargets.
// Wait for confirmed removal before selecting a remaining page.
func (d *directCDPDriver) closeContextPage(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := d.isolated.browser.command(ctx, "Target.closeTarget", map[string]string{"targetId": id}); err != nil {
		return err
	}
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		if err := d.loadContextTargets(ctx); err != nil {
			return err
		}
		d.mu.Lock()
		gone := d.targets[id] == nil
		d.mu.Unlock()
		if gone {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

// /json/list has no ownership information. Only expose pages whose
// browserContextId matches the context created by this driver.
func (d *directCDPDriver) refreshContextTargets() error {
	return d.loadContextTargets(context.Background())
}

func (d *directCDPDriver) loadContextTargets(ctx context.Context) error {
	c := d.isolated
	data, err := c.browser.command(ctx, "Target.getTargets", struct{}{})
	if err != nil {
		return err
	}
	var result struct {
		TargetInfos []struct {
			TargetID         string `json:"targetId"`
			ContextID        string `json:"browserContextId"`
			Type, Title, URL string
		}
	}
	if err = json.Unmarshal(data, &result); err != nil {
		return err
	}
	pages := make(map[string]*directCDPTarget)
	for _, info := range result.TargetInfos {
		if info.Type != "page" || info.ContextID != c.id || info.TargetID == "" {
			continue
		}
		socket := c.socket.ResolveReference(&url.URL{Path: "/devtools/page/" + info.TargetID})
		pages[info.TargetID] = &directCDPTarget{ID: info.TargetID, Type: info.Type, URL: info.URL, Title: info.Title, WebSocketDebuggerURL: socket.String()}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.targets == nil {
		return errors.New("isolated session closed")
	}
	d.targets = pages
	for id, conn := range d.connections {
		if pages[id] == nil {
			conn.close()
			delete(d.connections, id)
		}
	}
	if pages[d.current] == nil {
		d.current = ""
		d.frameRoot = ""
		// Only choose an unambiguous survivor. Otherwise require SwitchWindow.
		if len(pages) == 1 {
			for id := range pages {
				d.current = id
			}
		}
	}
	return nil
}

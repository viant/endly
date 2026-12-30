package webdriver

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/tebeka/selenium"
	selog "github.com/tebeka/selenium/log"
	"github.com/viant/endly"
)

type boundaryCaptureDriver struct {
	selenium.WebDriver
	pending map[selog.Type][]selog.Message
	failure error
}

func (d *boundaryCaptureDriver) SessionID() string { return "boundary" }
func (d *boundaryCaptureDriver) Quit() error       { return nil }
func (d *boundaryCaptureDriver) Log(kind selog.Type) ([]selog.Message, error) {
	if d.failure != nil {
		return nil, d.failure
	}
	result := d.pending[kind]
	delete(d.pending, kind)
	return result, nil
}
func (d *boundaryCaptureDriver) CDPCommand(_ string, _ map[string]interface{}) (json.RawMessage, error) {
	return json.RawMessage(`{}`), nil
}
func TestCaptureStartDiscardsEarlierCDPEvents(t *testing.T) {
	ctx := endly.New().NewContext(nil)
	defer ctx.Close()
	driver := &boundaryCaptureDriver{pending: map[selog.Type][]selog.Message{
		selog.Performance: {{Message: `{"message":{"method":"Network.requestWillBeSent","params":{"requestId":"old","request":{"url":"http://127.0.0.1/mcp","method":"POST","postData":"old"}}}}`}},
		selog.Browser:     {{Message: "earlier console"}},
	}}
	sess := &Session{SessionID: "boundary", driver: driver, Backend: "cdp", Browser: ChromeBrowser}
	putSession(ctx, "boundary", sess)
	yes := true
	_, err := (&service{}).captureStart(ctx, &CaptureStartRequest{SessionID: "boundary", IncludeBodies: &yes})
	require.NoError(t, err)
	require.Empty(t, driver.pending)
	driver.pending[selog.Performance] = []selog.Message{
		{Message: `{"message":{"method":"Network.requestWillBeSent","params":{"requestId":"new","request":{"url":"http://127.0.0.1/mcp","method":"POST","postData":"new"}}}}`},
		{Message: `{"message":{"method":"Network.loadingFinished","params":{"requestId":"new","timestamp":2}}}`},
	}
	sess.Capture.DrainNow(sess)
	_, network := sess.Capture.Snapshot(10, false, true)
	require.Len(t, network, 1)
	require.Equal(t, "new", network[0].RequestID)
	require.Equal(t, "new", network[0].RequestBody.Data)
}
func TestCaptureStartRejectsAnUnverifiableCDPBoundary(t *testing.T) {
	ctx := endly.New().NewContext(nil)
	defer ctx.Close()
	driver := &boundaryCaptureDriver{failure: errors.New("log unavailable")}
	sess := &Session{SessionID: "boundary", driver: driver, Backend: "cdp", Browser: ChromeBrowser}
	putSession(ctx, "boundary", sess)
	_, err := (&service{}).captureStart(ctx, &CaptureStartRequest{SessionID: "boundary"})
	require.ErrorContains(t, err, "capture boundary")
	require.Nil(t, sess.Capture)
}

type navigationCaptureDriver struct {
	boundaryCaptureDriver
	navigated bool
}

func (d *navigationCaptureDriver) SetPageLoadTimeout(time.Duration) error { return nil }
func (d *navigationCaptureDriver) Get(string) error {
	d.navigated = true
	return nil
}
func (d *navigationCaptureDriver) CDPCommand(method string, params map[string]any) (json.RawMessage, error) {
	if method == "Network.getResponseBody" && params["requestId"] == "previous" {
		if d.navigated {
			return nil, errors.New("previous document was discarded")
		}
		return json.RawMessage(`{"body":"reply"}`), nil
	}
	return json.RawMessage(`{}`), nil
}

func TestCaptureReadsCompletedBodyBeforeNavigation(t *testing.T) {
	driver := &navigationCaptureDriver{}
	driver.pending = map[selog.Type][]selog.Message{
		selog.Performance: {
			{Message: `{"message":{"method":"Network.requestWillBeSent","params":{"requestId":"previous","request":{"url":"https://example.test/one","method":"GET"}}}}`},
			{Message: `{"message":{"method":"Network.loadingFinished","params":{"requestId":"previous","timestamp":2}}}`},
		},
	}
	sess := &Session{driver: driver, Backend: "cdp", Browser: ChromeBrowser, Capture: newCaptureState(&CaptureStartRequest{})}
	// The previous interaction just polled, so another periodic drain would skip these events.
	sess.Capture.lastDrain = time.Now()
	_, err := (&service{}).getWithGuard(nil, sess, "https://example.test/two", navigationWithDefaults(nil))
	require.NoError(t, err)
	require.True(t, driver.navigated)
	sess.Capture.DrainNow(sess)
	_, network := sess.Capture.Snapshot(10, false, true)
	require.Len(t, network, 1)
	require.NotNil(t, network[0].ResponseBody)
	require.Equal(t, "reply", network[0].ResponseBody.Data)
}

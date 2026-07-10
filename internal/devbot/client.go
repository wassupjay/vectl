// Package devbot talks directly to a WireOS / dev-unlocked Vector's
// vic-engine webserver on port 8888. These endpoints do not exist on
// stock production firmware — always Probe() before use.
//
// Endpoints (see ENGINE.md in the parent project for the full map):
//
//	GET  /consolevarlist            all console var names
//	GET  /consolevarget?key=NAME    one var's value
//	POST /consolevarset             form: key=, value=
//	POST /consolefunccall           form: func=, args=comma,separated
package devbot

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"io"
)

// EyeColorRainbow is the EyeColor console-var enum index for RAINBOW_EYES.
const EyeColorRainbow = 7

// Client talks to one robot's dev webserver.
type Client struct {
	BaseURL string // e.g. http://192.168.1.154:8888
	HTTP    *http.Client
}

// New returns a Client for the robot at ip. Keep-alives are disabled:
// vic-engine's webserver drops idle connections without a proper close,
// which surfaces as EOF errors on reused connections.
func New(ip string) *Client {
	return &Client{
		BaseURL: fmt.Sprintf("http://%s:8888", ip),
		HTTP: &http.Client{
			Timeout:   3 * time.Second,
			Transport: &http.Transport{DisableKeepAlives: true},
		},
	}
}

// Probe reports whether the dev webserver is reachable (short timeout).
func (c *Client) Probe() bool {
	client := &http.Client{Timeout: 800 * time.Millisecond}
	resp, err := client.Get(c.BaseURL + "/consolevarlist")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// FuncCall invokes a console function, e.g. FuncCall("PlayAnimationByName", "anim_greeting_hello_01").
// Params are ordered manually: vic-engine's parser requires func before args
// (url.Values.Encode() sorts alphabetically, which puts args first and makes
// the server drop the request with an EOF).
func (c *Client) FuncCall(fn string, args ...string) (string, error) {
	body := "func=" + url.QueryEscape(fn) + "&args=" + url.QueryEscape(strings.Join(args, ","))
	return c.postForm("/consolefunccall", body)
}

// VarSet sets a console variable. Enum vars take a 0-based option index.
// Changes apply instantly but reset on robot reboot.
func (c *Client) VarSet(key, value string) error {
	_, err := c.postForm("/consolevarset", "key="+url.QueryEscape(key)+"&value="+url.QueryEscape(value))
	return err
}

// VarGet reads a console variable's current value.
func (c *Client) VarGet(key string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, c.BaseURL+"/consolevarget?key="+url.QueryEscape(key), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(string(b)), "<br>")), nil
}

// PlayAnimation plays a named robot animation (e.g. anim_greeting_hello_01).
func (c *Client) PlayAnimation(name string, loops int) error {
	args := []string{name}
	if loops > 1 {
		args = append(args, strconv.Itoa(loops))
	}
	_, err := c.FuncCall("PlayAnimationByName", args...)
	return err
}

// RainbowEyes switches the eye color to the WireOS rainbow mode.
func (c *Client) RainbowEyes() error {
	return c.VarSet("EyeColor", strconv.Itoa(EyeColorRainbow))
}

// SetEyeColorIndex sets the EyeColor console-var enum by index.
func (c *Client) SetEyeColorIndex(i int) error {
	return c.VarSet("EyeColor", strconv.Itoa(i))
}

// SetTTS adjusts speech speed (DurationScalar, 0.25–4, 1=normal) and
// pitch (PitchScalar, -1–1, 0=normal). Pass the zero value to skip one.
func (c *Client) SetTTS(speed, pitch float64) error {
	if speed != 0 {
		if err := c.VarSet("DurationScalar", strconv.FormatFloat(speed, 'f', -1, 64)); err != nil {
			return err
		}
	}
	if err := c.VarSet("PitchScalar", strconv.FormatFloat(pitch, 'f', -1, 64)); err != nil {
		return err
	}
	return nil
}

// ResetTTS restores default speech speed and pitch.
func (c *Client) ResetTTS() error {
	if err := c.VarSet("DurationScalar", "1"); err != nil {
		return err
	}
	return c.VarSet("PitchScalar", "0")
}

func (c *Client) postForm(path, body string) (string, error) {
	// vic-engine's webserver sporadically drops requests while the robot is
	// busy (EOF / connection reset) — retry a couple of times with backoff.
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * 400 * time.Millisecond)
		}
		out, err := c.postFormOnce(path, body)
		if err == nil {
			return out, nil
		}
		lastErr = err
	}
	return "", lastErr
}

func (c *Client) postFormOnce(path, body string) (string, error) {
	req, err := http.NewRequest(http.MethodPost, c.BaseURL+path, strings.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	// vic-engine's webserver EOFs on Go's default "Accept-Encoding: gzip".
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	out := strings.TrimSpace(string(b))
	if resp.StatusCode != http.StatusOK {
		return out, fmt.Errorf("%s: HTTP %d: %s", path, resp.StatusCode, out)
	}
	return out, nil
}

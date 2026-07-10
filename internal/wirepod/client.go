// Package wirepod is a client for wire-pod's HTTP APIs:
// the /api-sdk/ robot-control surface and the /api/ custom-intent surface.
//
// api-sdk conventions (captured live from wire-pod v1.5.10):
//   - all calls are POST (except get_sdk_info) with params in the QUERY STRING
//   - a &serial=<ESN> param selects the robot
//   - custom_eye_color is the one endpoint taking a form body (hue=, sat=)
package wirepod

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client talks to one wire-pod instance about one robot.
type Client struct {
	BaseURL  string       // e.g. http://localhost:8080
	Serial   string       // robot ESN, e.g. 00507779
	HTTP     *http.Client // quick calls (status, motion)
	LongHTTP *http.Client // calls that block until the robot finishes (say_text)
}

// New returns a Client. Most calls use a 3s timeout; calls that block for
// the duration of a robot action (speech) use a 60s timeout.
func New(baseURL, serial string) *Client {
	return &Client{
		BaseURL:  strings.TrimRight(baseURL, "/"),
		Serial:   serial,
		HTTP:     &http.Client{Timeout: 3 * time.Second},
		LongHTTP: &http.Client{Timeout: 60 * time.Second},
	}
}

// sdkPost calls POST /api-sdk/<endpoint>?<params>&serial=<serial> and returns the body.
func (c *Client) sdkPost(endpoint string, params url.Values) (string, error) {
	return c.sdkPostClient(c.HTTP, endpoint, params)
}

// sdkPostLong is sdkPost with the long timeout, for endpoints that block
// until the robot finishes the action (wire-pod's say_text returns only
// after speech completes).
func (c *Client) sdkPostLong(endpoint string, params url.Values) (string, error) {
	return c.sdkPostClient(c.LongHTTP, endpoint, params)
}

func (c *Client) sdkPostClient(client *http.Client, endpoint string, params url.Values) (string, error) {
	if params == nil {
		params = url.Values{}
	}
	if c.Serial != "" {
		params.Set("serial", c.Serial)
	}
	u := fmt.Sprintf("%s/api-sdk/%s?%s", c.BaseURL, endpoint, params.Encode())
	return c.postWith(client, u, "", nil)
}

// sdkPostForm calls POST /api-sdk/<endpoint>?serial= with a urlencoded form body.
func (c *Client) sdkPostForm(endpoint string, form url.Values) (string, error) {
	q := url.Values{}
	if c.Serial != "" {
		q.Set("serial", c.Serial)
	}
	u := fmt.Sprintf("%s/api-sdk/%s?%s", c.BaseURL, endpoint, q.Encode())
	return c.post(u, "application/x-www-form-urlencoded", strings.NewReader(form.Encode()))
}

func (c *Client) post(u, contentType string, body io.Reader) (string, error) {
	return c.postWith(c.HTTP, u, contentType, body)
}

func (c *Client) postWith(client *http.Client, u, contentType string, body io.Reader) (string, error) {
	req, err := http.NewRequest(http.MethodPost, u, body)
	if err != nil {
		return "", err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := client.Do(req)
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
		return out, fmt.Errorf("%s: HTTP %d: %s", u, resp.StatusCode, out)
	}
	return out, nil
}

func (c *Client) get(u string) (string, error) {
	resp, err := c.HTTP.Get(u)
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
		return out, fmt.Errorf("%s: HTTP %d: %s", u, resp.StatusCode, out)
	}
	return out, nil
}

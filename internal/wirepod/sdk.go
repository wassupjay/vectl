package wirepod

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
)

// SDKInfo is the response of GET /api-sdk/get_sdk_info.
type SDKInfo struct {
	GlobalGUID string `json:"global_guid"`
	Robots     []struct {
		ESN       string `json:"esn"`
		IPAddress string `json:"ip_address"`
		GUID      string `json:"guid"`
		Activated bool   `json:"activated"`
	} `json:"robots"`
}

// GetSDKInfo lists robots known to wire-pod.
func (c *Client) GetSDKInfo() (SDKInfo, error) {
	var info SDKInfo
	body, err := c.get(c.BaseURL + "/api-sdk/get_sdk_info")
	if err != nil {
		return info, err
	}
	if err := json.Unmarshal([]byte(body), &info); err != nil {
		return info, fmt.Errorf("parsing get_sdk_info response %q: %w", body, err)
	}
	return info, nil
}

// ConnTest verifies wire-pod can reach the robot. wire-pod replies "success".
func (c *Client) ConnTest() error {
	body, err := c.sdkPost("conn_test", nil)
	if err != nil {
		return err
	}
	if body != "success" {
		return fmt.Errorf("conn_test: unexpected response %q", body)
	}
	return nil
}

// Battery is the response of get_battery. Level: 1=low 2=nominal 3=full/charging.
type Battery struct {
	BatteryLevel        int     `json:"battery_level"`
	BatteryVolts        float64 `json:"battery_volts"`
	IsOnChargerPlatform bool    `json:"is_on_charger_platform"`
}

// GetBattery returns robot battery state.
func (c *Client) GetBattery() (Battery, error) {
	var bat Battery
	body, err := c.sdkPost("get_battery", nil)
	if err != nil {
		return bat, err
	}
	if err := json.Unmarshal([]byte(body), &bat); err != nil {
		return bat, fmt.Errorf("parsing get_battery response %q: %w", body, err)
	}
	return bat, nil
}

// SayText makes the robot speak. Blocks until speech finishes.
func (c *Client) SayText(text string) error {
	_, err := c.sdkPostLong("say_text", url.Values{"text": {text}})
	return err
}

// MoveWheels sets wheel speeds in mm/s. Call with (0, 0) to stop.
func (c *Client) MoveWheels(left, right float64) error {
	_, err := c.sdkPost("move_wheels", url.Values{
		"lw": {strconv.FormatFloat(left, 'f', -1, 64)},
		"rw": {strconv.FormatFloat(right, 'f', -1, 64)},
	})
	return err
}

// MoveLift moves the lift at speed (rad/s, sdkapp uses ±2). 0 stops.
func (c *Client) MoveLift(speed float64) error {
	_, err := c.sdkPost("move_lift", url.Values{"speed": {strconv.FormatFloat(speed, 'f', -1, 64)}})
	return err
}

// MoveHead moves the head at speed (rad/s, sdkapp uses ±2). 0 stops.
func (c *Client) MoveHead(speed float64) error {
	_, err := c.sdkPost("move_head", url.Values{"speed": {strconv.FormatFloat(speed, 'f', -1, 64)}})
	return err
}

// EyeColor sets one of wire-pod's preset eye colors by index.
func (c *Client) EyeColor(index int) error {
	_, err := c.sdkPost("eye_color", url.Values{"color": {strconv.Itoa(index)}})
	return err
}

// CustomEyeColor sets eye color by hue/saturation, each 0..1.
func (c *Client) CustomEyeColor(hue, sat float64) error {
	_, err := c.sdkPostForm("custom_eye_color", url.Values{
		"hue": {strconv.FormatFloat(hue, 'f', 3, 64)},
		"sat": {strconv.FormatFloat(sat, 'f', 3, 64)},
	})
	return err
}

// CloudIntent injects a cloud intent (e.g. intent_imperative_dance) as if spoken.
func (c *Client) CloudIntent(intent string) error {
	_, err := c.sdkPost("cloud_intent", url.Values{"intent": {intent}})
	return err
}

// AssumeBehaviorControl takes SDK behavior control at the given priority ("high").
func (c *Client) AssumeBehaviorControl(priority string) error {
	_, err := c.sdkPost("assume_behavior_control", url.Values{"priority": {priority}})
	return err
}

// ReleaseBehaviorControl returns the robot to its normal behavior.
func (c *Client) ReleaseBehaviorControl() error {
	_, err := c.sdkPost("release_behavior_control", nil)
	return err
}

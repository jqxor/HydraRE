package remote

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
)

var (
	devicePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}$`)
	tokenPattern  = regexp.MustCompile(`^[a-f0-9]{64}$`)
)

type Control struct {
	Type   string `json:"type"`
	Device string `json:"device,omitempty"`
	Error  string `json:"error,omitempty"`
}

type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type Request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type Response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

func encodeControl(value Control) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return append([]byte{0}, raw...), nil
}

func decodeControl(frame []byte) (Control, error) {
	var value Control
	if len(frame) < 2 || frame[0] != 0 {
		return value, errors.New("not a control frame")
	}
	if err := json.Unmarshal(frame[1:], &value); err != nil {
		return value, err
	}
	return value, nil
}

func ValidateDevice(device string) error {
	if !devicePattern.MatchString(device) {
		return fmt.Errorf("device must be 8-64 chars of letters, digits, '_' or '-'")
	}
	return nil
}

func ValidateToken(token string) error {
	if !tokenPattern.MatchString(token) {
		return fmt.Errorf("token must be 64 lowercase hex characters")
	}
	return nil
}

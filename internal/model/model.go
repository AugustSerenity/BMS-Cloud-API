package model

import (
	"encoding/json"
	"errors"
	"time"
)

// Scalar принимает оба представления чисел, встречающиеся в спецификации.
type Scalar string

func (s *Scalar) UnmarshalJSON(b []byte) error {
	// encoding/json уже проверил синтаксис всего документа.
	if len(b) > 0 && b[0] == '"' {
		return json.Unmarshal(b, (*string)(s))
	}
	if len(b) > 0 && (b[0] == '-' || b[0] >= '0' && b[0] <= '9') {
		*s = Scalar(b)
		return nil
	}
	return errors.New("expected string or number")
}

type Gateway struct {
	SN      string `json:"sn"`
	Name    string `json:"name"`
	Version string `json:"ver"`
	Site    *Info  `json:"site"`
	Owner   *Info  `json:"owner"`
	Room    *Info  `json:"room"`
}

type Info struct {
	Name string `json:"name"`
}

type Devices struct {
	Devices []Device `json:"device"`
}
type Device struct {
	Channel     Scalar `json:"channel"`
	ID          Scalar `json:"id"`
	Name        string `json:"name"`
	Description string `json:"desc"`
}
type Packet struct {
	Time    string    `json:"logdt"`
	Devices []Reading `json:"device"`
}
type Reading struct {
	Channel Scalar  `json:"channel"`
	ID      Scalar  `json:"id"`
	Nodes   []Point `json:"node"`
}
type Point struct {
	Name  Scalar `json:"name"`
	Value Scalar `json:"value"`
	Unit  string `json:"unit"`
}
type Alarm struct {
	Time    string `json:"logdt"`
	Channel Scalar `json:"channel"`
	Device  Scalar `json:"device"`
	Type    Scalar `json:"type"`
	Flag    Scalar `json:"flag"`
}

// Нулевые значения сохраняют формат ответов версии 0.2.0.
type RecallOptions struct {
	NoCharset bool `json:"no_charset"`
	NoLF      bool `json:"no_lf"`
	Pretty    bool `json:"pretty"`
	FirstOnly bool `json:"first_only"`
}

type Request struct {
	RequestHeaders    map[string][]string `json:"request_headers"`
	ResponseHeaders   map[string][]string `json:"response_headers"`
	ResponseBody      string              `json:"response_body"`
	ResponseBytes     int                 `json:"response_bytes"`
	ResponseTruncated bool                `json:"response_truncated"`
	Recall            *RecallOptions      `json:"recall,omitempty"`

	Measured         string    `json:"logdt,omitempty"`
	Wire             int       `json:"wire_bytes"`
	Plain            int       `json:"json_bytes"`
	Decoded          string    `json:"decoded_body,omitempty"`
	DecodedTruncated bool      `json:"decoded_truncated"`
	TrailingNUL      bool      `json:"trailing_nul"`
	At               time.Time `json:"at"`
	Remote           string    `json:"remote"`
	Method           string    `json:"method"`
	Path             string    `json:"path"`
	ContentType      string    `json:"content_type"`
	Encoding         string    `json:"content_encoding"`
	Status           int       `json:"status"`
	DurationMS       int64     `json:"duration_ms"`
	Body             string    `json:"body,omitempty"`
	Base64           bool      `json:"base64"`
	Error            string    `json:"error,omitempty"`
	Truncated        bool      `json:"truncated"`
}

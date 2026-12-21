package service

import (
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"bms-cloud-api/internal/cache"
	"bms-cloud-api/internal/model"
)

type Service struct{ Store *cache.Cache }

func New(c *cache.Cache) *Service { return &Service{Store: c} }

func ValidSN(s string) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= 36 && !strings.ContainsAny(s, "/\r\n")
}
func missing(values ...model.Scalar) bool {
	for _, v := range values {
		if strings.TrimSpace(string(v)) == "" {
			return true
		}
	}
	return false
}

func (s *Service) Register(_ string, b []byte) error {
	var g model.Gateway
	if json.Unmarshal(b, &g) != nil || !ValidSN(g.SN) || strings.TrimSpace(g.Name) == "" || strings.TrimSpace(g.Version) == "" {
		return errors.New("expected sn, name, ver")
	}
	for _, info := range []*model.Info{g.Site, g.Room, g.Owner} {
		if info != nil && strings.TrimSpace(info.Name) == "" {
			return errors.New("missing nested name")
		}
	}
	s.Store.Save(cache.Gateways, g.SN, b)
	return nil
}
func (s *Service) Devices(sn string, b []byte) error {
	var d model.Devices
	if json.Unmarshal(b, &d) != nil || d.Devices == nil {
		return errors.New("expected device array")
	}
	for _, v := range d.Devices {
		if missing(v.Channel, v.ID, model.Scalar(v.Name)) {
			return errors.New("expected channel, id, name")
		}
	}
	s.Store.Save(cache.Devices, sn, b)
	return nil
}

func (s *Service) Data(sn string, b []byte) error {
	var p model.Packet
	if json.Unmarshal(b, &p) != nil || strings.TrimSpace(p.Time) == "" || len(p.Devices) == 0 {
		return errors.New("expected logdt and device array")
	}
	for _, v := range p.Devices {
		if missing(v.Channel, v.ID) || len(v.Nodes) == 0 {
			return errors.New("expected channel, id, node")
		}
		for _, n := range v.Nodes {
			if missing(n.Name, n.Value) {
				return errors.New("expected name and value")
			}
		}
	}
	s.Store.Save(cache.RealData, sn, b)
	return nil
}

func (s *Service) Alarms(sn string, b []byte) error {
	var p struct {
		Nodes []json.RawMessage `json:"node"`
	}
	if json.Unmarshal(b, &p) != nil || len(p.Nodes) == 0 {
		return errors.New("expected node array")
	}
	for _, raw := range p.Nodes {
		var v model.Alarm
		if json.Unmarshal(raw, &v) != nil || missing(v.Channel, v.Device, v.Flag, v.Type, model.Scalar(v.Time)) {
			return errors.New("expected logdt, channel, device, type, flag")
		}
	}
	s.Store.Save(cache.Alarms, sn, p.Nodes...)
	return nil
}

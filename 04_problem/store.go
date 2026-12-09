package main

import "bytes"

const (
	versionKey      = "version"
	versionResponse = "Ken's Key-Value Store 1.0"
)

var eq = []byte{'='}

type store struct {
	entries map[string]string
}

func (s *store) get(key string) string {
	if key == versionKey {
		return versionResponse
	}

	return s.entries[key]
}

func (s *store) set(key, value string) {
	if key == versionKey {
		return
	}

	if s.entries == nil {
		s.entries = make(map[string]string)
	}

	s.entries[key] = value
}

func (s *store) process(b []byte) (resp []byte, reply bool) {
	if key, value, isInsert := bytes.Cut(b, eq); isInsert {
		s.set(string(key), string(value))
		return nil, false
	}

	val := s.get(string(b))

	resp = make([]byte, 0, len(b)+1+len(val))
	resp = append(resp, b...)
	resp = append(resp, '=')
	resp = append(resp, val...)
	return resp, true
}

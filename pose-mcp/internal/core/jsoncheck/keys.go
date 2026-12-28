package jsoncheck

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"unicode"
)

func RejectDuplicateKeys(raw []byte, controls, fold bool) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var walk func() error
	checkText := func(value string) error {
		if !controls {
			return nil
		}
		for _, r := range value {
			if r < 0x20 || r == 0x7f {
				return fmt.Errorf("JSON string contains a control character")
			}
		}
		return nil
	}
	walk = func() error {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		switch value := token.(type) {
		case json.Delim:
			switch value {
			case '{':
				seen := map[string]bool{}
				for decoder.More() {
					keyToken, err := decoder.Token()
					if err != nil {
						return err
					}
					key, ok := keyToken.(string)
					if !ok {
						return fmt.Errorf("JSON object key must be a string")
					}
					if err := checkText(key); err != nil {
						return err
					}
					name := key
					if fold {
						name = FoldKey(key)
					}
					if seen[name] {
						return fmt.Errorf("duplicate JSON field %q", key)
					}
					seen[name] = true
					if err := walk(); err != nil {
						return err
					}
				}
				end, err := decoder.Token()
				if err != nil || end != json.Delim('}') {
					return fmt.Errorf("malformed JSON object")
				}
			case '[':
				for decoder.More() {
					if err := walk(); err != nil {
						return err
					}
				}
				end, err := decoder.Token()
				if err != nil || end != json.Delim(']') {
					return fmt.Errorf("malformed JSON array")
				}
			default:
				return fmt.Errorf("unexpected JSON delimiter %q", value)
			}
		case string:
			return checkText(value)
		}
		return nil
	}
	if err := walk(); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		if err == nil {
			return fmt.Errorf("trailing JSON content")
		}
		return fmt.Errorf("trailing JSON content: %w", err)
	}
	return nil
}
func FoldKey(key string) string {
	var b strings.Builder
	for _, r := range key {
		least := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			if f < least {
				least = f
			}
		}
		b.WriteRune(least)
	}
	return b.String()
}

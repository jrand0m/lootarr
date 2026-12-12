// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import "encoding/json"

// sealSecrets seals each secret value with secret.key and returns the JSON
// object a secrets column holds.
func (s *Store) sealSecrets(plain map[string]string) (string, error) {
	sealed := make(map[string]string, len(plain))
	for k, v := range plain {
		c, err := s.Encrypt(v)
		if err != nil {
			return "", err
		}
		sealed[k] = c
	}
	return jsonText(sealed), nil
}

// openSecrets reads a secrets column back into plain values.
func (s *Store) openSecrets(column string) (map[string]string, error) {
	sealed := map[string]string{}
	if err := json.Unmarshal([]byte(column), &sealed); err != nil {
		return nil, err
	}
	out := make(map[string]string, len(sealed))
	for k, v := range sealed {
		plain, err := s.Decrypt(v)
		if err != nil {
			return nil, err
		}
		out[k] = plain
	}
	return out, nil
}

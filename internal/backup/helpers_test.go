// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package backup

import (
	"database/sql"
	"encoding/json"
)

func jsonOf(v any) ([]byte, error) { return json.Marshal(v) }

func openRW(path string) (*sql.DB, error) { return sql.Open("sqlite", "file:"+path) }

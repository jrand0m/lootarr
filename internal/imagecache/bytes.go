// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package imagecache

import (
	"context"
	"os"
)

// Bytes is the image for a provider address as lootarr stores it (at its
// role's width), fetched and stored on first use.
func (c *Cache) Bytes(ctx context.Context, role Role, origin string) ([]byte, error) {
	img, err := c.Image(ctx, c.d.Signer.Sign(role, origin), 0)
	if err != nil || !img.Stored {
		return img.Data, err
	}
	return os.ReadFile(img.Path)
}

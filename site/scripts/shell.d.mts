// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

export interface RenderedPage { status: number; path: string; head: string; html: string }
export function fill(shell: string, page: RenderedPage): string;

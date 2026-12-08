// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Props every routed screen receives from App.svelte.
export interface ScreenProps {
  /** Path params (":id"). */
  params?: Record<string, string>;
  /** Screen id inside the area ("movies", "add"). */
  screen?: string;
  /** Access screens: the session ended (show "sign in again"). */
  expired?: boolean;
  /** Access screens: call after the session exists; `to` is where to go next (default: where the visitor came from). */
  onsignedin?: (to?: string) => void;
}

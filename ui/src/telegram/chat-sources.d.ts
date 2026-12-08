// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// The chat bot's vocabulary, imported by name (Storybook and the tests alias it).
declare module '@chatmarks' {
  const vocabulary: import('./marks').Vocabulary;
  export default vocabulary;
}

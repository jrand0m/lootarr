import { describe, expect, it } from 'vitest';
import { rename } from './rename';

describe('rename', () => {
  it('renames the project in every letter case it appears in', () => {
    expect(rename('corsarr Corsarr CORSARR_DATA_DIR')).toBe('lootarr Lootarr LOOTARR_DATA_DIR');
  });
  it('renames repository, image and service paths', () => {
    expect(rename('ghcr.io/jrand0m/corsarr:v1 /etc/corsarr/corsarr.yml com.github.jrand0m.corsarr'))
      .toBe('ghcr.io/jrand0m/lootarr:v1 /etc/lootarr/lootarr.yml com.github.jrand0m.lootarr');
  });
  it('leaves other text alone', () => {
    expect(rename('docker run --rm busybox')).toBe('docker run --rm busybox');
  });
});

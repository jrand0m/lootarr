# Copyright (c) 2026 jrand0m. All rights reserved.
# Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
# Copying this code or making clean-room copies of this product is forbidden.

# Homebrew formula for the release binaries (macOS and Linux). Lives in a tap:
#   brew install jrand0m/tap/lootarr && brew services start lootarr
class Lootarr < Formula
  desc "Media automation server in one static binary"
  homepage "https://github.com/jrand0m/lootarr"
  license :cannot_represent # PolyForm Strict 1.0.0 has no SPDX id; see LICENSE

  on_macos do
    on_arm do
      url "https://github.com/jrand0m/lootarr/releases/download/v0.7.0/lootarr-darwin-arm64.tar.gz"
      sha256 "db451ad7e3e9dfab34ee03942bca219f1d11d1ff74bf0ed13fada420957b0020"
    end
    on_intel do
      url "https://github.com/jrand0m/lootarr/releases/download/v0.7.0/lootarr-darwin-amd64.tar.gz"
      sha256 "040ee3ee2a5dcf583f758cb769f1caf6f0d783d87666ad4b9b3e1889b8a84fc0"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/jrand0m/lootarr/releases/download/v0.7.0/lootarr-linux-arm64.tar.gz"
      sha256 "718d10078aaa00e26790a62fce7b622844c81cee56cb2c25695eff83279d1258"
    end
    on_intel do
      url "https://github.com/jrand0m/lootarr/releases/download/v0.7.0/lootarr-linux-amd64.tar.gz"
      sha256 "ebcf430eb3b212989195afe7bd45e99a734c50779e15736c5f46b37fdf398b20"
    end
  end

  def install
    bin.install "lootarr"
    # Defaults (as `lootarr config defaults --format=yaml` prints them) with the data
    # directory under Homebrew's var. Homebrew keeps an edited copy on upgrade.
    (buildpath/"lootarr.yml").write <<~YAML
      version: 1
      server:
        address: ":8090"
      data:
        dir: #{var}/lootarr
      log:
        level: info
      auth:
        mode: password
      mediaKinds:
        tv: { mode: active }
        movie: { mode: active }
        music: { mode: active }
        book: { mode: disabled }
    YAML
    (etc/"lootarr").install "lootarr.yml"
  end

  def caveats
    <<~EOS
      Config: #{etc}/lootarr/lootarr.yml
      Data:   #{var}/lootarr
      Web UI: http://localhost:8090
    EOS
  end

  service do
    run [opt_bin/"lootarr", "--configFile=#{etc}/lootarr/lootarr.yml"]
    keep_alive successful_exit: false
    working_dir var/"lootarr"
    log_path var/"log/lootarr.log"
    error_log_path var/"log/lootarr.log"
    environment_variables GOMEMLIMIT: "96MiB"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/lootarr version")
    (testpath/"c.yml").write "version: 1\ndata:\n  dir: #{testpath}\n"
    assert_match "configuration valid", shell_output("#{bin}/lootarr config validate --configFile=#{testpath}/c.yml")
  end
end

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
      url "https://github.com/jrand0m/lootarr/releases/download/v0.16.1/lootarr-darwin-arm64.tar.gz"
      sha256 "8cf81cba1af76442608abe418ec5cadc5efe2d6b503d526158630209fe2c3b37"
    end
    on_intel do
      url "https://github.com/jrand0m/lootarr/releases/download/v0.16.1/lootarr-darwin-amd64.tar.gz"
      sha256 "57a37db6722e7e57780715174cea86708815bd775b756fb6821811a3db04b4c9"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/jrand0m/lootarr/releases/download/v0.16.1/lootarr-linux-arm64.tar.gz"
      sha256 "e24e589ebccca147e3d385f705b31b8cffab54b7b20e4bd62959cb0146fe9337"
    end
    on_intel do
      url "https://github.com/jrand0m/lootarr/releases/download/v0.16.1/lootarr-linux-amd64.tar.gz"
      sha256 "56e5626640030487c6a70b8a13405d922dd8d5ae6da81fada3be21d42c88647d"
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

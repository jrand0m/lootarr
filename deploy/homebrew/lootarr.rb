# Homebrew formula for the release binaries (macOS and Linux). Lives in a tap:
#   brew install jrand0m/tap/lootarr && brew services start lootarr
class Lootarr < Formula
  desc "Media automation server in one static binary"
  homepage "https://github.com/jrand0m/lootarr"
  license "AGPL-3.0-or-later"

  on_macos do
    on_arm do
      url "https://github.com/jrand0m/lootarr/releases/download/v0.4.0/lootarr-darwin-arm64.tar.gz"
      sha256 "29c84c51d9347f35c9a46529adf8870125431c43e734d62f53588af23e5d1df0"
    end
    on_intel do
      url "https://github.com/jrand0m/lootarr/releases/download/v0.4.0/lootarr-darwin-amd64.tar.gz"
      sha256 "7e7ba9c15bea1645bdff4f598b1ba5280905a3388347d5774acc945bc8ca49c8"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/jrand0m/lootarr/releases/download/v0.4.0/lootarr-linux-arm64.tar.gz"
      sha256 "83a5bd2545a401408293a7e4865f7f4a114911c2329ab6f38b8e0ede3fafb5c1"
    end
    on_intel do
      url "https://github.com/jrand0m/lootarr/releases/download/v0.4.0/lootarr-linux-amd64.tar.gz"
      sha256 "e8063b0ed93fcec330a220ff5bb0e60963a4af419a3be0098d262b3c4b14169a"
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

# Homebrew formula template for inboost-dev/homebrew-tap (Formula/inboost-longrun.rb).
# After publishing a GitHub Release, replace the sha256 placeholders below with the
# exact hashes from dist/SHA256SUMS.
class InboostLongrun < Formula
  desc "Offline 9-tool L0 MCP server & CLI for outlines, test crusher, and checks"
  homepage "https://github.com/inboost-dev/inboost-longrun"
  version "1.0.1"
  license "BUSL-1.1"

  on_macos do
    url "https://github.com/inboost-dev/inboost-longrun/releases/download/v#{version}/inboost-longrun-community-macos.tar.gz"
    sha256 "e02cc89fc65c739a57970ad7d14b4585584fd597344033c1f531d48b52f1be5c"
  end

  on_linux do
    on_arm do
      url "https://github.com/inboost-dev/inboost-longrun/releases/download/v#{version}/inboost-longrun-community-linux-arm64.tar.gz"
      sha256 "8fba9d0cfd5eeb4e7334e545ec37db853af7c5910799782fcf8bee7358b92064"
    end

    on_intel do
      url "https://github.com/inboost-dev/inboost-longrun/releases/download/v#{version}/inboost-longrun-community-linux-x86_64.tar.gz"
      sha256 "d00d563d7c7f824f412462aaad5013d19d50347abf0aedba803397350d0431e4"
    end
  end

  def install
    if OS.mac?
      src = Hardware::CPU.arm? ? "inboost-longrun-darwin-arm64" : "inboost-longrun-darwin-amd64"
      bin.install src => "inboost-longrun"
    elsif Hardware::CPU.arm?
      bin.install "inboost-longrun-linux-arm64" => "inboost-longrun"
    else
      bin.install "inboost-longrun"
    end
    prefix.install "LICENSE", "NOTICE", "GO_LICENSE"
  end

  test do
    assert_match "ACTIVE", shell_output("#{bin}/inboost-longrun version")
  end
end

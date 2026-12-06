# Homebrew formula template for inboost-dev/homebrew-tap (Formula/inboost-longrun.rb).
# After publishing a GitHub Release, replace the sha256 placeholders below with the
# exact hashes from dist/SHA256SUMS.
class InboostLongrun < Formula
  desc "Offline 9-tool L0 MCP server & CLI for outlines, test crusher, and checks"
  homepage "https://github.com/inboost-dev/inboost-longrun"
  version "1.0.0"
  license "BUSL-1.1"

  on_macos do
    url "https://github.com/inboost-dev/inboost-longrun/releases/download/v#{version}/inboost-longrun-community-macos.tar.gz"
    sha256 "REPLACE_WITH_SHA256_FROM_RELEASE_MACOS"
  end

  on_linux do
    on_arm do
      url "https://github.com/inboost-dev/inboost-longrun/releases/download/v#{version}/inboost-longrun-community-linux-arm64.tar.gz"
      sha256 "REPLACE_WITH_SHA256_FROM_RELEASE_LINUX_ARM64"
    end

    on_intel do
      url "https://github.com/inboost-dev/inboost-longrun/releases/download/v#{version}/inboost-longrun-community-linux-x86_64.tar.gz"
      sha256 "REPLACE_WITH_SHA256_FROM_RELEASE_LINUX_X86_64"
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

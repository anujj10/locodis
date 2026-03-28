class Locodis < Formula
  desc "LAN-only ephemeral room-based file sharing"
  homepage "https://github.com/anujj10/locodis"
  version "1.0.0"

  on_macos do
    on_arm do
      url "https://github.com/anujj10/locodis/releases/download/v1.0.0/locodis-darwin-arm64"
      sha256 "__DARWIN_ARM64_SHA__"
    end

    on_intel do
      url "https://github.com/anujj10/locodis/releases/download/v1.0.0/locodis-darwin-amd64"
      sha256 "__DARWIN_AMD64_SHA__"
    end
  end

  on_linux do
    url "https://github.com/anujj10/locodis/releases/download/v1.0.0/locodis-linux-amd64"
    sha256 "__LINUX_AMD64_SHA__"
  end

  def install
    bin.install "locodis" => "locodis"
  end

  test do
    assert_match "Locodis", shell_output("#{bin}/locodis --version")
  end
end

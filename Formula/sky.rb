class Sky < Formula
  desc "Terminal tool for observing aircraft"
  homepage "https://github.com/Mickyj70/sky"
  url "https://github.com/Mickyj70/sky/releases/download/v1.5.0/sky-v1.5.0-darwin-arm64-11fa974cb320.zip"
  version "1.5.0"
  sha256 "722f6c99480f74b47d1f130c7eb736d47940826cf09046c6b4eacc123a9de4a9"
  license "MIT"
  depends_on :macos
  depends_on arch: :arm64

  def install
    bin.install "sky"
    pkgshare.install "LICENSE", "THIRD_PARTY_NOTICES.md", "build.json", "licenses"
  end

  test do
    assert_match "sky version 1.5.0", shell_output("#{bin}/sky --version")
    assert_match "adsb.lol", shell_output("#{bin}/sky providers --json")
  end
end

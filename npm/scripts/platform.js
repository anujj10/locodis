function mapPlatform() {
  if (process.platform === "darwin" && process.arch === "x64") {
    return "darwin-amd64";
  }
  if (process.platform === "darwin" && process.arch === "arm64") {
    return "darwin-arm64";
  }
  if (process.platform === "linux" && process.arch === "x64") {
    return "linux-amd64";
  }
  if (process.platform === "win32" && process.arch === "x64") {
    return "windows-amd64";
  }
  return null;
}

function assetName(platformKey) {
  return platformKey === "windows-amd64"
    ? "locodis-windows-amd64.exe"
    : `locodis-${platformKey}`;
}

module.exports = { assetName, mapPlatform };

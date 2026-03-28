import fs from "fs";
import path from "path";

const args = parseArgs(process.argv.slice(2));
const version = args.version || process.env.VERSION || "v1.0.0";
const checksumsPath = args.checksums || path.resolve("dist", `release/${version}`, "checksums.txt");
const outputPath = args.output || path.resolve("Formula", "locodis.rb");

const checksums = parseChecksums(fs.readFileSync(checksumsPath, "utf8"));

const template = `class Locodis < Formula
  desc "LAN-only ephemeral room-based file sharing"
  homepage "https://github.com/anujj10/locodis"
  version "${stripV(version)}"

  on_macos do
    on_arm do
      url "https://github.com/anujj10/locodis/releases/download/${version}/locodis-darwin-arm64"
      sha256 "${checksums["locodis-darwin-arm64"]}"
    end

    on_intel do
      url "https://github.com/anujj10/locodis/releases/download/${version}/locodis-darwin-amd64"
      sha256 "${checksums["locodis-darwin-amd64"]}"
    end
  end

  on_linux do
    url "https://github.com/anujj10/locodis/releases/download/${version}/locodis-linux-amd64"
    sha256 "${checksums["locodis-linux-amd64"]}"
  end

  def install
    bin.install "locodis" => "locodis"
  end

  test do
    assert_match "Locodis", shell_output("\#{bin}/locodis --version")
  end
end
`;

fs.mkdirSync(path.dirname(outputPath), { recursive: true });
fs.writeFileSync(outputPath, template);

function parseChecksums(contents) {
  const map = {};
  for (const line of contents.split(/\r?\n/)) {
    const trimmed = line.trim();
    if (!trimmed) {
      continue;
    }
    const [hash, name] = trimmed.split(/\s+/);
    map[name] = hash;
  }
  return map;
}

function stripV(value) {
  return value.startsWith("v") ? value.slice(1) : value;
}

function parseArgs(argv) {
  const result = {};
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    const next = argv[i + 1];
    if (arg === "--version") result.version = next;
    if (arg === "--checksums") result.checksums = next;
    if (arg === "--output") result.output = next;
  }
  return result;
}

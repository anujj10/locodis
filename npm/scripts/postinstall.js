const fs = require("fs");
const https = require("https");
const os = require("os");
const path = require("path");
const { assetName, mapPlatform } = require("./platform");
const { sha256 } = require("./verify");

const packageJson = require("../package.json");
const version = packageJson.version.startsWith("v") ? packageJson.version : `v${packageJson.version}`;
const releaseBaseUrl = process.env.LOCODIS_RELEASE_BASE_URL || `https://github.com/anujj10/locodis/releases/download/${version}`;

async function main() {
  const platformKey = mapPlatform();
  if (!platformKey) {
    throw new Error(`unsupported platform: ${process.platform}/${process.arch}`);
  }

  const name = assetName(platformKey);
  const cacheDir = path.join(os.homedir(), ".locodis", version, platformKey);
  const binaryPath = path.join(cacheDir, name);
  fs.mkdirSync(cacheDir, { recursive: true });

  const checksums = await fetchText(`${releaseBaseUrl}/checksums.txt`);
  const expected = parseChecksum(checksums, name);
  if (!expected) {
    throw new Error(`checksum entry for ${name} was not found`);
  }

  const tempPath = `${binaryPath}.tmp`;
  await download(`${releaseBaseUrl}/${name}`, tempPath);
  const actual = await sha256(tempPath);
  if (actual.toLowerCase() !== expected.toLowerCase()) {
    fs.unlinkSync(tempPath);
    throw new Error(`checksum mismatch for ${name}`);
  }

  fs.renameSync(tempPath, binaryPath);
  fs.chmodSync(binaryPath, 0o755);
  console.log(`Installed ${name}`);
}

function parseChecksum(contents, filename) {
  for (const line of contents.split(/\r?\n/)) {
    const trimmed = line.trim();
    if (!trimmed) {
      continue;
    }
    const [digest, name] = trimmed.split(/\s+/);
    if (name === filename) {
      return digest;
    }
  }
  return null;
}

function download(url, destination) {
  return new Promise((resolve, reject) => {
    const file = fs.createWriteStream(destination);
    const request = https.get(url, (response) => {
      if (response.statusCode !== 200) {
        file.close(() => fs.unlink(destination, () => {}));
        reject(new Error(`download failed (${response.statusCode})`));
        return;
      }

      response.pipe(file);
      file.on("finish", () => file.close(resolve));
    });

    request.on("error", (error) => {
      file.close(() => fs.unlink(destination, () => {}));
      reject(error);
    });
  });
}

function fetchText(url) {
  return new Promise((resolve, reject) => {
    https
      .get(url, (response) => {
        if (response.statusCode !== 200) {
          reject(new Error(`failed to fetch checksums (${response.statusCode})`));
          response.resume();
          return;
        }
        const chunks = [];
        response.on("data", (chunk) => chunks.push(chunk));
        response.on("end", () => resolve(Buffer.concat(chunks).toString("utf8")));
      })
      .on("error", reject);
  });
}

main().catch((error) => {
  console.error(`locodis install failed: ${error.message}`);
  process.exit(1);
});

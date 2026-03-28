param(
  [string]$Version = $(if ($env:VERSION) { $env:VERSION } else { "v1.0.0" }),
  [string]$OutDir = $(if ($env:OUT_DIR) { $env:OUT_DIR } else { "dist/release/$Version" })
)

$ErrorActionPreference = "Stop"

New-Item -ItemType Directory -Force -Path $OutDir | Out-Null

function Build-Binary {
  param(
    [string]$Goos,
    [string]$Goarch,
    [string]$Name
  )

  $output = Join-Path $OutDir $Name
  if ($Goos -eq "windows") {
    $output = "$output.exe"
  }

  $env:CGO_ENABLED = "0"
  $env:GOOS = $Goos
  $env:GOARCH = $Goarch
  go build -trimpath -ldflags "-s -w -X main.version=$Version" -o $output ./cmd/locodis
}

Build-Binary darwin amd64 locodis-darwin-amd64
Build-Binary darwin arm64 locodis-darwin-arm64
Build-Binary linux amd64 locodis-linux-amd64
Build-Binary windows amd64 locodis-windows-amd64

$hashes = Get-ChildItem $OutDir -Filter "locodis-*"
foreach ($file in $hashes) {
  $hash = Get-FileHash $file.FullName -Algorithm SHA256
  "$($hash.Hash.ToLower())  $($file.Name)" | Out-File -FilePath (Join-Path $OutDir "checksums.txt") -Append -Encoding ascii
}

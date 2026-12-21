<#
.SYNOPSIS
Runs the litertlm-go Go hygiene suite, Windows GPU/CPU model matrix, v0.9.x live
feature suite, and optional C API 1.0.0 (v0.19.1) backward-compatibility check.

.EXAMPLE
.\scripts\test-battery\run-windows-gpu.ps1 `
    -LibDir "$Env:LOCALAPPDATA\litertlm-go\lib\v0.21.0\windows_x86_64" `
    -ModelsDir "$Env:USERPROFILE\models" `
    -FeatureModel "$Env:USERPROFILE\models\gemma-4-E4B-it.litertlm" `
    -EmbedModel "$Env:LOCALAPPDATA\litertlm-go\models\embeddinggemma-2-text-vision-440m.litertlm" `
    -LegacyLibDir "$Env:LOCALAPPDATA\litertlm-go\lib\v0.19.1\windows_x86_64" `
    -RunHygiene
#>
[CmdletBinding()]
param(
    [string]$LibDir = $(if ($Env:LITERTLM_TEST_LIB) { $Env:LITERTLM_TEST_LIB } else { $Env:LITERTLM_LIB }),
    [string]$ModelsDir = "",
    [string]$FeatureModel = "",
    [string]$EmbedModel = "",
    [string]$LegacyLibDir = "",
    [string]$Backend = "gpu",
    [switch]$RunHygiene
)

$Env:LLVM_PROFILE_FILE = "NUL"
$repoRoot = Resolve-Path (Join-Path $PSScriptRoot "..\..")
Push-Location $repoRoot

$results = [ordered]@{}
$failed = $false

function Record-Step {
    param([string]$Name, [int]$Code)
    $results[$Name] = $Code
    Write-Host "${Name}_EXIT=$Code"
    if ($Code -ne 0) {
        $script:failed = $true
    }
}

try {
    if ($RunHygiene) {
        Write-Host "=== Phase 0: Go hygiene & ARM64 cross-compile ==="
        $hygCode = 0
        go mod tidy; if ($LASTEXITCODE -ne 0) { $hygCode = $LASTEXITCODE }
        if ($hygCode -eq 0) { go fix ./...; if ($LASTEXITCODE -ne 0) { $hygCode = $LASTEXITCODE } }
        if ($hygCode -eq 0) { go fmt ./...; if ($LASTEXITCODE -ne 0) { $hygCode = $LASTEXITCODE } }
        if ($hygCode -eq 0) {
            $unfmt = gofmt -s -l .
            if ($unfmt) {
                Write-Host "Unformatted files:`n$unfmt"
                $hygCode = 1
            }
        }
        if ($hygCode -eq 0) { go vet ./...; if ($LASTEXITCODE -ne 0) { $hygCode = $LASTEXITCODE } }
        if ($hygCode -eq 0 -and (Get-Command staticcheck -ErrorAction SilentlyContinue)) {
            staticcheck ./...; if ($LASTEXITCODE -ne 0) { $hygCode = $LASTEXITCODE }
        }
        if ($hygCode -eq 0 -and (Get-Command golangci-lint -ErrorAction SilentlyContinue)) {
            golangci-lint run ./...; if ($LASTEXITCODE -ne 0) { $hygCode = $LASTEXITCODE }
        }
        if ($hygCode -eq 0) { go test -race -short -timeout 60s ./...; if ($LASTEXITCODE -ne 0) { $hygCode = $LASTEXITCODE } }
        if ($hygCode -eq 0) { go build ./...; if ($LASTEXITCODE -ne 0) { $hygCode = $LASTEXITCODE } }
        if ($hygCode -eq 0) {
            $prevCgo = $Env:CGO_ENABLED
            $prevArch = $Env:GOARCH
            $prevOs = $Env:GOOS
            try {
                $Env:CGO_ENABLED = "0"
                $Env:GOARCH = "arm64"
                foreach ($targetOs in @("windows", "linux", "darwin")) {
                    $Env:GOOS = $targetOs
                    Write-Host "cross-compile ${targetOs}/arm64"
                    go build ./pkg/...
                    if ($LASTEXITCODE -ne 0) { $hygCode = $LASTEXITCODE; break }
                }
            } finally {
                $Env:CGO_ENABLED = $prevCgo
                $Env:GOARCH = $prevArch
                $Env:GOOS = $prevOs
            }
        }
        Record-Step -Name "hygiene" -Code $hygCode
    }

    if ($ModelsDir -or $FeatureModel) {
        if (-not $LibDir) {
            Write-Error "Provide -LibDir or set LITERTLM_TEST_LIB / LITERTLM_LIB when running live tests."
            exit 2
        }
    }

    if ($ModelsDir) {
        Write-Host "=== Model matrix ($Backend): $ModelsDir ==="
        $Env:LITERTLM_TEST_LIB = $LibDir
        $Env:LITERTLM_TEST_MODELS_DIR = $ModelsDir
        $Env:LITERTLM_TEST_BACKEND = $Backend
        Remove-Item Env:LITERTLM_TEST_MODEL, Env:LITERTLM_TEST_REQUIRE_LIVE -ErrorAction SilentlyContinue
        go test -race -v -timeout 20m -run TestModelMatrix ./pkg/litertlm
        Record-Step -Name "matrix_$Backend" -Code $LASTEXITCODE
    }

    if ($FeatureModel) {
        Write-Host "=== Live v0.9.x feature suite ($Backend): $FeatureModel ==="
        Remove-Item Env:LITERTLM_TEST_MODELS_DIR -ErrorAction SilentlyContinue
        $Env:LITERTLM_TEST_LIB = $LibDir
        $Env:LITERTLM_TEST_MODEL = $FeatureModel
        $Env:LITERTLM_TEST_BACKEND = $Backend
        $Env:LITERTLM_TEST_REQUIRE_LIVE = "1"
        $runPattern = "TestLive_V093_|TestLive_V092_|TestLive_V091_|TestLive_V021_"
        if ($EmbedModel) {
            $Env:LITERTLM_TEST_EMBED_MODEL = $EmbedModel
            $runPattern += "|TestLive_Phase3a_EmbeddingClientEndToEnd"
        } else {
            Remove-Item Env:LITERTLM_TEST_EMBED_MODEL -ErrorAction SilentlyContinue
        }
        go test -race -v -timeout 10m -run $runPattern ./pkg/litertlm
        Record-Step -Name "suite_$Backend" -Code $LASTEXITCODE
    }

    if ($LegacyLibDir) {
        if (-not $FeatureModel) {
            Write-Error "Provide -FeatureModel alongside -LegacyLibDir for C API 1.0.0 regression checks."
            exit 2
        }
        Write-Host "=== C API 1.0.0 (legacy) CPU regression: $LegacyLibDir ==="
        Remove-Item Env:LITERTLM_TEST_MODELS_DIR -ErrorAction SilentlyContinue
        $Env:LITERTLM_TEST_LIB = $LegacyLibDir
        $Env:LITERTLM_TEST_MODEL = $FeatureModel
        $Env:LITERTLM_TEST_BACKEND = "cpu"
        $Env:LITERTLM_TEST_REQUIRE_LIVE = "1"
        if ($EmbedModel) {
            $Env:LITERTLM_TEST_EMBED_MODEL = $EmbedModel
        } else {
            Remove-Item Env:LITERTLM_TEST_EMBED_MODEL -ErrorAction SilentlyContinue
        }
        go test -race -v -timeout 5m -run "TestLive_V093_|TestLive_V092_|TestLive_V021_" ./pkg/litertlm
        Record-Step -Name "legacy_cpu" -Code $LASTEXITCODE
    }

    if ($results.Count -eq 0) {
        Write-Host "No phases selected. Pass -RunHygiene, -ModelsDir, -FeatureModel, or -LegacyLibDir."
        exit 0
    }

    $summary = ($results.GetEnumerator() | ForEach-Object { "$($_.Key)=$($_.Value)" }) -join " "
    Write-Host "WINDOWS_SUMMARY $summary"
    if ($failed) { exit 1 }
} finally {
    Pop-Location
}

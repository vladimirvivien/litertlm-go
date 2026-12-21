<#
.SYNOPSIS
Provisions an ephemeral GCP NVIDIA L4 VM (g2-standard-8, 24 GB VRAM, 32 GB RAM),
runs gcp-l4-setup.sh and gcp-l4-run.sh for the large Gemma 4 GPU battery
(E4B, 12B, 26B-A4B MoE), and unconditionally deletes the VM in finally.

.EXAMPLE
.\scripts\test-battery\run-gcp-l4.ps1 -Project my-gcp-project
.\scripts\test-battery\run-gcp-l4.ps1 -Project my-gcp-project -SpotOnly -RunDecisionProbe
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)][string]$Project,
    [string]$VmName = "litertlm-test-gpu",
    [string]$MachineType = "g2-standard-8",
    [int]$DiskSizeGB = 120,
    [string[]]$Zones = @(
        "us-east1-c", "us-east1-b",
        "us-central1-a", "us-central1-b", "us-central1-c",
        "us-west1-a", "us-west1-b", "us-west1-c",
        "us-east4-a", "us-east4-c",
        "us-west4-a", "us-west4-c",
        "europe-west4-a", "europe-west4-b", "europe-west4-c"
    ),
    [string]$Version = "v0.21.0",
    [string]$CAPIVersion = "1.2.0",
    [switch]$SpotOnly,
    [switch]$RunDecisionProbe
)

# Use Continue around gcloud so benign stderr warnings (e.g. disk < 200GB) do
# not abort execution under PowerShell 5.1; check $LASTEXITCODE explicitly.
$ErrorActionPreference = "Continue"

$repoRoot = Resolve-Path (Join-Path $PSScriptRoot "..\..")
$setupScript = Join-Path $PSScriptRoot "gcp-l4-setup.sh"
$runScript = Join-Path $PSScriptRoot "gcp-l4-run.sh"
$tmpDir = Join-Path $env:TEMP ("litertlm-gcp-" + [Guid]::NewGuid().ToString("N").Substring(0, 8))
$tarPath = Join-Path $tmpDir "litertlm-repo.tar.gz"
$createdZone = $null

New-Item -ItemType Directory -Force -Path $tmpDir | Out-Null

try {
    tar.exe -czf $tarPath --exclude=".jj" --exclude=".git" -C $repoRoot .
    if ($LASTEXITCODE -ne 0) {
        Write-Error "Failed to archive repository (exit $LASTEXITCODE)."
        exit $LASTEXITCODE
    }

    $tiers = if ($SpotOnly) { @("SPOT") } else { @("SPOT", "STANDARD") }
    foreach ($tier in $tiers) {
        foreach ($z in $Zones) {
            Write-Host "Attempting $tier $MachineType in $z..."
            $createArgs = @(
                "--quiet", "compute", "instances", "create", $VmName,
                "--project=$Project",
                "--zone=$z",
                "--machine-type=$MachineType",
                "--maintenance-policy=TERMINATE",
                "--image-family=ubuntu-accelerator-2404-amd64-with-nvidia-580",
                "--image-project=ubuntu-os-accelerator-images",
                "--boot-disk-size=${DiskSizeGB}GB"
            )
            if ($tier -eq "SPOT") {
                $createArgs += @("--provisioning-model=SPOT", "--instance-termination-action=DELETE")
            }
            & gcloud @createArgs
            if ($LASTEXITCODE -eq 0) {
                $createdZone = $z
                Write-Host "PROVISIONED $tier $MachineType in $createdZone"
                break
            }
        }
        if ($createdZone) { break }
    }

    if (-not $createdZone) {
        Write-Error "Unable to provision $MachineType in any configured zone."
        exit 10
    }

    $sshReady = $false
    for ($i = 1; $i -le 18; $i++) {
        & gcloud --quiet compute ssh $VmName --zone=$createdZone --project=$Project --command="echo SSH_OK"
        if ($LASTEXITCODE -eq 0) { $sshReady = $true; break }
        Start-Sleep -Seconds 10
    }
    if (-not $sshReady) {
        Write-Error "Initial SSH readiness check timed out."
        exit 11
    }

    # Use bare relative remote filenames for compatibility with Windows pscp.exe.
    Write-Host "=== Uploading repository archive and scripts ==="
    & gcloud --quiet compute scp --zone=$createdZone --project=$Project $tarPath "${VmName}:litertlm-repo.tar.gz"
    if ($LASTEXITCODE -ne 0) { exit 12 }
    & gcloud --quiet compute scp --zone=$createdZone --project=$Project $setupScript "${VmName}:gcp-l4-setup.sh"
    if ($LASTEXITCODE -ne 0) { exit 12 }
    & gcloud --quiet compute scp --zone=$createdZone --project=$Project $runScript "${VmName}:gcp-l4-run.sh"
    if ($LASTEXITCODE -ne 0) { exit 12 }

    Write-Host "=== Bootstrapping VM (reboots at end) ==="
    & gcloud --quiet compute ssh $VmName --zone=$createdZone --project=$Project `
        --command="sed -i 's/\r$//' gcp-l4-setup.sh gcp-l4-run.sh && chmod +x gcp-l4-setup.sh gcp-l4-run.sh && ./gcp-l4-setup.sh"
    Write-Host "SETUP_SSH_EXIT=$LASTEXITCODE"

    Write-Host "=== Waiting 45s for reboot ==="
    Start-Sleep -Seconds 45
    $sshReady = $false
    for ($i = 1; $i -le 18; $i++) {
        & gcloud --quiet compute ssh $VmName --zone=$createdZone --project=$Project `
            --command="nvidia-smi --query-gpu=name,memory.total --format=csv,noheader"
        if ($LASTEXITCODE -eq 0) { $sshReady = $true; break }
        Start-Sleep -Seconds 10
    }
    if (-not $sshReady) {
        Write-Error "Post-reboot SSH/GPU readiness check timed out."
        exit 13
    }

    $probeVal = if ($RunDecisionProbe) { "1" } else { "0" }
    Write-Host "=== Running L4 GPU battery ==="
    & gcloud --quiet compute ssh $VmName --zone=$createdZone --project=$Project `
        --command="LITERTLM_VERSION=$Version C_API_VERSION=$CAPIVersion RUN_DECISION_PROBE=$probeVal ./gcp-l4-run.sh"
    $runExit = $LASTEXITCODE
    Write-Host "REMOTE_RUN_EXIT=$runExit"
    if ($runExit -ne 0) { exit $runExit }
} finally {
    if ($createdZone) {
        Write-Host "=== Deleting GCP VM $VmName in $createdZone ==="
        & gcloud --quiet compute instances delete $VmName --zone=$createdZone --project=$Project
    }
    Write-Host "=== Verifying remaining GCP instances and disks ==="
    & gcloud --quiet compute instances list --project=$Project
    & gcloud --quiet compute disks list --project=$Project
    Remove-Item -Recurse -Force -ErrorAction SilentlyContinue $tmpDir
}

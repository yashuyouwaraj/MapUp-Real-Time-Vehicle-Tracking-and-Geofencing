$ErrorActionPreference = 'Stop'

$frontendDirectory = Join-Path $PSScriptRoot 'frontend'
$packageFile = Join-Path $frontendDirectory 'package.json'
$lockFile = Join-Path $frontendDirectory 'package-lock.json'
$modulesDirectory = Join-Path $frontendDirectory 'node_modules'
$installedLockFile = Join-Path $modulesDirectory '.package-lock.json'

$nodeCommand = Get-Command node.exe -ErrorAction SilentlyContinue
if (-not $nodeCommand) {
    throw 'Node.js is not installed or is not available on PATH. Install a supported Node.js release, then reopen PowerShell.'
}

$npmCommand = Get-Command npm.cmd -ErrorAction SilentlyContinue
if (-not $npmCommand) {
    throw 'npm is not installed or is not available on PATH. Install Node.js with npm, then reopen PowerShell.'
}

Write-Host "Node.js: $(& $nodeCommand.Source --version)"
if ($LASTEXITCODE -ne 0) {
    throw 'Unable to read the Node.js version.'
}
Write-Host "npm: $(& $npmCommand.Source --version)"
if ($LASTEXITCODE -ne 0) {
    throw 'Unable to read the npm version.'
}

if (-not (Test-Path -LiteralPath $packageFile -PathType Leaf) -or
    -not (Test-Path -LiteralPath $lockFile -PathType Leaf)) {
    throw 'Frontend package.json or package-lock.json is missing.'
}

$lockCheck = @'
const fs = require("node:fs");
const [packageFile, lockFile, installedLockFile] = process.argv.slice(2);
try {
  const manifest = JSON.parse(fs.readFileSync(packageFile, "utf8"));
  const lock = JSON.parse(fs.readFileSync(lockFile, "utf8"));
  const root = lock.packages && lock.packages[""];
  if (!root) process.exit(1);
  const normalize = value => JSON.stringify(Object.fromEntries(
    Object.entries(value || {}).sort(([left], [right]) => left.localeCompare(right))
  ));
  for (const field of ["dependencies", "devDependencies", "optionalDependencies"]) {
    if (normalize(manifest[field]) !== normalize(root[field])) process.exit(1);
  }
  if (!fs.existsSync(installedLockFile)) {
    if (Object.keys(lock.packages).some(path => path)) process.exit(1);
    process.exit(0);
  }
  const installed = JSON.parse(fs.readFileSync(installedLockFile, "utf8"));
  if (!installed.packages || lock.lockfileVersion !== installed.lockfileVersion) process.exit(1);
  for (const [path, expected] of Object.entries(lock.packages)) {
    if (!path) continue;
    const actual = installed.packages[path];
    if (!actual) {
      if (!expected.optional) process.exit(1);
      continue;
    }
    for (const field of ["version", "resolved", "integrity"]) {
      if (expected[field] && expected[field] !== actual[field]) process.exit(1);
    }
  }
  for (const path of Object.keys(installed.packages)) {
    if (path && !lock.packages[path]) process.exit(1);
  }
} catch {
  process.exit(1);
}
'@

$lockCheckFile = Join-Path ([System.IO.Path]::GetTempPath()) ("mapup-frontend-lockcheck-" + [guid]::NewGuid().ToString('N') + '.cjs')
[System.IO.File]::WriteAllText(
    $lockCheckFile,
    $lockCheck,
    (New-Object System.Text.UTF8Encoding($false))
)
try {
    $dependenciesReady = $false
    if ((Test-Path -LiteralPath $modulesDirectory -PathType Container) -and
        (Test-Path -LiteralPath $installedLockFile -PathType Leaf)) {
        & $nodeCommand.Source $lockCheckFile $packageFile $lockFile $installedLockFile
        $lockCheckExitCode = $LASTEXITCODE
        if ($lockCheckExitCode -eq 0) {
            Push-Location $frontendDirectory
            try {
                $null = & $npmCommand.Source ls --all --json 2>&1
                $npmListExitCode = $LASTEXITCODE
            }
            finally {
                Pop-Location
            }
            $dependenciesReady = ($npmListExitCode -eq 0)
        }
    }

    if (-not $dependenciesReady) {
        Write-Host 'Frontend dependencies are missing or inconsistent; running npm ci.'
        Push-Location $frontendDirectory
        try {
            & $npmCommand.Source ci
            if ($LASTEXITCODE -ne 0) {
                throw 'npm ci failed. Check the npm output and network access, then try again.'
            }
        }
        finally {
            Pop-Location
        }

        & $nodeCommand.Source $lockCheckFile $packageFile $lockFile $installedLockFile
        if ($LASTEXITCODE -ne 0) {
            throw 'Frontend dependencies still do not match package-lock.json after npm ci.'
        }
        Push-Location $frontendDirectory
        try {
            $null = & $npmCommand.Source ls --all --json 2>&1
            if ($LASTEXITCODE -ne 0) {
                throw 'Frontend dependencies are unavailable or invalid after npm ci.'
            }
        }
        finally {
            Pop-Location
        }
    }
    else {
        Write-Host 'Frontend dependencies are installed and consistent; skipping installation.'
    }
}
finally {
    if (Test-Path -LiteralPath $lockCheckFile) {
        Remove-Item -LiteralPath $lockCheckFile -Force
    }
}

Push-Location $frontendDirectory
try {
    Write-Host 'Starting frontend at http://localhost:5173'
    Write-Host 'Press Ctrl+C to stop the frontend.'
    & $npmCommand.Source run dev -- --strictPort
    if ($LASTEXITCODE -ne 0) {
        throw 'The frontend development server exited with an error.'
    }
}
finally {
    Pop-Location
}

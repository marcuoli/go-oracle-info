# Use real independent Git histories and tag transport, restricted to local files.
$ErrorActionPreference = 'Stop'
$root = Join-Path $env:TEMP ('catalog-publish-test-' + [Guid]::NewGuid())
$null = New-Item -ItemType Directory -Path $root
$gitExe = (Get-Command git -CommandType Application | Select-Object -First 1).Source
$oldProtocol = $env:GIT_ALLOW_PROTOCOL
$env:GIT_ALLOW_PROTOCOL = 'file'
$version = 'v999.0.0'
$releaseDir = Join-Path $root 'evidence'
$transaction = Join-Path $releaseDir 'catalog-publish-transaction.json'
$fixture = @{privateUrl='https://gitea.example/marcuoli/go-oracle-info.git'
    publicUrl='https://github.com/marcuoli/go-oracle-info.git'
    released=$false; creates=0; pushes=0; verified=$false}

function Invoke-FixtureGit {
    $output = & $gitExe @args
    if ($LASTEXITCODE) { throw "Fixture Git failed for $args" }
    return $output
}

function New-History($Side) {
    $repo = Join-Path $root $Side
    $remote = "$repo.git"
    Invoke-FixtureGit init --quiet -b main --bare $remote
    Invoke-FixtureGit init --quiet -b main $repo
    Push-Location $repo
    try {
        Invoke-FixtureGit config user.email marcuoli@users.noreply.github.com
        Invoke-FixtureGit config user.name marcuoli
        Invoke-FixtureGit config commit.gpgSign false
        Invoke-FixtureGit config tag.gpgSign false
        Invoke-FixtureGit remote add origin $remote
        if ($Side -eq 'public') {
            $null = New-Item -ItemType Directory scripts
            Copy-Item "$PSScriptRoot/publish_module.ps1" scripts
            $null = New-Item -ItemType Directory releases/data
            foreach ($name in 'database','exadata','oda','supercluster') {
                [IO.File]::WriteAllText("$repo/releases/data/$name.json",'{}')
            }
        }
        Invoke-FixtureGit add .
        Invoke-FixtureGit commit --quiet --allow-empty -m "$Side base"
        $base = Invoke-FixtureGit rev-parse HEAD
        Invoke-FixtureGit switch --quiet -c feature
        Set-Content observation.txt $Side
        Invoke-FixtureGit add .
        Invoke-FixtureGit commit --quiet -m "$Side feature"
        $candidate = Invoke-FixtureGit rev-parse HEAD
        $tree = Invoke-FixtureGit rev-parse 'HEAD^{tree}'
        Invoke-FixtureGit switch --quiet main
        Invoke-FixtureGit merge --quiet --no-ff feature -m "$Side merge"
        Invoke-FixtureGit push --quiet origin main
        return @{root=$repo; base=$base; candidate=$candidate; tree=$tree; main=(Invoke-FixtureGit rev-parse HEAD)}
    } finally { Pop-Location }
}

# Substitute only URL introspection. All Git operations use the bare fixtures.
function git {
    if ($args[1] -eq 'remote' -and $args[2] -eq 'get-url') {
        $global:LASTEXITCODE = 0
        if ($PWD.Path -eq $fixture.private.root) { return $fixture.privateUrl }
        if ($args -contains '--push' -and $fixture.badPush) { return $fixture.privateUrl }
        return $fixture.publicUrl
    }
    if ($args[1] -eq 'push') {
        if ($PWD.Path -ne $fixture.public.root -or $args.Count -ne 5 -or $args[2] -ne '--no-follow-tags' -or
            $args[3] -ne 'origin' -or $args[4] -ne "$($fixture.tag):refs/tags/$version") { throw 'Unsafe push' }
        $fixture.pushes++
    }
    & $gitExe @args
}

function gh {
    $global:LASTEXITCODE = 0
    if ($args -notcontains 'github.com/marcuoli/go-oracle-info') { throw 'Unexpected GitHub destination' }
    if ($args[1] -eq 'create' -and $args -contains '--verify-tag') {
        $fixture.creates++
        $fixture.released = $true
    } elseif ($args[1] -eq 'view') {
        if (!$fixture.released) { $global:LASTEXITCODE = 1; return 'release not found' }
        @{tagName=$version;isDraft=$false;isPrerelease=$false;assets=@()} | ConvertTo-Json -Compress
    } else { throw 'Unexpected gh action' }
}

# The real verifier is exercised in the Python suite.
function Test-Python {
    $global:LASTEXITCODE = 0
    if ($args -contains 'refresh') {
        $null = New-Item -ItemType Directory "$releaseDir/projection-catalogs" -Force
        Copy-Item releases/data/*.json "$releaseDir/projection-catalogs/"
        if ($fixture.corrupt) { Set-Content "$releaseDir/projection-catalogs/oda.json" 'unexpected' }
    } elseif ($args -contains 'verify') {
        @{version=$version;commit=$fixture.public.main;history_base=$fixture.public.base
          valid_until_utc=[datetime]::UtcNow.AddHours(1).ToString('o')} |
            ConvertTo-Json | Set-Content "$releaseDir/catalog-publish-receipt.json"
    } elseif ($args -contains 'resume') {
        if (!(Test-Path $transaction)) { $global:LASTEXITCODE = 1 }
    } elseif ($args[1] -like '*verify_public_module.py') { $fixture.verified = $true }
    else { throw 'Unexpected verifier' }
}

function Invoke-Stage($Step) {
    & "$($fixture.public.root)/scripts/publish_module.ps1" @options -Action $Step
}

function Reject-Stage($Step,$Expected) {
    $before = $fixture.pushes
    $message = ''
    try { Invoke-Stage $Step } catch { $message = $_.Exception.Message }
    if ($message -notlike $Expected -or $fixture.pushes -ne $before) { throw "Unexpected $Step result ($message)" }
}

try {
    $null = New-Item -ItemType Directory $releaseDir
    $fixture.private = New-History private
    $fixture.public = New-History public
    $options = @{Version=$version;EvidenceDirectory=$releaseDir;Python='Test-Python'
        Review="$root/review.json";OdaCaptures=$root;PrivateCheckout=$fixture.private.root
        PrivateOrigin=$fixture.privateUrl;ValidationDirectory=$root;ProjectionReview="$root/projection.json"
        ReleaseNotes="$root/notes.md"}
    Set-Content $options.ReleaseNotes 'Public release'
    $review = @{passed=$true;reviewer='independent';checks=@('projection');head=$fixture.private.candidate
        tree=$fixture.private.tree;public=$fixture.public.candidate;publicTree=$fixture.public.tree}
    $review|ConvertTo-Json|Set-Content $options.ProjectionReview
    foreach ($side in 'private','public') {
        foreach ($os in 'windows','linux') {
            $file = Join-Path $root "$side-$os"
            Set-Content "$file.log" 'fixture'
            @{head=$fixture[$side].candidate;tree=$fixture[$side].tree;platform="$os/amd64"
              race=$true;passed=$true;exit=0;scans=2;log_sha256=(Get-FileHash "$file.log").Hash} |
                ConvertTo-Json | Set-Content "$file.json"
        }
    }
    $repo = $fixture.public.root
    @{history_base=$fixture.public.base}|ConvertTo-Json|Set-Content $options.Review
    # Simulate the state before the public PR, then restore the merged main.
    Invoke-FixtureGit -C $repo switch -q feature
    Invoke-FixtureGit -C "$repo.git" update-ref refs/heads/main $fixture.public.base
    Invoke-FixtureGit -C $repo update-ref refs/remotes/origin/main $fixture.public.base
    Invoke-Stage Preview
    $fixture.corrupt = $true
    Reject-Stage Preview '*Unreviewed projection catalog oda*'
    if (Test-Path "$releaseDir/catalog-publish-receipt.json") { throw 'Premature main receipt' }
    Invoke-FixtureGit -C $repo switch -q main
    Invoke-FixtureGit -C "$repo.git" update-ref refs/heads/main $fixture.public.main
    Invoke-FixtureGit -C $repo update-ref refs/remotes/origin/main $fixture.public.main
    Reject-Stage Preview '*single projection commit*'
    Reject-Stage PrivateRefs '*ValidateSet*'
    Reject-Stage PrivateRelease '*ValidateSet*'
    Reject-Stage PublicRefs '*exact validated tag transaction*'
    $fixture.badPush = $true
    Reject-Stage Check '*approved origin*'
    $fixture.badPush = $false
    Invoke-Stage Check
    $review.publicTree = $fixture.private.tree
    $review|ConvertTo-Json|Set-Content $options.ProjectionReview
    Reject-Stage Tag '*reviewed projection*'
    $review.publicTree = $fixture.public.tree
    $review|ConvertTo-Json|Set-Content $options.ProjectionReview
    $gatePath = "$root/private-windows.json"
    $valid = Get-Content $gatePath -Raw
    foreach ($field in 'head','tree','platform','log_sha256','exit','scans') {
        $bad = $valid | ConvertFrom-Json
        $bad.$field = @()
        if ($field -eq 'scans') { $bad.scans = $true }
        if ($field -eq 'exit') { $bad.exit = $false }
        $bad | ConvertTo-Json | Set-Content $gatePath
        Reject-Stage Tag '*validation for private-windows*'
    }
    Set-Content $gatePath $valid
    Set-Content "$root/public-linux.log" 'changed'
    Reject-Stage Tag '*validation for public-linux*'
    Set-Content "$root/public-linux.log" 'fixture'
    Set-Content "$($fixture.private.root)/changed" 'unexpected'
    Reject-Stage Tag '*clean local main*'
    Remove-Item -LiteralPath "$($fixture.private.root)/changed"
    # A more specific committer setting overrides user.name and user.email.
    Invoke-FixtureGit -C $repo config committer.name 'Private identity'
    Invoke-FixtureGit -C $repo config committer.email 'private@example.invalid'
    Invoke-Stage Tag
    $tagger = Invoke-FixtureGit -C $repo for-each-ref '--format=%(taggername) %(taggeremail)' "refs/tags/$version"
    if ($tagger -cne 'marcuoli <marcuoli@users.noreply.github.com>') { throw 'Tagger override leaked' }
    $saved = Get-Content $transaction -Raw|ConvertFrom-Json
    $fixture.tag = $saved.tag_object
    Reject-Stage PublicRelease '*verified public tag first*'
    $expiry = $saved.valid_until_utc
    $saved.valid_until_utc = [datetime]::UtcNow.AddHours(-1).ToString('o')
    $saved|ConvertTo-Json|Set-Content $transaction
    Reject-Stage PublicRefs '*expired before first public push*'
    $saved.valid_until_utc = $expiry
    $saved|ConvertTo-Json|Set-Content $transaction
    Invoke-Stage PublicRefs
    $saved.valid_until_utc = [datetime]::UtcNow.AddHours(-1).ToString('o')
    $saved|ConvertTo-Json|Set-Content $transaction
    $repo = $fixture.public.root
    Invoke-FixtureGit -C $repo commit --quiet --allow-empty -m 'later public commit'
    Invoke-FixtureGit -C $repo push --quiet origin main
    $later = Invoke-FixtureGit -C $repo rev-parse HEAD
    Invoke-Stage PublicRefs
    Invoke-Stage PublicRelease
    Invoke-Stage PublicRelease
    Invoke-Stage Verify
    if (!$fixture.verified -or $fixture.pushes -ne 1 -or $fixture.creates -ne 1 -or
        (Invoke-FixtureGit -C "$repo.git" rev-parse main) -ne $later -or
        (Invoke-FixtureGit -C "$repo.git" rev-parse "$version^{}") -ne $fixture.public.main -or
        (Invoke-FixtureGit -C "$($fixture.private.root).git" tag --list)) { throw 'Release isolation failed' }
    Invoke-FixtureGit -C "$repo.git" update-ref "refs/tags/$version" $later
    Reject-Stage PublicRefs '*immutable tag differs*'
    'PASS independent histories, URL and evidence rejection, expiry, GitHub-only tag, conflict, resume, release and verification'
} finally {
    $env:GIT_ALLOW_PROTOCOL = $oldProtocol
    $actual = (Get-Item -LiteralPath $root).FullName
    if ([IO.Path]::GetDirectoryName($actual) -ne [IO.Path]::GetFullPath($env:TEMP).TrimEnd('\','/') -or
        [IO.Path]::GetFileName($actual) -notmatch '^catalog-publish-test-[0-9a-f-]{36}$' -or
        (Get-Item -LiteralPath $root).LinkType -or (Get-ChildItem $root -Recurse -Force | Where-Object LinkType)) {
        throw 'Unexpected test path'
    }
    Remove-Item -LiteralPath $actual -Recurse -Force
}
